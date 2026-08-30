package codec

import (
	"bytes"
	"compress/zlib"
	"crypto/aes"
	"crypto/cipher"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestParseCompressMode(t *testing.T) {
	if _, err := ParseCompressMode("bad"); err == nil {
		t.Fatal("expected error")
	}
	for _, tc := range []struct {
		raw  string
		want CompressMode
	}{
		{"", CompressOptimal},
		{"optimal", CompressOptimal},
		{"fast", CompressFast},
		{"high", CompressHigh},
	} {
		got, err := ParseCompressMode(tc.raw)
		if err != nil || got != tc.want {
			t.Fatalf("%q: got %v err %v", tc.raw, got, err)
		}
	}
}

func TestEncodeDecodePayloadRoundTrip(t *testing.T) {
	raw := []byte(strings.Repeat("hello ufsr ", 200))
	for _, mode := range []CompressMode{CompressFast, CompressOptimal, CompressHigh} {
		enc, err := EncodePayload(raw, EncodeOptions{Compress: mode, Password: "secret"})
		if err != nil {
			t.Fatal(err)
		}
		dec, err := DecodePayload(enc, DecodeOptions{Password: "secret"})
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(dec, raw) {
			t.Fatalf("mode %v mismatch", mode)
		}
	}
}

func TestEncodePayloadNoEnvelopeWhenPlain(t *testing.T) {
	raw := []byte("plain")
	out, err := EncodePayload(raw, EncodeOptions{})
	if err != nil || !bytes.Equal(out, raw) {
		t.Fatalf("got %q err %v", out, err)
	}
	dec, err := DecodePayload(raw, DecodeOptions{})
	if err != nil || !bytes.Equal(dec, raw) {
		t.Fatalf("decode plain: %v", err)
	}
}

func TestDecodePayloadErrors(t *testing.T) {
	enc, err := EncodePayload([]byte("x"), EncodeOptions{Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodePayload(enc, DecodeOptions{}); err == nil {
		t.Fatal("expected password error")
	}
	if _, err := DecodePayload(enc, DecodeOptions{Password: "wrong"}); err == nil {
		t.Fatal("expected decrypt error")
	}
	if _, err := DecodePayload([]byte("UFpk\x01\x04short"), DecodeOptions{Password: "p"}); err == nil {
		t.Fatal("expected short payload error")
	}
}

func TestEncryptNameDeterministic(t *testing.T) {
	a, err := EncryptName("nested", "pw")
	if err != nil {
		t.Fatal(err)
	}
	b, err := EncryptName("nested", "pw")
	if err != nil || a != b {
		t.Fatalf("expected deterministic names: %q vs %q", a, b)
	}
}

func TestEncryptDecryptNames(t *testing.T) {
	enc, err := EncryptName("hello.txt", "pass")
	if err != nil {
		t.Fatal(err)
	}
	if enc == "hello.txt" {
		t.Fatal("expected encrypted name")
	}
	dec, err := DecryptName(enc, "pass")
	if err != nil || dec != "hello.txt" {
		t.Fatalf("got %q err %v", dec, err)
	}
	if _, err := DecryptName("\x02!!!", "pass"); err == nil {
		t.Fatal("expected decode error")
	}
}

func TestEncryptPathRoundTrip(t *testing.T) {
	path := "nested/hello.txt"
	enc, err := EncryptPath(path, "pw")
	if err != nil {
		t.Fatal(err)
	}
	dec, err := DecryptPath(enc, "pw")
	if err != nil || dec != path {
		t.Fatalf("got %q err %v", dec, err)
	}
	if got, _ := EncryptPath(path, ""); got != path {
		t.Fatalf("empty password: %q", got)
	}
}

func TestJoinSplitPathHelpers(t *testing.T) {
	if joinPath(nil) != "" {
		t.Fatal("empty join")
	}
	if got := joinPath([]string{"a", "b"}); got != "a/b" {
		t.Fatalf("join: %q", got)
	}
	if got := splitPath("a/b"); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("split: %#v", got)
	}
	if got := splitPath("a//b"); len(got) != 2 {
		t.Fatalf("split double slash: %#v", got)
	}
}

func TestEncodeDecodePayloadCompressOnly(t *testing.T) {
	raw := []byte("compress me " + strings.Repeat("x", 100))
	enc, err := EncodePayload(raw, EncodeOptions{Compress: CompressHigh})
	if err != nil {
		t.Fatal(err)
	}
	dec, err := DecodePayload(enc, DecodeOptions{})
	if err != nil || !bytes.Equal(dec, raw) {
		t.Fatalf("round trip: %v", err)
	}
}

func TestEncryptNameEmpty(t *testing.T) {
	got, err := EncryptName("", "pw")
	if err != nil || got != "" {
		t.Fatalf("got %q err %v", got, err)
	}
}

func TestEncryptNameEmptyPassword(t *testing.T) {
	got, err := EncryptName("x", "")
	if err != nil || got != "x" {
		t.Fatalf("got %q err %v", got, err)
	}
	got, err = DecryptName("x", "")
	if err != nil || got != "x" {
		t.Fatalf("decrypt %q err %v", got, err)
	}
}

func TestMaxLogicalChunkEncoded(t *testing.T) {
	if n := MaxLogicalChunk(4096, EncodeOptions{Compress: CompressFast}); n <= 0 || n >= 4096 {
		t.Fatalf("got %d", n)
	}
	if n := MaxLogicalChunk(80, EncodeOptions{Password: "x"}); n != 64 {
		t.Fatalf("got %d", n)
	}
}

func TestEncodePayloadEncryptOnly(t *testing.T) {
	raw := []byte("secret")
	enc, err := EncodePayload(raw, EncodeOptions{Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	dec, err := DecodePayload(enc, DecodeOptions{Password: "p"})
	if err != nil || !bytes.Equal(dec, raw) {
		t.Fatalf("round trip: %v", err)
	}
}

func TestCompressDataNone(t *testing.T) {
	raw := []byte("plain")
	out, err := compressData(CompressNone, raw)
	if err != nil || !bytes.Equal(out, raw) {
		t.Fatal(err)
	}
}

func TestDecompressDataInvalidZlib(t *testing.T) {
	if _, err := decompressData(compressFast, []byte("not zlib")); err == nil {
		t.Fatal("expected zlib error")
	}
}

func TestCodecHookFailures(t *testing.T) {
	oldZlib := zlibNewWriterLevel
	oldRand := randReadFull
	oldAES := aesNewCipher
	oldGCM := cipherNewGCM
	oldWrite := zlibWriterWrite
	oldClose := zlibWriterClose
	t.Cleanup(func() {
		zlibNewWriterLevel = oldZlib
		randReadFull = oldRand
		aesNewCipher = oldAES
		cipherNewGCM = oldGCM
		zlibWriterWrite = oldWrite
		zlibWriterClose = oldClose
	})

	zlibNewWriterLevel = func(io.Writer, int) (*zlib.Writer, error) {
		return nil, fmt.Errorf("zlib fail")
	}
	if _, err := compressData(CompressFast, []byte("x")); err == nil {
		t.Fatal("expected compress error")
	}
	if _, err := EncodePayload([]byte("x"), EncodeOptions{Compress: CompressFast}); err == nil {
		t.Fatal("expected encode compress error")
	}
	if _, err := EncodePageChunk([]byte("x"), EncodeOptions{Compress: CompressFast}); err == nil {
		t.Fatal("expected page compress error")
	}

	zlibNewWriterLevel = oldZlib
	zlibWriterWrite = func(*zlib.Writer, []byte) (int, error) { return 0, fmt.Errorf("write fail") }
	if _, err := compressData(CompressFast, []byte("x")); err == nil {
		t.Fatal("expected write error")
	}
	zlibWriterWrite = oldWrite
	zlibWriterClose = func(*zlib.Writer) error { return fmt.Errorf("close fail") }
	if _, err := compressData(CompressFast, []byte("x")); err == nil {
		t.Fatal("expected close error")
	}
	zlibWriterClose = oldClose

	randReadFull = func(io.Reader, []byte) (int, error) { return 0, fmt.Errorf("rand fail") }
	if _, err := EncodePayload([]byte("x"), EncodeOptions{Password: "p"}); err == nil {
		t.Fatal("expected encrypt error")
	}
	if _, err := EncodePageChunk([]byte("x"), EncodeOptions{Password: "p"}); err == nil {
		t.Fatal("expected page encrypt error")
	}
	randReadFull = oldRand

	aesNewCipher = func([]byte) (cipher.Block, error) { return nil, fmt.Errorf("aes fail") }
	if _, err := EncryptName("n", "p"); err == nil {
		t.Fatal("expected name encrypt error")
	}
	if _, err := EncryptPath("a/b", "p"); err == nil {
		t.Fatal("expected path encrypt error")
	}
	if _, err := encryptData(make([]byte, 32), []byte("x")); err == nil {
		t.Fatal("expected encryptData cipher error")
	}
	if _, err := decryptData(make([]byte, 32), make([]byte, 32)); err == nil {
		t.Fatal("expected decrypt cipher error")
	}

	aesNewCipher = func(key []byte) (cipher.Block, error) { return aes.NewCipher(key) }
	cipherNewGCM = func(cipher.Block) (cipher.AEAD, error) { return nil, fmt.Errorf("gcm fail") }
	if _, err := EncryptName("n", "p"); err == nil {
		t.Fatal("expected gcm error")
	}
	if _, err := encryptData(make([]byte, 32), []byte("x")); err == nil {
		t.Fatal("expected encryptData gcm error")
	}
	if _, err := decryptData(make([]byte, 32), make([]byte, 32)); err == nil {
		t.Fatal("expected decryptData gcm error")
	}
}

func TestSplitPathEmpty(t *testing.T) {
	if splitPath("") != nil {
		t.Fatal("expected nil")
	}
}

func TestDecryptDataOpenError(t *testing.T) {
	key := deriveKey("pw")
	enc, err := encryptData(key, []byte("plain"))
	if err != nil {
		t.Fatal(err)
	}
	enc[len(enc)-1] ^= 0xff
	if _, err := decryptData(key, enc); err == nil {
		t.Fatal("expected gcm open error")
	}
}

func TestDecryptDataTooShort(t *testing.T) {
	if _, err := decryptData(make([]byte, 32), []byte{1, 2}); err == nil {
		t.Fatal("expected short error")
	}
}

func TestDecryptPathWrongPassword(t *testing.T) {
	enc, err := EncryptPath("a/b", "pw")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecryptPath(enc, "wrong"); err == nil {
		t.Fatal("expected decrypt error")
	}
}

func TestEncryptPathEmptyPassword(t *testing.T) {
	if got, err := DecryptPath("a/b", ""); err != nil || got != "a/b" {
		t.Fatalf("got %q %v", got, err)
	}
}
