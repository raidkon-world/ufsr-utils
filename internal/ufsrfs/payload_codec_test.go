package ufsrfs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/raidkon-world/ufsr-utils/internal/codec"
	"github.com/raidkon-world/ufsr-utils/internal/stream"
	ufs "github.com/raidkon-world/ufsr-utils/internal/unifiedfs"
	ufsrfs "github.com/raidkon-world/ufsr-utils/internal/ufsrfs"
)

type regEntry struct {
	path string
	dir  bool
	mode uint32
	size int64
}

func (e regEntry) GetType() ufs.RegistryEntryType {
	if e.dir {
		return ufs.RegistryEntryDir
	}
	return ufs.RegistryEntryFile
}
func (e regEntry) GetPath() string    { return e.path }
func (e regEntry) GetUid() int        { return 0 }
func (e regEntry) GetGid() int        { return 0 }
func (e regEntry) GetMode() uint32    { return e.mode }
func (e regEntry) GetSizeBytes() int64 { return e.size }
func (e regEntry) IsDir() bool        { return e.dir }
func (e regEntry) IsFile() bool       { return !e.dir }

type testReg struct {
	entries []regEntry
}

func (r testReg) All() []ufs.RegistryEntry {
	out := make([]ufs.RegistryEntry, len(r.entries))
	for i := range r.entries {
		out[i] = r.entries[i]
	}
	return out
}

func initWritableFS(t *testing.T) *ufsrfs.UfsrFs {
	t.Helper()
	archive := filepath.Join(t.TempDir(), "codec.ufsr")
	if err := os.WriteFile(archive, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	fs, err := ufsrfs.FromFile(archive, ufsrfs.PackMount, true)
	if err != nil {
		t.Fatal(err)
	}
	fs.InitRegistryFiles(testReg{entries: []regEntry{{path: "", dir: true, mode: 0o755}}})
	return fs
}

func TestEncodedPayloadRoundTripAndRangeRead(t *testing.T) {
	fs := initWritableFS(t)

	enc := codec.EncodeOptions{Compress: codec.CompressFast, Password: "pw"}
	fs.SetWriteCodec(&enc)
	payload := strings.Repeat("ABCDEFGHIJ", 500)
	if n := fs.PutContent(ufsrfs.PackMount+"/big.bin", payload, nil); n == nil {
		t.Fatal("put failed")
	}

	dec := codec.DecodeOptions{Password: "pw"}
	fs.SetReadCodec(&dec)
	got := fs.GetContent(ufsrfs.PackMount+"/big.bin", nil)
	if got == nil || *got != payload {
		t.Fatal("full read mismatch")
	}

	r := fs.Open(ufsrfs.PackMount+"/big.bin", "r", nil)
	if r == nil {
		t.Fatal("open failed")
	}
	defer r.Close()
	if r.Seek(100, stream.SeekBegin) != 100 {
		t.Fatal("seek")
	}
	chunk := string(r.Read(50))
	if chunk != payload[100:150] {
		t.Fatalf("range read: %q", chunk)
	}
}

func TestEncodedPayloadEmptyContent(t *testing.T) {
	fs := initWritableFS(t)
	enc := codec.EncodeOptions{Compress: codec.CompressOptimal}
	fs.SetWriteCodec(&enc)

	if n := fs.PutContent(ufsrfs.PackMount+"/empty.bin", "", nil); n == nil {
		t.Fatal("put empty payload panicked or failed")
	}

	dec := codec.DecodeOptions{}
	fs.SetReadCodec(&dec)
	info := fs.GetInfo(ufsrfs.PackMount + "/empty.bin")
	if info == nil {
		t.Fatal("empty entry missing")
	}
	if size := info.GetSize(); size == nil || *size != 0 {
		t.Fatalf("empty size: %v", size)
	}
	if got := fs.GetContent(ufsrfs.PackMount+"/empty.bin", nil); got == nil || *got != "" {
		t.Fatalf("empty content: %v", got)
	}
}

func TestEncodedPayloadEmptyContentEncrypted(t *testing.T) {
	fs := initWritableFS(t)
	enc := codec.EncodeOptions{Compress: codec.CompressFast, Password: "pw"}
	fs.SetWriteCodec(&enc)

	if n := fs.PutContent(ufsrfs.PackMount+"/empty.bin", "", nil); n == nil {
		t.Fatal("put empty encrypted payload failed")
	}

	dec := codec.DecodeOptions{Password: "pw"}
	fs.SetReadCodec(&dec)
	if got := fs.GetContent(ufsrfs.PackMount+"/empty.bin", nil); got == nil || *got != "" {
		t.Fatalf("empty encrypted content: %v", got)
	}
}

func TestReadPayloadRangeEncoded(t *testing.T) {
	fs := initWritableFS(t)
	enc := codec.EncodeOptions{Compress: codec.CompressOptimal, Password: "key"}
	fs.SetWriteCodec(&enc)
	body := strings.Repeat("x", 3000)
	if fs.PutContent(ufsrfs.PackMount+"/f.bin", body, nil) == nil {
		t.Fatal("put")
	}
	dec := codec.DecodeOptions{Password: "key"}
	fs.SetReadCodec(&dec)

	info := fs.GetInfo(ufsrfs.PackMount + "/f.bin")
	if info == nil || info.GetSize() == nil {
		t.Fatal("info")
	}
	size := int(*info.GetSize())

	image, err := ufsrfs.OpenImage(fs.ImagePath(), false)
	if err != nil {
		t.Fatal(err)
	}
	sb, err := ufsrfs.ReadSuperblock(image)
	if err != nil {
		t.Fatal(err)
	}
	cl, err := ufsrfs.ClustersFromImage(image, sb)
	if err != nil {
		t.Fatal(err)
	}

	trusted := true
	entry := ufsrfs.ResolvePath(image, sb, cl, "f.bin", &trusted, false)
	if entry == nil {
		t.Fatal("resolve")
	}
	part, err := ufsrfs.ReadPayloadRange(image, cl, entry.ContentOffset, size, 10, 20, &dec)
	if err != nil {
		t.Fatal(err)
	}
	if part != body[10:30] {
		t.Fatalf("got %q", part)
	}
}
