package codec

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
)

var (
	zlibNewWriterLevel = zlib.NewWriterLevel
	randReadFull       = io.ReadFull
	aesNewCipher       = aes.NewCipher
	cipherNewGCM       = cipher.NewGCM
	zlibWriterWrite    = func(w *zlib.Writer, p []byte) (int, error) { return w.Write(p) }
	zlibWriterClose    = func(w *zlib.Writer) error { return w.Close() }
)

const (
	payloadMagic   = "UFpk"
	payloadVersion = 1

	flagCompressMask = 0x03
	flagEncrypted    = 0x04

	compressNone    = 0
	compressFast    = 1
	compressOptimal = 2
	compressHigh    = 3

	namePrefix = "\x02"
)

// CompressMode selects zlib compression level for archive payloads.
type CompressMode int

const (
	CompressNone CompressMode = iota
	CompressFast
	CompressOptimal
	CompressHigh
)

// EncodeOptions controls payload and optional name encoding.
type EncodeOptions struct {
	Compress     CompressMode
	Password     string
	EncryptNames bool
}

// DecodeOptions supplies the password for encrypted archives.
type DecodeOptions struct {
	Password string
}

func ParseCompressMode(raw string) (CompressMode, error) {
	switch raw {
	case "", "optimal":
		return CompressOptimal, nil
	case "fast":
		return CompressFast, nil
	case "high":
		return CompressHigh, nil
	default:
		return CompressNone, fmt.Errorf("invalid compress mode %q (want fast, optimal, high)", raw)
	}
}

func (m CompressMode) zlibLevel() int {
	switch m {
	case CompressFast:
		return flate.BestSpeed
	case CompressHigh:
		return flate.BestCompression
	default:
		return flate.DefaultCompression
	}
}

func (m CompressMode) flagBits() byte {
	switch m {
	case CompressFast:
		return compressFast
	case CompressOptimal:
		return compressOptimal
	case CompressHigh:
		return compressHigh
	default:
		return compressNone
	}
}

func deriveKey(password string) []byte {
	sum := sha256.Sum256([]byte("ufsr-v1:" + password))
	return sum[:]
}

func deriveNameNonce(password, name string) []byte {
	sum := sha256.Sum256([]byte("ufsr-name-nonce:" + password + ":" + name))
	return sum[:12]
}

func encryptDataWithNonce(key, nonce []byte, plain []byte) ([]byte, error) {
	block, err := aesNewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipherNewGCM(block)
	if err != nil {
		return nil, err
	}
	return append(nonce, gcm.Seal(nil, nonce, plain, nil)...), nil
}

func compressData(mode CompressMode, raw []byte) ([]byte, error) {
	if mode == CompressNone {
		return raw, nil
	}
	var buf bytes.Buffer
	w, err := zlibNewWriterLevel(&buf, mode.zlibLevel())
	if err != nil {
		return nil, err
	}
	if _, err := zlibWriterWrite(w, raw); err != nil {
		return nil, err
	}
	if err := zlibWriterClose(w); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func decompressData(flags byte, data []byte) ([]byte, error) {
	level := flags & flagCompressMask
	if level == compressNone {
		return data, nil
	}
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func encryptData(key []byte, plain []byte) ([]byte, error) {
	block, err := aesNewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipherNewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := randReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return append(nonce, gcm.Seal(nil, nonce, plain, nil)...), nil
}

func decryptData(key []byte, data []byte) ([]byte, error) {
	block, err := aesNewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipherNewGCM(block)
	if err != nil {
		return nil, err
	}
	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return nil, fmt.Errorf("encrypted payload too short")
	}
	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	return gcm.Open(nil, nonce, ciphertext, nil)
}

// EncodePayload compresses and/or encrypts file payload bytes.
func EncodePayload(raw []byte, opts EncodeOptions) ([]byte, error) {
	compressed, err := compressData(opts.Compress, raw)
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
	if flags == 0 {
		return raw, nil
	}
	out := make([]byte, 0, 6+len(body))
	out = append(out, payloadMagic...)
	out = append(out, payloadVersion, flags)
	out = append(out, body...)
	return out, nil
}

// DecodePayload reverses EncodePayload when the UFSR payload envelope is present.
func DecodePayload(data []byte, opts DecodeOptions) ([]byte, error) {
	if len(data) < 6 || string(data[:4]) != payloadMagic || data[4] != payloadVersion {
		return data, nil
	}
	flags := data[5]
	body := data[6:]
	plain := body
	if flags&flagEncrypted != 0 {
		if opts.Password == "" {
			return nil, fmt.Errorf("archive is encrypted; password required")
		}
		var err error
		plain, err = decryptData(deriveKey(opts.Password), body)
		if err != nil {
			return nil, fmt.Errorf("decrypt payload: %w", err)
		}
	}
	return decompressData(flags, plain)
}

// EncryptName encodes one path segment for storage in an encrypted archive.
func EncryptName(name, password string) (string, error) {
	if password == "" || name == "" {
		return name, nil
	}
	key := deriveKey(password)
	nonce := deriveNameNonce(password, name)
	enc, err := encryptDataWithNonce(key, nonce, []byte(name))
	if err != nil {
		return "", err
	}
	return namePrefix + base64.RawURLEncoding.EncodeToString(enc), nil
}

// DecryptName decodes a path segment written with EncryptName.
func DecryptName(name, password string) (string, error) {
	if password == "" || name == "" || !bytes.HasPrefix([]byte(name), []byte(namePrefix)) {
		return name, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(name[len(namePrefix):])
	if err != nil {
		return "", fmt.Errorf("decode name: %w", err)
	}
	plain, err := decryptData(deriveKey(password), raw)
	if err != nil {
		return "", fmt.Errorf("decrypt name: %w", err)
	}
	return string(plain), nil
}

// EncryptPath encrypts each slash-separated segment.
func EncryptPath(path, password string) (string, error) {
	if password == "" {
		return path, nil
	}
	parts := splitPath(path)
	for i, part := range parts {
		enc, err := EncryptName(part, password)
		if err != nil {
			return "", err
		}
		parts[i] = enc
	}
	return joinPath(parts), nil
}

// DecryptPath decrypts each slash-separated segment.
func DecryptPath(path, password string) (string, error) {
	if password == "" {
		return path, nil
	}
	parts := splitPath(path)
	for i, part := range parts {
		dec, err := DecryptName(part, password)
		if err != nil {
			return "", err
		}
		parts[i] = dec
	}
	return joinPath(parts), nil
}

func splitPath(path string) []string {
	if path == "" {
		return nil
	}
	var parts []string
	start := 0
	for i := 0; i < len(path); i++ {
		if path[i] == '/' {
			if i > start {
				parts = append(parts, path[start:i])
			}
			start = i + 1
		}
	}
	if start < len(path) {
		parts = append(parts, path[start:])
	}
	return parts
}

func joinPath(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	out := parts[0]
	for _, p := range parts[1:] {
		out += "/" + p
	}
	return out
}
