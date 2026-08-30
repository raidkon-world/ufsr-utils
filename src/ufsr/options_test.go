package ufsr

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ufs "github.com/raidkon-world/ufsr-utils/internal/unifiedfs"
	"github.com/raidkon-world/ufsr-utils/internal/codec"
	ufsrfs "github.com/raidkon-world/ufsr-utils/internal/ufsrfs"
)

func TestParseHelpers(t *testing.T) {
	if _, err := ParseEncryptNames("maybe"); err == nil {
		t.Fatal("expected error")
	}
	if v, err := ParseEncryptNames("false"); err != nil || v {
		t.Fatalf("false: %v %v", v, err)
	}
	if v, err := ParseEncryptNames(""); err != nil || !v {
		t.Fatalf("default true: %v %v", v, err)
	}
	if m, err := ParseCompressMode("fast"); err != nil || m != codec.CompressFast {
		t.Fatalf("fast: %v %v", m, err)
	}
}

func TestCreateCompressOnly(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "c.txt"), []byte(strings.Repeat("z", 200)), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "compress.ufsr")
	if err := CreateWith(CreateOptions{Compress: codec.CompressFast}, archive, src); err != nil {
		t.Fatal(err)
	}
	data, err := Cat(archive, "c.txt")
	if err != nil || string(data) != strings.Repeat("z", 200) {
		t.Fatalf("cat: %q %v", data, err)
	}
}

func TestApplyCreateTransformsCompressOnly(t *testing.T) {
	reg := &dirRegistry{entries: []registryItem{{path: "dir/file.txt", dir: false, mode: 0o644, size: 1}}}
	pending := []hostPending{{kind: pendingFile, internal: "dir/file.txt", data: "x"}}
	if err := applyCreateTransforms(reg, &pending, CreateOptions{Compress: codec.CompressFast}); err != nil {
		t.Fatal(err)
	}
	if reg.entries[0].path != "dir/file.txt" {
		t.Fatalf("path changed: %q", reg.entries[0].path)
	}
}

func TestLookupStoredMemberEncrypted(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "d", "hidden.txt"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "enc.ufsr")
	if err := CreateWith(CreateOptions{Password: "pw", EncryptNames: true}, archive, src); err != nil {
		t.Fatal(err)
	}
	fsBackend, err := openArchiveWith(OpenOptions{Password: "pw"}, archive)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lookupStoredMember(fsBackend, OpenOptions{Password: "pw"}, "d"); err == nil {
		t.Fatal("expected directory error")
	}
	if _, err := lookupStoredMember(fsBackend, OpenOptions{Password: "pw"}, "d/missing"); err == nil {
		t.Fatal("expected not found")
	}
	if _, err := lookupStoredMember(fsBackend, OpenOptions{Password: "wrong"}, "d/hidden.txt"); err == nil {
		t.Fatal("expected decrypt error")
	}
	p, err := lookupStoredMember(fsBackend, OpenOptions{Password: "pw"}, "d/hidden.txt")
	if err != nil || p == "" {
		t.Fatalf("lookup via walk: %q %v", p, err)
	}
}

func TestApplyCreateTransformsEncryptNames(t *testing.T) {
	reg := &dirRegistry{entries: []registryItem{
		{path: "", dir: true, mode: 0o755},
		{path: "a.txt", mode: 0o644, size: 1},
	}}
	pending := []hostPending{{kind: pendingFile, internal: "a.txt", data: "x"}}
	if err := applyCreateTransforms(reg, &pending, CreateOptions{Password: "pw", EncryptNames: true}); err != nil {
		t.Fatal(err)
	}
	if reg.entries[1].path == "a.txt" {
		t.Fatal("expected encrypted path")
	}
}

func TestApplyCreateTransformsRegistryError(t *testing.T) {
	old := encryptInternalPath
	t.Cleanup(func() { encryptInternalPath = old })
	encryptInternalPath = func(string, string) (string, error) { return "", errors.New("enc fail") }
	reg := &dirRegistry{entries: []registryItem{{path: "a.txt", mode: 0o644, size: 1}}}
	pending := []hostPending{{kind: pendingFile, internal: "a.txt", data: "x"}}
	if err := applyCreateTransforms(reg, &pending, CreateOptions{Password: "pw", EncryptNames: true}); err == nil {
		t.Fatal("expected error")
	}
}

func TestApplyCreateTransformsPendingError(t *testing.T) {
	old := encryptInternalPath
	t.Cleanup(func() { encryptInternalPath = old })
	encryptInternalPath = func(string, string) (string, error) { return "", errors.New("enc fail") }
	reg := &dirRegistry{entries: []registryItem{{path: "", dir: true, mode: 0o755}}}
	pending := []hostPending{{kind: pendingFile, internal: "a.txt", data: "x"}}
	if err := applyCreateTransforms(reg, &pending, CreateOptions{Password: "pw", EncryptNames: true}); err == nil {
		t.Fatal("expected error")
	}
}

func TestLookupStoredMemberNotFoundPlain(t *testing.T) {
	fsBackend, err := openArchiveWith(OpenOptions{}, testArchivePath(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lookupStoredMember(fsBackend, OpenOptions{}, "missing.txt"); err == nil {
		t.Fatal("expected not found")
	}
}

func TestCreateViaGoApplyTransformsError(t *testing.T) {
	old := encryptInternalPath
	t.Cleanup(func() { encryptInternalPath = old })
	encryptInternalPath = func(string, string) (string, error) { return "", errors.New("transform fail") }
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := createViaGo(CreateOptions{Password: "pw", EncryptNames: true}, filepath.Join(t.TempDir(), "fail.ufsr"), src); err == nil {
		t.Fatal("expected transform error")
	}
}

func TestLookupStoredMemberWalkError(t *testing.T) {
	old := archiveListWalk
	t.Cleanup(func() { archiveListWalk = old })
	archiveListWalk = func(ufs.Fs, string, string, *[]Entry) error { return errors.New("walk fail") }
	fsBackend, err := openArchiveWith(OpenOptions{Password: "pw"}, testArchivePath(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lookupStoredMember(fsBackend, OpenOptions{Password: "pw"}, "missing"); err == nil {
		t.Fatal("expected walk error")
	}
}

func TestCreateViaGoMultipleSources(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.txt"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "multi.ufsr")
	if err := createViaGo(CreateOptions{Compress: codec.CompressFast, Password: "pw"}, archive, filepath.Join(root, "a.txt"), filepath.Join(root, "b.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestCreateViaGoSymlinkPlain(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "t.txt"), []byte("t"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("t.txt", filepath.Join(root, "lnk")); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "sym-plain.ufsr")
	if err := createViaGo(CreateOptions{}, archive, root); err != nil {
		t.Fatal(err)
	}
}

func TestLookupStoredMemberDirectoryPlain(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "d", "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "dir.ufsr")
	if err := Create(archive, src); err != nil {
		t.Fatal(err)
	}
	fsBackend, err := openArchiveWith(OpenOptions{}, archive)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lookupStoredMember(fsBackend, OpenOptions{}, "d"); err == nil {
		t.Fatal("expected directory error")
	}
}

func TestCreateViaGoSymlinkWithPassword(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "t.txt"), []byte("t"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("t.txt", filepath.Join(root, "lnk")); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "sym-pass.ufsr")
	if err := createViaGo(CreateOptions{Password: "pw"}, archive, root); err != nil {
		t.Fatal(err)
	}
}

func TestLookupStoredMemberDirectPath(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "plain.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "plain.ufsr")
	if err := CreateWith(CreateOptions{Password: "pw", EncryptNames: false}, archive, src); err != nil {
		t.Fatal(err)
	}
	fsBackend, err := openArchiveWith(OpenOptions{Password: "pw"}, archive)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lookupStoredMember(fsBackend, OpenOptions{Password: "pw"}, "plain.txt"); err != nil {
		t.Fatal(err)
	}
}

func TestListWithWalkError(t *testing.T) {
	oldWalk := archiveWalk
	t.Cleanup(func() { archiveWalk = oldWalk })
	archiveWalk = func(ufs.Fs, string, string, *[]Entry) error { return errors.New("walk fail") }
	if _, err := ListWith(OpenOptions{}, testArchivePath(t)); err == nil {
		t.Fatal("expected walk error")
	}
}

func TestCreateViaGoReopenError(t *testing.T) {
	oldFrom := archiveFromFile
	t.Cleanup(func() { archiveFromFile = oldFrom })
	calls := 0
	archiveFromFile = func(path, mount string, allowWrite bool) (*ufsrfs.UfsrFs, error) {
		calls++
		if calls == 2 {
			return nil, errors.New("reopen fail")
		}
		return ufsrfs.FromFile(path, mount, allowWrite)
	}
	src := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "r.ufsr"), src); err == nil {
		t.Fatal("expected reopen error")
	}
}

func TestListWithWrongPassword(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "n.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "names.ufsr")
	if err := CreateWith(CreateOptions{Password: "pw", EncryptNames: true}, archive, src); err != nil {
		t.Fatal(err)
	}
	if _, err := ListWith(OpenOptions{Password: "wrong"}, archive); err == nil {
		t.Fatal("expected decrypt error")
	}
}

func TestCreateEncryptNamesSingleFile(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "one.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "single.ufsr")
	if err := CreateWith(CreateOptions{Password: "pw", EncryptNames: true}, archive, src); err != nil {
		t.Fatal(err)
	}
}

func TestPackEncryptedNestedList(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "nested", "world.txt"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "pack.ufsr")
	opts := CreateOptions{Password: "pw", EncryptNames: true}

	dir := filepath.Dir(archive)
	if dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(archive, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	fsBackend, err := archiveFromFile(archive, defaultMount, true)
	if err != nil {
		t.Fatal(err)
	}
	reg := &dirRegistry{entries: []registryItem{{path: "", dir: true, mode: 0o755}}}
	var pending []hostPending
	if err := collectHostSource(reg, &pending, src, ""); err != nil {
		t.Fatal(err)
	}
	if err := applyCreateTransforms(reg, &pending, opts); err != nil {
		t.Fatal(err)
	}
	fsBackend.InitRegistryFiles(reg)
	fsBackend, err = archiveFromFile(archive, defaultMount, true)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := List(archive)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) < 2 {
		t.Fatalf("expected packed entries, got %#v", entries)
	}
	for _, ent := range entries {
		if ent.Type != TypeFile {
			continue
		}
		if _, err := Cat(archive, ent.Name); err != nil {
			t.Fatalf("cat packed %q: %v", ent.Name, err)
		}
	}
	for _, item := range pending {
		if item.kind != pendingFile {
			continue
		}
		enc := encodeOpts(opts)
		fsBackend.SetWriteCodec(&enc)
		if putArchiveContent(fsBackend, defaultMount+"/"+item.internal, item.data) == nil {
			t.Fatalf("put content failed for %q", item.internal)
		}
	}
}

func TestCreateEncryptNamesNestedOnly(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "nested", "world.txt"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "nested.ufsr")
	opts := CreateOptions{Password: "pw", EncryptNames: true}
	if err := createViaGo(opts, archive, src); err != nil {
		t.Fatalf("create: %v", err)
	}
}

func TestCreateWithCompressEncrypt(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "hello.txt"), []byte("secret data\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "nested", "world.txt"), []byte("world\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	archive := filepath.Join(t.TempDir(), "secure.ufsr")
	opts := CreateOptions{
		Compress:     codec.CompressOptimal,
		Password:     "test-pass",
		EncryptNames: true,
	}
	if err := CreateWith(opts, archive, src); err != nil {
		t.Fatal(err)
	}

	if _, err := Cat(archive, "hello.txt"); err == nil {
		t.Fatal("expected encrypted read without password")
	}
	data, err := CatWith(OpenOptions{Password: "test-pass"}, archive, "hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "secret data\n" {
		t.Fatalf("cat: %q", data)
	}

	entries, err := ListWith(OpenOptions{Password: "test-pass"}, archive)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, ent := range entries {
		names[ent.Name] = true
	}
	if !names["hello.txt"] || !names["nested/world.txt"] {
		t.Fatalf("names: %#v", names)
	}

	dest := t.TempDir()
	if err := ExtractWith(OpenOptions{Password: "test-pass"}, archive, dest); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "hello.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "secret data\n" {
		t.Fatalf("extract: %q", got)
	}
}

func TestCreateWithEncryptNamesFalse(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "plain.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "plain-names.ufsr")
	opts := CreateOptions{Password: "pw", EncryptNames: false}
	if err := CreateWith(opts, archive, src); err != nil {
		t.Fatal(err)
	}
	entries, err := List(archive)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ent := range entries {
		if ent.Name == "plain.txt" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected plain name: %#v", entries)
	}
}

func TestApplyCreateTransformsNoOp(t *testing.T) {
	reg := &dirRegistry{entries: []registryItem{{path: "a.txt", mode: 0o644, size: 1}}}
	pending := []hostPending{{kind: pendingFile, internal: "a.txt", data: "x"}}
	if err := applyCreateTransforms(reg, &pending, CreateOptions{}); err != nil {
		t.Fatal(err)
	}
}

func TestCatPartialRangeEncrypted(t *testing.T) {
	src := t.TempDir()
	payload := []byte("abcdefghijklmnopqrstuvwxyz")
	if err := os.WriteFile(filepath.Join(src, "big.txt"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "big.ufsr")
	opts := CreateOptions{Compress: codec.CompressFast, Password: "pw"}
	if err := CreateWith(opts, archive, src); err != nil {
		t.Fatal(err)
	}
	slice, err := CatWith(OpenOptions{Password: "pw"}, archive, "big.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(slice) != string(payload) {
		t.Fatalf("full cat: %q", slice)
	}
}
