package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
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
	os.Args = []string{"ufsr", "-I", "-f", testArchive(t)}
	osExit = func(int) {}
	main()
}

func TestRunUsage(t *testing.T) {
	if code := run(nil); code != 2 {
		t.Fatalf("code %d", code)
	}
	if code := run([]string{"ufsr"}); code != 2 {
		t.Fatalf("code %d", code)
	}
}

func TestRunListInfoExtractCreateErrors(t *testing.T) {
	archive := testArchive(t)

	if code := run([]string{"-t", "-f", archive}); code != 0 {
		t.Fatalf("list code %d", code)
	}
	if code := run([]string{"-I", "-f", archive}); code != 0 {
		t.Fatalf("info code %d", code)
	}

	dest := t.TempDir()
	if code := run([]string{"-x", "-f", archive, "-C", dest, "hello.txt"}); code != 0 {
		t.Fatalf("extract code %d", code)
	}

	if code := run([]string{"-t", "-f", "/no.ufsr"}); code != 1 {
		t.Fatalf("bad archive code %d", code)
	}
	if code := run([]string{"-c", "-f", filepath.Join(t.TempDir(), "x.ufsr")}); code != 2 {
		t.Fatalf("create no paths code %d", code)
	}
	if code := run([]string{"-x", "-f", archive, "-C", string([]byte{0})}); code != 1 {
		t.Fatalf("extract bad dest code %d", code)
	}
	if code := run([]string{archive}); code != 2 {
		t.Fatalf("implicit archive without mode code %d", code)
	}
	if code := run([]string{"-c", "-f", filepath.Join(t.TempDir(), "z.ufsr"), "-C", "/nonexistent-dir-xyz", "x"}); code != 1 {
		t.Fatalf("chdir fail code %d", code)
	}
	if code := run([]string{"-I", "-f", "/no.ufsr"}); code != 1 {
		t.Fatalf("info bad archive code %d", code)
	}
	if code := run([]string{"-c", "-f", filepath.Join(t.TempDir(), "fail.ufsr"), "/no/such/input"}); code != 1 {
		t.Fatalf("create fail code %d", code)
	}
	if code := run([]string{"-not-a-flag"}); code != 2 {
		t.Fatalf("flag parse code %d", code)
	}
}

func TestRunCreateWithChdir(t *testing.T) {
	work := t.TempDir()
	srcName := "src.txt"
	if err := os.WriteFile(filepath.Join(work, srcName), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "created.ufsr")
	if code := run([]string{"-c", "-f", archive, "-C", work, srcName}); code != 0 {
		t.Fatalf("create code %d", code)
	}
}

func TestLooksLikeArchive(t *testing.T) {
	if !looksLikeArchive("a.ufsr") || looksLikeArchive("a.tar") {
		t.Fatal("looksLikeArchive")
	}
}

func TestUsageWrites(t *testing.T) {
	var buf bytes.Buffer
	old := os.Stderr
	r, w, _ := os.Pipe()
	os.Stderr = w
	usage()
	_ = w.Close()
	os.Stderr = old
	_, _ = buf.ReadFrom(r)
}
