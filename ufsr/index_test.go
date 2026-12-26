package ufsr

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	ufsrfs "github.com/raidkon-world/ufsr-utils/internal/ufsrfs"
)

func archiveIndexOffset(t *testing.T, path string) uint64 {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 24 {
		t.Fatal("short superblock")
	}
	return binary.LittleEndian.Uint64(raw[16:24])
}

func TestCreateKeepsPathIndex(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a", "b", "c.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "root.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "idx.ufsr")
	if err := Create(archive, src); err != nil {
		t.Fatal(err)
	}
	if archiveIndexOffset(t, archive) == 0 {
		t.Fatal("packed archive must keep path index")
	}

	fs, err := ufsrfs.FromFile(archive, ufsrfs.PackMount, true)
	if err != nil {
		t.Fatal(err)
	}
	info := fs.GetInfo(ufsrfs.PackMount + "/a/b/c.txt")
	if info == nil || !info.Exists() {
		t.Fatal("indexed file must resolve")
	}
	if archiveIndexOffset(t, archive) == 0 {
		t.Fatal("writable GetInfo must not wipe index")
	}
	missing := fs.GetInfo(ufsrfs.PackMount + "/no-such.txt")
	if missing != nil && missing.Exists() {
		t.Fatal("missing path must stay missing")
	}
	_ = fs.Flush()
	if archiveIndexOffset(t, archive) == 0 {
		t.Fatal("missing path must not wipe index")
	}
	got := fs.GetContent(ufsrfs.PackMount+"/root.txt", nil)
	if got == nil || *got != "x" {
		t.Fatalf("content after miss: %v", got)
	}
}

func TestCreateIndexSurvivesManyEntries(t *testing.T) {
	src := t.TempDir()
	for i := 0; i < 300; i++ {
		name := filepath.Join(src, "f"+itoa(i)+".txt")
		if err := os.WriteFile(name, []byte("v"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	archive := filepath.Join(t.TempDir(), "many.ufsr")
	if err := Create(archive, src); err != nil {
		t.Fatal(err)
	}
	if archiveIndexOffset(t, archive) == 0 {
		t.Fatal("multi-page index must be stored")
	}
	fs, err := ufsrfs.FromFile(archive, ufsrfs.PackMount, false)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	info := fs.GetInfo(ufsrfs.PackMount + "/f299.txt")
	if info == nil || !info.Exists() {
		t.Fatal("last packed file must resolve via index")
	}
	for i := 0; i < 300; i++ {
		got := fs.GetInfo(ufsrfs.PackMount + "/f" + itoa(i) + ".txt")
		if got == nil || !got.Exists() {
			t.Fatalf("file f%d.txt must resolve across index pages", i)
		}
	}
}

func TestCreateKeepsSiblingAfterLargeDirectory(t *testing.T) {
	src := t.TempDir()
	big := filepath.Join(src, "big")
	if err := os.MkdirAll(big, 0o755); err != nil {
		t.Fatal(err)
	}
	// Длинные имена оставляют хвост в конце страницы: сумма размеров детей
	// меньше фактической раскладки, и без запаса continuation затирает
	// следующий каталог.
	for i := 0; i < 80; i++ {
		name := filepath.Join(big, "child-"+itoa(i)+"-"+repeat("n", 180)+".txt")
		if err := os.WriteFile(name, []byte("v"+itoa(i)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(src, "zzz"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "zzz", "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	archive := filepath.Join(t.TempDir(), "wide.ufsr")
	if err := Create(archive, src); err != nil {
		t.Fatal(err)
	}
	fs, err := ufsrfs.FromFile(archive, ufsrfs.PackMount, false)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()

	keep := fs.GetContent(ufsrfs.PackMount+"/zzz/keep.txt", nil)
	if keep == nil || *keep != "keep" {
		t.Fatalf("sibling directory after a wide dir was overwritten: %v", keep)
	}
	for i := 0; i < 80; i++ {
		rel := "/big/child-" + itoa(i) + "-" + repeat("n", 180) + ".txt"
		got := fs.GetContent(ufsrfs.PackMount+rel, nil)
		if got == nil || *got != "v"+itoa(i) {
			t.Fatalf("wide directory child %d lost: %v", i, got)
		}
	}
}

func repeat(s string, n int) string {
	out := make([]byte, 0, len(s)*n)
	for i := 0; i < n; i++ {
		out = append(out, s...)
	}
	return string(out)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
