package ufsr_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	ufsrlib "github.com/raidkon-world/ufsr-utils/ufsr"
)

func testFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join("..", "testdata", "hello.ufsr")
	if _, err := os.Stat(path); err != nil {
		t.Skip("testdata/hello.ufsr missing; run: make testdata")
	}
	return path
}

func TestFixtureImageCatList(t *testing.T) {
	archive := testFixture(t)

	data, err := ufsrlib.Cat(archive, "hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "Hi\n" {
		t.Fatalf("cat: %q", data)
	}

	entries, err := ufsrlib.List(archive)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ent := range entries {
		if ent.Name == "hello.txt" && ent.Type == ufsrlib.TypeFile {
			found = true
		}
	}
	if !found {
		t.Fatalf("list: %#v", entries)
	}

	dest := t.TempDir()
	if err := ufsrlib.Extract(archive, dest, "hello.txt"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "hello.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Fatalf("extract: %q", got)
	}
}

func TestCreateListCatExtract(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "hello.txt"), []byte("hello ufsr\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "nested", "world.txt"), []byte("world\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	archive := filepath.Join(t.TempDir(), "test.ufsr")
	if err := ufsrlib.Create(archive, src); err != nil {
		t.Fatal(err)
	}

	entries, err := ufsrlib.List(archive)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]ufsrlib.Type{}
	for _, ent := range entries {
		names[ent.Name] = ent.Type
	}
	if names["hello.txt"] != ufsrlib.TypeFile {
		t.Fatalf("hello.txt missing: %#v", names)
	}
	if names["nested/world.txt"] != ufsrlib.TypeFile {
		t.Fatalf("nested/world.txt missing: %#v", names)
	}

	data, err := ufsrlib.Cat(archive, "hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello ufsr\n" {
		t.Fatalf("cat: %q", data)
	}

	dest := t.TempDir()
	if err := ufsrlib.Extract(archive, dest); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "nested", "world.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "world\n" {
		t.Fatalf("extract nested: %q", got)
	}
}

func TestExtractSelectedMember(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "b.txt"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}

	archive := filepath.Join(t.TempDir(), "pick.ufsr")
	if err := ufsrlib.Create(archive, src); err != nil {
		t.Fatal(err)
	}

	dest := t.TempDir()
	if err := ufsrlib.Extract(archive, dest, "a.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "b.txt")); !os.IsNotExist(err) {
		t.Fatalf("b.txt should not be extracted: %v", err)
	}
}

func TestInfo(t *testing.T) {
	archive := testFixture(t)
	text, err := ufsrlib.Info(archive)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "UFSR 0.0.1") || !strings.Contains(text, "entries:") {
		t.Fatalf("info: %s", text)
	}
}

func TestWalk(t *testing.T) {
	archive := testFixture(t)
	var seen []string
	if err := ufsrlib.Walk(archive, func(ent ufsrlib.Entry) error {
		seen = append(seen, ent.Name)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(seen) < 1 {
		t.Fatalf("walk: %#v", seen)
	}
}
