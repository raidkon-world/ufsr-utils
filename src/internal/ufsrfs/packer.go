package ufsrfs

import (
	"fmt"
	"os"
	"sort"
	"time"

	ufs "github.com/raidkon-world/ufsr-utils/internal/unifiedfs"
)

// PackRegistry builds a UFSR 0.0.1 image from registry entries.
func PackRegistry(image *Image, registry ufs.RegistryFiles, sb *Superblock, clusters *ClustersBlock) error {
	return packRegistryGo(image, registry, sb, clusters)
}

func packRegistryGo(image *Image, registry ufs.RegistryFiles, sb *Superblock, clusters *ClustersBlock) error {
	cl, err := ClustersFromString(defaultClusters)
	if err != nil {
		return err
	}
	nodes := map[string]*packNode{"": {dir: true, mode: 0o755}}
	for _, entry := range registry.All() {
		path := normInternal(entry.GetPath())
		if path == "" {
			continue
		}
		ensureParentDirs(nodes, path)
		nodes[path] = &packNode{
			dir:  entry.IsDir(),
			mode: entry.GetMode(),
			uid:  entry.GetUid(),
			gid:  entry.GetGid(),
			size: entry.GetSizeBytes(),
		}
	}
	return writePackedImage(image, cl, 0x1234567890ABCDEF, nodes, sb, clusters)
}

type packNode struct {
	dir   bool
	mode  uint32
	uid   int
	gid   int
	size  int64
	data  string
	pages int
	ctype int
}

func ensureParentDirs(nodes map[string]*packNode, path string) {
	parent := dirnameInternal(path)
	if parent != "" && nodes[parent] == nil {
		ensureParentDirs(nodes, parent)
		nodes[parent] = &packNode{dir: true, mode: 0o755}
	}
}

func writePackedImage(image *Image, clusters ClustersBlock, seed uint64, nodes map[string]*packNode, sb *Superblock, outClusters *ClustersBlock) error {
	raw := clusters.Serialize()
	clustersLen := len(raw)
	freeDirs := clustersOffset + clustersLen
	freeFiles := freeDirs + freeListRegionSize
	dataStart := freeFiles + freeListRegionSize
	cursor := dataStart
	pageOffsets := map[string]int{}

	paths := sortedPackPaths(nodes)
	for _, path := range paths {
		node := nodes[path]
		if node.dir {
			// Заранее знаем, сколько байт займут дети: continuation-страницы
			// должны быть выделены здесь, при раскладке. Иначе первая же
			// страница, добавленная позже через ensureChildrenCapacity, легла
			// бы поверх следующего каталога или файла, уже записанного следом.
			off, next, err := writeDirectoryPlaceholder(image, clusters, path, cursor,
				dirChildSizes(clusters, path, nodes))
			if err != nil {
				return err
			}
			pageOffsets[path] = off
			cursor = next
			continue
		}
		off, next, err := writeFilePage(image, clusters, cursor, node.data)
		if err != nil {
			return err
		}
		pageOffsets[path] = off
		cursor = next
	}

	super := Superblock{
		RootPageOffset:         uint64(pageOffsets[""]),
		ClustersLength:         uint64(clustersLen),
		FreeDirsClusterOffset:  uint64(freeDirs),
		FreeFilesClusterOffset: uint64(freeFiles),
		Size:                   uint64(cursor),
	}

	innerOffsets := map[string]uint64{}
	now := uint32(time.Now().Unix())
	for _, path := range paths {
		if path == "" {
			continue
		}
		node := nodes[path]
		parent := dirnameInternal(path)
		parentPage := pageOffsets[""]
		if parent != "" {
			parentPage = pageOffsets[parent]
		}

		childType := childTypeFile
		if node.dir {
			childType = childTypeDir
		}
		name := basenameInternal(path)
		size := uint64(node.size)
		if size == 0 && !node.dir {
			size = uint64(len(node.data))
		}

		childSize := childSizeBytes(clusters, childType, name)
		childOff, err := reserveChild(image, clusters, &super, parentPage, childSize)
		if err != nil {
			return err
		}
		encoded := EncodeChild(clusters, childType, node.mode, node.uid, node.gid, name, size, 0, 1, pageOffsets[path], now)
		if err := writeDirectoryBytes(image, clusters, &super, parentPage, childOff, encoded); err != nil {
			return err
		}
		innerOffsets[path] = uint64(childOff - parentPage)
	}

	if cursor < int(super.Size) {
		cursor = int(super.Size)
	}

	indexPaths := make([]string, 0, len(paths))
	for _, p := range paths {
		if p != "" {
			indexPaths = append(indexPaths, p)
		}
	}
	indexOff, recordOffsets, cursor, err := writeIndex(image, clusters, seed, indexPaths, cursor)
	if err != nil {
		return err
	}
	for path, recOff := range recordOffsets {
		writeIndexRecord(image, recOff, path, pageOffsets, innerOffsets, seed)
	}

	finalSize := cursor
	if finalSize < int(super.Size) {
		finalSize = int(super.Size)
	}
	pad := make([]byte, freeListRegionSize)
	_ = image.Write(freeDirs, pad)
	_ = image.Write(freeFiles, pad)
	_ = image.Write(clustersOffset, []byte(raw))

	super.IndexPageOffset = uint64(indexOff)
	super.Size = uint64(finalSize)
	if err := super.Write(image); err != nil {
		return err
	}
	if len(image.data) > finalSize {
		image.data = image.data[:finalSize]
	}
	*sb = super
	*outClusters = clusters
	return os.WriteFile(image.path, image.data, 0o644)
}

func sortedPackPaths(nodes map[string]*packNode) []string {
	out := make([]string, 0, len(nodes))
	for p := range nodes {
		out = append(out, p)
	}
	sortStrings(out)
	return out
}

func sortStrings(items []string) {
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if items[j] < items[i] {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
}

// dirChildSizes — размеры записей прямых детей в том же порядке, в каком
// их потом пишет reserveChild.
func dirChildSizes(clusters ClustersBlock, dirPath string, nodes map[string]*packNode) []int {
	names := make([]string, 0)
	for path := range nodes {
		if path == "" || dirnameInternal(path) != dirPath {
			continue
		}
		names = append(names, path)
	}
	sort.Strings(names)
	sizes := make([]int, 0, len(names))
	for _, path := range names {
		node := nodes[path]
		childType := childTypeFile
		if node.dir {
			childType = childTypeDir
		}
		sizes = append(sizes, childSizeBytes(clusters, childType, basenameInternal(path)))
	}
	return sizes
}

// dirPagesNeeded считает страницы каталога так же, как reserveChild:
// запись ребёнка не пересекает границу страницы, поэтому в конце страницы
// остаётся хвост, и сумма размеров детей занижает число continuation.
func dirPagesNeeded(clusters ClustersBlock, dirPath string, childSizes []int) (int, error) {
	pageSize := clusters.PageSizeBytes(pageTypeDir, 0)
	firstHeader := pageHeaderSize(pageTypeDir, clusters, false)
	contHeader := pageHeaderSize(pageTypeDir, clusters, true)
	if pageSize <= contHeader {
		return 0, fmt.Errorf("invalid dir page size %d", pageSize)
	}
	pages := 1
	offset := firstHeader + 16 + len(dirPath)
	regionStart := offset
	regionEnd := pageSize
	contCap := pageSize - contHeader
	for _, size := range childSizes {
		if size > contCap && size > pageSize-regionStart {
			return 0, fmt.Errorf("directory child of %d bytes exceeds page capacity", size)
		}
		for {
			if offset < regionStart {
				offset = regionStart
			}
			if offset+size <= regionEnd {
				offset += size
				break
			}
			if size > contCap {
				return 0, fmt.Errorf("directory child of %d bytes exceeds page capacity", size)
			}
			pages++
			pageBase := (pages - 1) * pageSize
			regionStart = pageBase + contHeader
			regionEnd = pageBase + pageSize
			offset = pageBase
		}
	}
	return pages, nil
}

// writeDirectoryPlaceholder пишет страницу каталога вместе с continuation-цепочкой.
//
// Страницы выделяются сразу, с учётом записей, которые не влезают в хвост
// страницы. Иначе reserveChild добавит continuation поверх следующего
// каталога или файла, уже записанного следом.
func writeDirectoryPlaceholder(image *Image, clusters ClustersBlock, dirPath string, cursor int, childSizes []int) (int, int, error) {
	parentBytes := []byte(dirPath)
	headerSize := pageHeaderSize(pageTypeDir, clusters, false)
	childrenStart := cursor + headerSize + 16 + len(parentBytes)
	content := append(packU64le(uint64(len(parentBytes))), parentBytes...)
	content = append(content, packU64le(uint64(childrenStart))...)
	page, err := encodeFirstPage(pageTypeDir, 0, clusters, 0, content)
	if err != nil {
		return 0, 0, err
	}

	pageSize := len(page)
	pages, err := dirPagesNeeded(clusters, dirPath, childSizes)
	if err != nil {
		return 0, 0, err
	}
	continuations := pages - 1
	// Смещение следующего каталога/файла — сразу за всей цепочкой.
	next := cursor + (continuations+1)*pageSize
	if err := image.Write(cursor, page); err != nil {
		return 0, 0, err
	}

	// Цепочка: каждая страница ссылается на следующую, последняя — на nil.
	offsets := make([]int, continuations+1)
	for i := 0; i <= continuations; i++ {
		offsets[i] = cursor + i*pageSize
	}
	for i := 1; i <= continuations; i++ {
		nextOffset := 0
		if i < continuations {
			nextOffset = offsets[i+1]
		}
		cont, err := encodeContinuationPage(cursor, clusters, pageTypeDir, 0, nextOffset, nil)
		if err != nil {
			return 0, 0, err
		}
		if err := image.Write(offsets[i], cont); err != nil {
			return 0, 0, err
		}
	}
	if continuations > 0 {
		// Первая страница ссылается на первую continuation.
		nextFieldOffset := cursor + 1 + clusters.DirTypeBytes()
		if err := image.Write(nextFieldOffset, packU64le(uint64(offsets[1]))); err != nil {
			return 0, 0, err
		}
	}
	return cursor, next, nil
}

func writeFilePage(image *Image, clusters ClustersBlock, cursor int, payload string) (int, int, error) {
	page, err := encodeFirstPage(pageTypeFile, 0, clusters, 0, []byte(payload))
	if err != nil {
		return 0, 0, err
	}
	if err := image.Write(cursor, page); err != nil {
		return 0, 0, err
	}
	return cursor, cursor + len(page), nil
}

func writeIndex(image *Image, clusters ClustersBlock, seed uint64, paths []string, cursor int) (int, map[string]int, int, error) {
	type bucket struct {
		hash uint64
		path string
	}
	buckets := make([]bucket, len(paths))
	for i, p := range paths {
		buckets[i] = bucket{hash: pathHash(p, seed), path: p}
	}
	sort.Slice(buckets, func(i, j int) bool {
		if buckets[i].hash == buckets[j].hash {
			return buckets[i].path < buckets[j].path
		}
		return buckets[i].hash < buckets[j].hash
	})

	headerBytes := pageHeaderSize(pageTypeFile, clusters, false)
	clusterType := clusters.PickFileCluster(indexHeaderSize+len(paths)*bucketSize, headerBytes)
	pageSize := clusters.PageSizeBytes(pageTypeFile, clusterType)
	firstCap := pageSize - headerBytes - indexHeaderSize
	contCap := pageSize - pageHeaderSize(pageTypeFile, clusters, true)
	if firstCap < bucketSize || contCap < bucketSize {
		return 0, nil, 0, fmt.Errorf("invalid index page size %d", pageSize)
	}

	indexOff := cursor
	pageCount := indexPageCount(len(buckets)*bucketSize, firstCap, contCap)
	recordCursor := cursor + pageCount*pageSize
	recordOffsets := map[string]int{}
	bucketBlob := make([]byte, 0, len(buckets)*bucketSize)
	for _, b := range buckets {
		recordOffsets[b.path] = recordCursor
		bucketBlob = append(bucketBlob, packU64le(b.hash)...)
		bucketBlob = append(bucketBlob, packU64le(uint64(recordCursor))...)
		recordCursor += 40 + len(b.path)
	}

	minHash := uint64(0)
	maxHash := uint64(0)
	if len(buckets) > 0 {
		minHash = buckets[0].hash
		maxHash = buckets[len(buckets)-1].hash
	}
	header := append(packU8(typeIndexSortedHash), 0, 0, 0)
	header = append(header, packU64le(seed)...)
	header = append(header, packU64le(uint64(len(paths)))...)
	header = append(header, packU64le(minHash)...)
	header = append(header, packU64le(maxHash)...)

	chunks := splitIndexBlob(bucketBlob, firstCap, contCap)
	pageCount = len(chunks)
	for i, chunk := range chunks {
		off := indexOff + i*pageSize
		next := 0
		if i+1 < pageCount {
			next = indexOff + (i+1)*pageSize
		}
		var page []byte
		var err error
		if i == 0 {
			content := append(append([]byte{}, header...), chunk...)
			page, err = encodeFirstPage(pageTypeFile, clusterType, clusters, next, content)
		} else {
			page, err = encodeContinuationPage(indexOff, clusters, pageTypeFile, clusterType, next, chunk)
		}
		if err != nil {
			return 0, nil, 0, err
		}
		if err := image.Write(off, page); err != nil {
			return 0, nil, 0, err
		}
	}
	return indexOff, recordOffsets, recordCursor, nil
}

func indexPageCount(blobLen, firstCap, contCap int) int {
	if blobLen <= firstCap {
		return 1
	}
	remain := blobLen - firstCap
	return 1 + (remain+contCap-1)/contCap
}

func splitIndexBlob(blob []byte, firstCap, contCap int) [][]byte {
	if len(blob) == 0 {
		return [][]byte{nil}
	}
	var chunks [][]byte
	take := firstCap
	if take > len(blob) {
		take = len(blob)
	}
	chunks = append(chunks, blob[:take])
	blob = blob[take:]
	for len(blob) > 0 {
		take = contCap
		if take > len(blob) {
			take = len(blob)
		}
		chunks = append(chunks, blob[:take])
		blob = blob[take:]
	}
	return chunks
}

func writeIndexRecord(image *Image, offset int, path string, pageOffsets map[string]int, innerOffsets map[string]uint64, seed uint64) {
	parent := dirnameInternal(path)
	parentOff := pageOffsets[parent]
	if parent == "" {
		parentOff = pageOffsets[""]
	}
	buf := append(packU64le(pathHash(path, seed)), packU64le(uint64(len(path)))...)
	buf = append(buf, []byte(path)...)
	buf = append(buf, packU64le(uint64(parentOff))...)
	buf = append(buf, packU64le(innerOffsets[path])...)
	buf = append(buf, packU64le(uint64(pageOffsets[path]))...)
	_ = image.Write(offset, buf)
}
