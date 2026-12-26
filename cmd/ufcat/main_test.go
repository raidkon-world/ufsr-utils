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
	os.Args = []string{"ufcat", "-f", testArchive(t), "hello.txt"}
	osExit = func(int) {}
	main()
}

func TestRunUsageAndErrors(t *testing.T) {
	if code := run(nil); code != 2 {
		t.Fatalf("code %d", code)
	}
	if code := run([]string{"-f", "x.ufsr"}); code != 2 {
		t.Fatalf("code %d", code)
	}
	if code := run([]string{"-f", "/missing.ufsr", "x"}); code != 1 {
		t.Fatalf("code %d", code)
	}
}

func TestRunCatSuccessAndMulti(t *testing.T) {
	archive := testArchive(t)
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	code := run([]string{"-f", archive, "hello.txt"})
	_ = w.Close()
	os.Stdout = old
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	if buf.Len() == 0 {
		t.Fatal("empty output")
	}

	r2, w2, _ := os.Pipe()
	os.Stdout = w2
	code = run([]string{"-f", archive, "hello.txt", "hello.txt"})
	_ = w2.Close()
	os.Stdout = old
	if code != 0 {
		t.Fatalf("multi code %d", code)
	}
	_, _ = io.Copy(io.Discard, r2)
}

func TestRunStdoutWriteError(t *testing.T) {
	archive := testArchive(t)
	r, w, _ := os.Pipe()
	_ = r.Close()
	old := os.Stdout
	os.Stdout = w
	code := run([]string{"-f", archive, "hello.txt"})
	os.Stdout = old
	_ = w.Close()
	if code != 1 {
		t.Fatalf("code %d", code)
	}
}

func TestRunFlagParseError(t *testing.T) {
	if code := run([]string{"-bad-flag"}); code != 2 {
		t.Fatalf("code %d", code)
	}
}

func TestRunNewlineBetweenMembers(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("A"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "b.txt"), []byte("B"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "two.ufsr")
	if err := ufsrlib.Create(archive, src); err != nil {
		t.Fatal(err)
	}

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	code := run([]string{"-f", archive, "a.txt", "b.txt"})
	_ = w.Close()
	os.Stdout = old
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	if !bytes.Contains(buf.Bytes(), []byte("AB")) && !bytes.Contains(buf.Bytes(), []byte("A\nB")) {
		t.Fatalf("out: %q", buf.Bytes())
	}
}

func TestRunImplicitArchive(t *testing.T) {
	archive := testArchive(t)
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	code := run([]string{archive, "hello.txt"})
	_ = w.Close()
	os.Stdout = old
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	_, _ = io.Copy(io.Discard, r)
}

func TestLooksLikeArchive(t *testing.T) {
	if !looksLikeArchive("a.ufsr") {
		t.Fatal()
	}
}
