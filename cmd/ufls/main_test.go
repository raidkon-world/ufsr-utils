package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	ufsrlib "github.com/raidkon-world/ufsr-utils/ufsr"
)

func testArchive(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "testdata", "hello.ufsr"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Skip("testdata/hello.ufsr missing; run: make testdata")
	}
	return path
}

func TestMainFunc(t *testing.T) {
	oldArgs := os.Args
	oldExit := osExit
	t.Cleanup(func() {
		os.Args = oldArgs
		osExit = oldExit
	})
	os.Args = []string{"ufls", "-l", testArchive(t)}
	osExit = func(int) {}
	main()
}

func TestRunUsageAndErrors(t *testing.T) {
	if code := run(nil); code != 2 {
		t.Fatalf("code %d", code)
	}
	if code := run([]string{"-l"}); code != 2 {
		t.Fatalf("code %d", code)
	}
	if code := run([]string{"-f", "/no.ufsr"}); code != 1 {
		t.Fatalf("code %d", code)
	}
}

func TestRunListShortAndLong(t *testing.T) {
	archive := testArchive(t)

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	code := run([]string{archive})
	_ = w.Close()
	os.Stdout = old
	if code != 0 {
		t.Fatalf("short code %d", code)
	}
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	if !bytes.Contains(buf.Bytes(), []byte("hello.txt")) {
		t.Fatalf("out: %s", buf.Bytes())
	}

	r2, w2, _ := os.Pipe()
	os.Stdout = w2
	code = run([]string{"-l", "-f", archive})
	_ = w2.Close()
	os.Stdout = old
	if code != 0 {
		t.Fatalf("long code %d", code)
	}
	_, _ = io.Copy(io.Discard, r2)
}

func TestRunLongFormats(t *testing.T) {
	archive := testArchive(t)

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	code := run([]string{"-l", archive})
	_ = w.Close()
	os.Stdout = old
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	_, _ = io.Copy(io.Discard, r)
}

func TestRunFlagParseError(t *testing.T) {
	if code := run([]string{"-bad-flag"}); code != 2 {
		t.Fatalf("code %d", code)
	}
}

func TestRunLongDirAndSymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "dir", "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("f.txt", filepath.Join(root, "dir", "slink")); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "rich.ufsr")
	if err := ufsrlib.Create(archive, root); err != nil {
		t.Fatal(err)
	}

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	code := run([]string{"-l", "-f", archive})
	_ = w.Close()
	os.Stdout = old
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	out := buf.String()
	if !bytes.Contains(buf.Bytes(), []byte("dir")) {
		t.Fatalf("missing dir: %s", out)
	}
	if !bytes.Contains(buf.Bytes(), []byte(" -> ")) {
		t.Fatalf("missing symlink arrow: %s", out)
	}
}

func TestRunLongZeroModTime(t *testing.T) {
	old := listEntries
	t.Cleanup(func() { listEntries = old })
	listEntries = func(string) ([]ufsrlib.Entry, error) {
		return []ufsrlib.Entry{
			{Name: "empty-time.txt", Type: ufsrlib.TypeFile, Mode: 0o644},
			{Name: "dir", Type: ufsrlib.TypeDir, Mode: 0o755},
			{Name: "link", Type: ufsrlib.TypeSymlink, Mode: 0o777, LinkTarget: "x"},
		}, nil
	}

	oldOut := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	code := run([]string{"-l", "-f", "fake.ufsr"})
	_ = w.Close()
	os.Stdout = oldOut
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	if !bytes.Contains(buf.Bytes(), []byte("Jan  1")) {
		t.Fatalf("out: %s", buf.Bytes())
	}
}

func TestLooksLikeArchive(t *testing.T) {
	if !looksLikeArchive("x.ufsr") {
		t.Fatal()
	}
}
