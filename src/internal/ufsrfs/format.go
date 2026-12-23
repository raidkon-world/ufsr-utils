package ufsrfs

import (
	"fmt"
	"os"
	"strings"
)

const (
	magic               = "UFSR"
	formatVersion       = 1 // UFSR 0.0.1 on-disk format
	superblockSize      = 56
	clustersOffset      = 56
	freeListRegionSize  = 8_388_608
	packMount           = "/container/app"
	pageTypeDir         = 0
	pageTypeFile        = 1
	pageTypeSymlink     = 2
	childTypeDir        = 0
	childTypeFile       = 1
	childTypeSymlink    = 2
	typeIndexSortedHash = 0
	bucketSize          = 16
	freeRangeSize       = 16
	indexHeaderSize     = 36
	childFixedSize      = 47
	defaultClusters     = "8.16;2.4"
)

type Superblock struct {
	RootPageOffset          uint64
	IndexPageOffset         uint64
	ClustersLength          uint64
	FreeDirsClusterOffset   uint64
	FreeFilesClusterOffset  uint64
	Size                    uint64
}

func (this Superblock) DataRegionStart() uint64 {
	return clustersOffset + this.ClustersLength + (2 * freeListRegionSize)
}

func (this Superblock) WithIndexPageOffset(offset uint64) Superblock {
	cp := this
	cp.IndexPageOffset = offset
	return cp
}

func (this Superblock) WithSize(size uint64) Superblock {
	cp := this
	cp.Size = size
	return cp
}

type Image struct {
	path     string
	data     []byte
	writable bool

	// file и size — ленивый read-only режим: образ не читается в память,
	// данные берутся через pread. На архиве 1.4 GB os.ReadFile с копией
	// занимал 10-14 секунд, а Cat одного файла читал весь образ.
	//
	// Держим *os.File, а не только fd: голый номер дескриптора не удерживает
	// файл от закрытия сборщиком (finalizer os.File), и pread падал с
	// "bad file descriptor". file == nil означает «данные в памяти».
	file *os.File
	size int64

	// deferSync откладывает запись на диск до Flush. Нужно при массовой
	// упаковке: Sync после каждой мутации переписывает весь образ, и на 100 MB
	// это давало минуты вместо секунд.
	deferSync bool
}

func OpenImage(path string, writable bool) (*Image, error) {
	if writable {
		raw, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				return &Image{path: path, data: nil, writable: true}, nil
			}
			return nil, err
		}
		cp := append([]byte(nil), raw...)
		return &Image{path: path, data: cp, writable: true, size: int64(len(cp))}, nil
	}

	// Read-only: дескриптор и размер, без чтения данных.
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return &Image{path: path, writable: false, size: st.Size(), file: f}, nil
}

// Close освобождает файл ленивого режима.
func (this *Image) Close() error {
	if this.file != nil {
		err := this.file.Close()
		this.file = nil
		return err
	}
	return nil
}

// SetDeferSync включает режим, в котором Sync не пишет на диск.
//
// Вызывающий обязан закончить Flush: иначе образ останется только в памяти.
func (this *Image) SetDeferSync(on bool) { this.deferSync = on }

// Flush записывает образ на диск независимо от deferSync.
func (this *Image) Flush() error {
	if !this.writable {
		return nil
	}
	return os.WriteFile(this.path, this.data, 0o644)
}

func (this *Image) Path() string     { return this.path }
func (this *Image) Size() int {
	if !this.writable && this.file != nil {
		return int(this.size)
	}
	return len(this.data)
}
func (this *Image) Writable() bool   { return this.writable }

func (this *Image) Read(offset int, length int) []byte {
	if length <= 0 || offset < 0 {
		return nil
	}
	if !this.writable && this.file != nil {
		if int64(offset) >= this.size {
			return nil
		}
		end := int64(offset) + int64(length)
		if end > this.size {
			end = this.size
		}
		buf := make([]byte, int(end)-offset)
		got, err := this.file.ReadAt(buf, int64(offset))
		if err != nil || got <= 0 {
			return nil
		}
		return buf[:got]
	}
	if offset >= len(this.data) {
		return nil
	}
	end := offset + length
	if end > len(this.data) {
		end = len(this.data)
	}
	return append([]byte(nil), this.data[offset:end]...)
}

// growTo увеличивает буфер до size.
//
// Точное выделение при каждой записи копировало и обнуляло весь образ: на
// дереве в 73 MB упаковка занимала минуты (профиль: 43% memclr, 39% memmove).
// append растит capacity геометрически, поэтому суммарная работа линейна.
func (this *Image) growTo(size int) {
	if size <= len(this.data) {
		return
	}
	this.data = append(this.data, make([]byte, size-len(this.data))...)
}

func (this *Image) Write(offset int, bytes []byte) error {
	if !this.writable {
		return fmt.Errorf("image is read-only")
	}
	this.growTo(offset + len(bytes))
	copy(this.data[offset:], bytes)
	return nil
}

func (this *Image) RefreshSize() int {
	// В режиме отложенной записи на диске лежит устаревший образ: перечитывать
	// его нельзя — это затёрло бы изменения, ещё не сброшенные в файл.
	if this.deferSync {
		return len(this.data)
	}
	if st, err := os.Stat(this.path); err == nil {
		if int(st.Size()) != len(this.data) {
			raw, err := os.ReadFile(this.path)
			if err == nil {
				this.data = raw
			}
		}
	}
	return len(this.data)
}

func (this *Image) Truncate(size int) error {
	if !this.writable {
		return fmt.Errorf("image is read-only")
	}
	if size > len(this.data) {
		this.growTo(size)
	} else {
		this.data = this.data[:size]
	}
	return nil
}

func (this *Image) Sync() error {
	if !this.writable || this.deferSync {
		return nil
	}
	return os.WriteFile(this.path, this.data, 0o644)
}

func ReadSuperblock(image *Image) (Superblock, error) {
	bytes := image.Read(0, superblockSize)
	if len(bytes) != superblockSize || string(bytes[:4]) != magic {
		return Superblock{}, fmt.Errorf("invalid UFSR superblock")
	}
	if u32le(bytes, 4) != formatVersion {
		return Superblock{}, fmt.Errorf("unsupported UFSR format version")
	}
	return Superblock{
		RootPageOffset:         u64le(bytes, 8),
		IndexPageOffset:        u64le(bytes, 16),
		ClustersLength:         u64le(bytes, 24),
		FreeDirsClusterOffset:  u64le(bytes, 32),
		FreeFilesClusterOffset: u64le(bytes, 40),
		Size:                   u64le(bytes, 48),
	}, nil
}

func (this Superblock) Write(image *Image) error {
	bytes := append([]byte(magic), packU32le(formatVersion)...)
	bytes = append(bytes, packU64le(this.RootPageOffset)...)
	bytes = append(bytes, packU64le(this.IndexPageOffset)...)
	bytes = append(bytes, packU64le(this.ClustersLength)...)
	bytes = append(bytes, packU64le(this.FreeDirsClusterOffset)...)
	bytes = append(bytes, packU64le(this.FreeFilesClusterOffset)...)
	bytes = append(bytes, packU64le(this.Size)...)
	return image.Write(0, bytes)
}

type ClustersBlock struct {
	DirSizesKib  []int
	FileSizesKib []int
	DunBits      int
	FunBits      int
}

func ClustersFromImage(image *Image, sb Superblock) (ClustersBlock, error) {
	raw := image.Read(clustersOffset, int(sb.ClustersLength))
	return ClustersFromString(string(raw))
}

func ClustersFromString(raw string) (ClustersBlock, error) {
	parts := strings.SplitN(raw, ";", 2)
	dirPart := ""
	filePart := ""
	if len(parts) > 0 {
		dirPart = parts[0]
	}
	if len(parts) > 1 {
		filePart = parts[1]
	}
	dirSizes := parseClusterPart(dirPart)
	fileSizes := parseClusterPart(filePart)
	if len(dirSizes) == 0 || len(fileSizes) == 0 {
		return ClustersBlock{}, fmt.Errorf("invalid clusters block")
	}
	return ClustersBlock{
		DirSizesKib:  dirSizes,
		FileSizesKib: fileSizes,
		DunBits:      bitsForCount(len(dirSizes)),
		FunBits:      bitsForCount(len(fileSizes)),
	}, nil
}

func (this ClustersBlock) Serialize() string {
	return formatClusterPart(this.DirSizesKib) + ";" + formatClusterPart(this.FileSizesKib)
}

func parseClusterPart(part string) []int {
	if part == "" {
		return nil
	}
	var values []int
	for _, token := range strings.Split(part, ".") {
		if token == "" {
			continue
		}
		var v int
		fmt.Sscanf(token, "%d", &v)
		values = append(values, v)
	}
	return values
}

func formatClusterPart(sizes []int) string {
	parts := make([]string, len(sizes))
	for i, v := range sizes {
		parts[i] = fmt.Sprintf("%d", v)
	}
	return strings.Join(parts, ".")
}

func bitsForCount(count int) int {
	if count <= 1 {
		return 1
	}
	bits := 0
	for n := count - 1; n > 0; n >>= 1 {
		bits++
	}
	return bits
}

func (this ClustersBlock) DirTypeBytes() int  { return int((this.DunBits + 7) / 8) }
func (this ClustersBlock) FileTypeBytes() int { return int((this.FunBits + 7) / 8) }

func (this ClustersBlock) PageSizeBytes(pageType int, clusterType int) int {
	sizes := this.FileSizesKib
	if pageType == pageTypeDir {
		sizes = this.DirSizesKib
	}
	if clusterType < 0 || clusterType >= len(sizes) {
		panic("invalid cluster_type")
	}
	return sizes[clusterType] * 1024
}

func (this ClustersBlock) PickDirCluster(needContentBytes int, headerBytes int) int {
	return pickCluster(this.DirSizesKib, needContentBytes+headerBytes)
}

func (this ClustersBlock) PickFileCluster(payloadBytes int, headerBytes int) int {
	return pickCluster(this.FileSizesKib, payloadBytes+headerBytes)
}

func pickCluster(sizesKib []int, needBytes int) int {
	for index, kib := range sizesKib {
		if kib*1024 >= needBytes {
			return index
		}
	}
	if len(sizesKib) == 0 {
		panic("empty cluster list")
	}
	return len(sizesKib) - 1
}
