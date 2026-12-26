package codec

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestEncodeDecodePageChunk(t *testing.T) {
	raw := []byte(strings.Repeat("page ", 400))
	opts := EncodeOptions{Compress: CompressOptimal, Password: "secret"}
	env, err := EncodePageChunk(raw, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(env, []byte("Up")) {
		t.Fatal("expected page envelope")
	}
	plain, n, encoded, err := DecodePageChunk(env, DecodeOptions{Password: "secret"})
	if err != nil || !encoded || n != len(raw) || !bytes.Equal(plain, raw) {
		t.Fatalf("round trip: n=%d encoded=%v err=%v", n, encoded, err)
	}
}

func TestDecodePageChunkPlain(t *testing.T) {
	raw := []byte("plain")
	plain, n, encoded, err := DecodePageChunk(raw, DecodeOptions{})
	if err != nil || encoded || n != len(raw) || string(plain) != "plain" {
		t.Fatalf("plain: %#v err=%v", plain, err)
	}
}

func TestDecodePageChunkErrors(t *testing.T) {
	bad := append([]byte("Up"), 1, 0, 0, 0, 0, 0)
	if _, _, _, err := DecodePageChunk(bad, DecodeOptions{}); err == nil {
		t.Fatal("expected invalid envelope")
	}
	env, err := EncodePageChunk([]byte("secret"), EncodeOptions{Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := DecodePageChunk(env, DecodeOptions{}); err == nil {
		t.Fatal("expected password error")
	}
	if _, _, _, err := DecodePageChunk(env, DecodeOptions{Password: "wrong"}); err == nil {
		t.Fatal("expected decrypt error")
	}
	corrupt := append([]byte(nil), env...)
	corrupt[len(corrupt)-1] ^= 0xff
	if _, _, _, err := DecodePageChunk(corrupt, DecodeOptions{Password: "p"}); err == nil {
		t.Fatal("expected corrupt page error")
	}
}

func TestDecodePageChunkLogicalLenTrim(t *testing.T) {
	env, err := EncodePageChunk([]byte("abc"), EncodeOptions{Compress: CompressFast})
	if err != nil {
		t.Fatal(err)
	}
	env[4] = 10
	env[5] = 0
	plain, n, encoded, err := DecodePageChunk(env, DecodeOptions{})
	if err != nil || !encoded || n != 3 || string(plain) != "abc" {
		t.Fatalf("trim: n=%d plain=%q err=%v", n, plain, err)
	}
}

func TestDecodePageChunkDecompressError(t *testing.T) {
	env, err := EncodePageChunk([]byte("data"), EncodeOptions{Compress: CompressFast, Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	env[len(env)-1] ^= 0xff
	if _, _, _, err := DecodePageChunk(env, DecodeOptions{Password: "p"}); err == nil {
		t.Fatal("expected decompress error")
	}
}

func TestDecodePageChunkCompressOnlyCorrupt(t *testing.T) {
	env, err := EncodePageChunk([]byte("plain"), EncodeOptions{Compress: CompressFast})
	if err != nil {
		t.Fatal(err)
	}
	env[len(env)-1] ^= 0xff
	if _, _, _, err := DecodePageChunk(env, DecodeOptions{}); err == nil {
		t.Fatal("expected decompress error")
	}
}

func TestEncodePageChunkPlainPassthrough(t *testing.T) {
	raw := []byte("raw")
	out, err := EncodePageChunk(raw, EncodeOptions{})
	if err != nil || !bytes.Equal(out, raw) {
		t.Fatalf("got %q err %v", out, err)
	}
}

func TestEncodePageChunkEncryptAfterCompressError(t *testing.T) {
	old := randReadFull
	t.Cleanup(func() { randReadFull = old })
	randReadFull = func(io.Reader, []byte) (int, error) { return 0, fmt.Errorf("rand fail") }
	if _, err := EncodePageChunk([]byte("x"), EncodeOptions{Compress: CompressFast, Password: "p"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestMaxLogicalChunkPlain(t *testing.T) {
	if n := MaxLogicalChunk(4096, EncodeOptions{}); n != 4096 {
		t.Fatalf("got %d", n)
	}
}
