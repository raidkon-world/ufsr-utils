package codec

import (
	"encoding/binary"
	"fmt"
)

const (
	pageMagic      = "Up"
	pageVersion    = 1
	PageEnvelopeSz = 8 // Up(2) + ver(1) + flags(1) + logical u16(2) + encoded u16(2)
)

// EncodePageChunk compresses/encrypts one logical page chunk and wraps it in a page envelope.
func EncodePageChunk(plain []byte, opts EncodeOptions) ([]byte, error) {
	if opts.Compress == CompressNone && opts.Password == "" {
		return plain, nil
	}
	compressed, err := compressData(opts.Compress, plain)
	if err != nil {
		return nil, err
	}
	body := compressed
	flags := opts.Compress.flagBits()
	if opts.Password != "" {
		key := deriveKey(opts.Password)
		body, err = encryptData(key, compressed)
		if err != nil {
			return nil, err
		}
		flags |= flagEncrypted
	}
	out := make([]byte, 0, PageEnvelopeSz+len(body))
	out = append(out, pageMagic...)
	out = append(out, pageVersion, flags)
	var lenBuf [2]byte
	binary.LittleEndian.PutUint16(lenBuf[:], uint16(len(plain)))
	out = append(out, lenBuf[:]...)
	binary.LittleEndian.PutUint16(lenBuf[:], uint16(len(body)))
	out = append(out, lenBuf[:]...)
	out = append(out, body...)
	return out, nil
}

// DecodePageChunk decodes a page content area. Returns plaintext, logical length contributed
// by this page, and whether the page used an envelope.
func DecodePageChunk(data []byte, opts DecodeOptions) ([]byte, int, bool, error) {
	if len(data) < PageEnvelopeSz || string(data[:2]) != pageMagic || data[2] != pageVersion {
		return data, len(data), false, nil
	}
	flags := data[3]
	logicalLen := int(binary.LittleEndian.Uint16(data[4:6]))
	encodedLen := int(binary.LittleEndian.Uint16(data[6:8]))
	if encodedLen <= 0 || PageEnvelopeSz+encodedLen > len(data) {
		return nil, 0, true, fmt.Errorf("invalid page envelope")
	}
	body := data[PageEnvelopeSz : PageEnvelopeSz+encodedLen]
	plain := body
	if flags&flagEncrypted != 0 {
		if opts.Password == "" {
			return nil, 0, true, fmt.Errorf("archive is encrypted; password required")
		}
		var err error
		plain, err = decryptData(deriveKey(opts.Password), body)
		if err != nil {
			return nil, 0, true, fmt.Errorf("decrypt page: %w", err)
		}
	}
	plain, err := decompressData(flags, plain)
	if err != nil {
		return nil, 0, true, err
	}
	if logicalLen > len(plain) {
		logicalLen = len(plain)
	}
	return plain[:logicalLen], logicalLen, true, nil
}

// MaxLogicalChunk estimates a safe plaintext chunk size for a page content capacity.
func MaxLogicalChunk(contentCapacity int, opts EncodeOptions) int {
	if opts.Compress == CompressNone && opts.Password == "" {
		return contentCapacity
	}
	chunk := contentCapacity - PageEnvelopeSz - 32
	if chunk < 64 {
		chunk = 64
	}
	return chunk
}
