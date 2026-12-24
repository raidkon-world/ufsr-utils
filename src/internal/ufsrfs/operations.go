package ufsrfs

import (
	"time"

	"github.com/raidkon-world/ufsr-utils/internal/codec"
)

type ResolvedEntry struct {
	InternalPath     string
	Type             int
	Mode             uint32
	UID              uint16
	GID              uint16
	Atime            uint32
	Mtime            uint32
	Ctime            uint32
	Size             uint64
	ContentOffset    int
	ParentPageOffset int
	ChildOffset      int
	SymlinkTarget    *string
}

func (this ResolvedEntry) IsDir() bool     { return this.Type == childTypeDir }
func (this ResolvedEntry) IsFile() bool    { return this.Type == childTypeFile }
func (this ResolvedEntry) IsSymlink() bool { return this.Type == childTypeSymlink }

func resolvedRoot(rootPageOffset int) ResolvedEntry {
	now := uint32(time.Now().Unix())
	return ResolvedEntry{
		InternalPath:     "",
		Type:             childTypeDir,
		Mode:             0o755,
		UID:              0,
		GID:              0,
		Atime:            now,
		Mtime:            now,
		Ctime:            now,
		Size:             0,
		ContentOffset:    rootPageOffset,
		ParentPageOffset: rootPageOffset,
		ChildOffset:      0,
	}
}

func resolvedFromChild(internalPath string, child ChildRecord, parentPageOffset int) ResolvedEntry {
	return ResolvedEntry{
		InternalPath:     internalPath,
		Type:             child.Type,
		Mode:             child.Mode,
		UID:              child.UID,
		GID:              child.GID,
		Atime:            child.Atime,
		Mtime:            child.LastUpdateAt,
		Ctime:            child.Ctime,
		Size:             child.Size,
		ContentOffset:    child.ContentOffset,
		ParentPageOffset: parentPageOffset,
		ChildOffset:      child.Offset,
	}
}

func ReadPayload(image *Image, clusters ClustersBlock, contentOffset int, logicalSize int, readCodec *codec.DecodeOptions) (string, error) {
	return ReadPayloadRange(image, clusters, contentOffset, logicalSize, 0, logicalSize, readCodec)
}

func ReadPayloadRange(image *Image, clusters ClustersBlock, contentOffset int, logicalSize int, offset int, length int, readCodec *codec.DecodeOptions) (string, error) {
	if logicalSize <= 0 || length <= 0 || offset >= logicalSize {
		return "", nil
	}
	if offset+length > logicalSize {
		length = logicalSize - offset
	}

	// Legacy file-level UFpk envelope (first page only).
	if readCodec != nil {
		first := ReadPage(image, clusters, contentOffset)
		head := image.Read(first.ContentOffset, min(first.ContentSize, 6))
		if len(head) >= 4 && string(head[:4]) == payloadMagicLegacy {
			raw := readRawPayloadConcat(image, clusters, contentOffset, logicalSize)
			decoded, err := codec.DecodePayload([]byte(raw), *readCodec)
			if err != nil {
				return "", err
			}
			if offset >= len(decoded) {
				return "", nil
			}
			end := offset + length
			if end > len(decoded) {
				end = len(decoded)
			}
			return string(decoded[offset:end]), nil
		}
	}

	logicalCursor := 0
	wantStart := offset
	wantEnd := offset + length
	var result []byte
	cursor := contentOffset

	for cursor != 0 && logicalCursor < logicalSize && len(result) < length {
		page := ReadPage(image, clusters, cursor)
		raw := image.Read(page.ContentOffset, page.ContentSize)

		var chunk []byte
		chunkLen := page.ContentSize
		if readCodec != nil {
			var encoded bool
			var err error
			chunk, chunkLen, encoded, err = codec.DecodePageChunk(raw, *readCodec)
			if err != nil {
				return "", err
			}
			if !encoded {
				if logicalSize < logicalCursor+chunkLen {
					chunkLen = logicalSize - logicalCursor
				}
				chunk = []byte(raw[:chunkLen])
			}
		} else {
			remaining := logicalSize - logicalCursor
			if chunkLen > remaining {
				chunkLen = remaining
			}
			chunk = []byte(raw[:chunkLen])
		}

		chunkStart := logicalCursor
		chunkEnd := logicalCursor + chunkLen
		if wantEnd > chunkStart && wantStart < chunkEnd {
			localStart := wantStart - chunkStart
			if localStart < 0 {
				localStart = 0
			}
			localEnd := wantEnd - chunkStart
			if localEnd > chunkLen {
				localEnd = chunkLen
			}
			if localEnd > localStart {
				result = append(result, chunk[localStart:localEnd]...)
			}
		}

		logicalCursor += chunkLen
		cursor = page.NextOffset
	}
	return string(result), nil
}

const payloadMagicLegacy = "UFpk"

func readRawPayloadConcat(image *Image, clusters ClustersBlock, contentOffset int, logicalSize int) string {
	cursor := contentOffset
	var result []byte
	remaining := logicalSize
	for remaining > 0 && cursor != 0 {
		page := ReadPage(image, clusters, cursor)
		take := page.ContentSize
		if take > remaining {
			take = remaining
		}
		result = append(result, image.Read(page.ContentOffset, take)...)
		remaining -= take
		cursor = page.NextOffset
	}
	return string(result)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func ResolvePath(
	image *Image,
	sb Superblock,
	clusters ClustersBlock,
	internalPath string,
	indexTrusted *bool,
	allowWrite bool,
) *ResolvedEntry {
	internalPath = normInternal(internalPath)
	if internalPath == "" {
		entry := resolvedRoot(int(sb.RootPageOffset))
		return &entry
	}

	if *indexTrusted && sb.IndexPageOffset != 0 {
		if viaIndex := resolveViaIndex(image, sb, clusters, internalPath); viaIndex != nil {
			if entry := hydrateFromChild(image, clusters, *viaIndex); entry != nil {
				return entry
			}
		}
		// Промах индекса не обнуляет его: иначе первая же запись нового
		// runtime-файла переводила все последующие include на обход дерева.
	}

	return resolveViaTree(image, sb, clusters, internalPath)
}

func resolveViaIndex(image *Image, sb Superblock, clusters ClustersBlock, internalPath string) *IndexRecord {
	header := ReadIndexHeader(image, clusters, int(sb.IndexPageOffset))
	hash := pathHash(internalPath, header.PathHashSeed)
	recordOffset := FindRecordOffset(image, clusters, int(sb.IndexPageOffset), hash)
	if recordOffset == nil {
		return nil
	}
	record, err := ReadIndexRecord(image, *recordOffset)
	if err != nil || record.Path != internalPath || record.Hash != hash {
		return nil
	}
	return &record
}

func hydrateFromChild(image *Image, clusters ClustersBlock, record IndexRecord) *ResolvedEntry {
	childOffset := record.ParentOffset + record.InnerParentOffset
	child, err := ReadChild(image, clusters, childOffset)
	if err != nil || child.Deleted || child.Name != basenameInternal(record.Path) {
		return nil
	}
	entry := resolvedFromChild(record.Path, child, record.ParentOffset)
	return &entry
}

func resolveViaTree(image *Image, sb Superblock, clusters ClustersBlock, internalPath string) *ResolvedEntry {
	segments := segmentsInternal(internalPath)
	dirOffset := int(sb.RootPageOffset)
	currentPath := ""

	for i, segment := range segments {
		child := FindChild(image, clusters, dirOffset, segment)
		if child == nil || child.Deleted {
			return nil
		}
		currentPath = joinInternal(currentPath, segment)
		isLast := i == len(segments)-1
		if isLast {
			entry := resolvedFromChild(currentPath, *child, dirOffset)
			return &entry
		}
		if !child.IsDir() {
			return nil
		}
		dirOffset = child.ContentOffset
	}
	return nil
}

func invalidateIndex(image *Image, sb *Superblock, indexTrusted *bool, allowWrite bool) {
	*indexTrusted = false
	if allowWrite && sb.IndexPageOffset != 0 {
		updated := sb.WithIndexPageOffset(0)
		_ = updated.Write(image)
		*sb = updated
	}
}
