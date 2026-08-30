package main

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	wd, err := os.Getwd()
	if err != nil {
		os.Exit(1)
	}
	code := m.Run()
	_ = os.Chdir(wd)
	os.Exit(code)
}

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
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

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

func TestRunCreateWithCompressEncrypt(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	work := t.TempDir()
	srcName := "src.txt"
	if err := os.WriteFile(filepath.Join(work, srcName), []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "opts.ufsr")
	if code := run([]string{"-c", "-f", archive, "-C", work, "--compress=fast", "--encrypt=secret", "--encrypt-names=false", srcName}); code != 0 {
		t.Fatalf("create code %d", code)
	}
	if code := run([]string{"-t", "-f", archive, "--encrypt=secret"}); code != 0 {
		t.Fatalf("list code %d", code)
	}
	dest := t.TempDir()
	if code := run([]string{"-x", "-f", archive, "-C", dest, "--encrypt=secret", srcName}); code != 0 {
		t.Fatalf("extract code %d", code)
	}
}

func TestRunCreateOptionErrors(t *testing.T) {
	work := t.TempDir()
	if err := os.WriteFile(filepath.Join(work, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "bad.ufsr")
	if code := run([]string{"-c", "-f", archive, "--compress=bad", "a.txt"}); code != 2 {
		t.Fatalf("bad compress code %d", code)
	}
	if code := run([]string{"-c", "-f", archive, "--encrypt-names=nope", "--encrypt=x", "a.txt"}); code != 2 {
		t.Fatalf("bad encrypt-names code %d", code)
	}
}

func TestCreateOptionsFromFlags(t *testing.T) {
	opts, err := createOptionsFromFlags(true, "high", optionalString{set: true, val: "pw"}, optionalBool{set: true, value: false})
	if err != nil {
		t.Fatal(err)
	}
	if opts.Password != "pw" || opts.EncryptNames || opts.Compress != 3 {
		t.Fatalf("opts: %#v", opts)
	}
	open, err := openOptionsFromEncrypt(optionalString{set: true, val: "pw"})
	if err != nil || open.Password != "pw" {
		t.Fatalf("open: %#v %v", open, err)
	}
	if _, err := openOptionsFromEncrypt(optionalString{}); err != nil {
		t.Fatal(err)
	}

	onlyCompress, err := createOptionsFromFlags(true, "fast", optionalString{}, optionalBool{})
	if err != nil || onlyCompress.Compress != 1 || onlyCompress.Password != "" {
		t.Fatalf("compress only: %#v %v", onlyCompress, err)
	}

	stdinReader = bufio.NewReader(strings.NewReader("prompted\n"))
	opts, err = createOptionsFromFlags(false, "", optionalString{set: true}, optionalBool{})
	if err != nil || opts.Password != "prompted" {
		t.Fatalf("prompt create: %#v %v", opts, err)
	}
	stdinReader = bufio.NewReader(strings.NewReader("prompted\n"))
	open, err = openOptionsFromEncrypt(optionalString{set: true})
	if err != nil || open.Password != "prompted" {
		t.Fatalf("prompt open: %#v %v", open, err)
	}
}

func TestOpenOptionsPromptError(t *testing.T) {
	old := stdinReader
	t.Cleanup(func() { stdinReader = old })
	stdinReader = bufio.NewReader(errReader{errors.New("stdin fail")})
	if _, err := openOptionsFromEncrypt(optionalString{set: true}); err == nil {
		t.Fatal("expected prompt error")
	}
}

func TestCreateOptionsPromptError(t *testing.T) {
	old := stdinReader
	t.Cleanup(func() { stdinReader = old })
	stdinReader = bufio.NewReader(errReader{errors.New("stdin fail")})
	if _, err := createOptionsFromFlags(false, "", optionalString{set: true}, optionalBool{}); err == nil {
		t.Fatal("expected prompt error")
	}
}

func TestPromptPassword(t *testing.T) {
	old := stdinReader
	t.Cleanup(func() { stdinReader = old })

	stdinReader = bufio.NewReader(strings.NewReader("  secret  \n"))
	got, err := promptPassword("Password: ")
	if err != nil || got != "secret" {
		t.Fatalf("got %q err %v", got, err)
	}

	stdinReader = bufio.NewReader(errReader{errors.New("read fail")})
	if _, err := promptPassword("x"); err == nil {
		t.Fatal("expected read error")
	}
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

func TestRunImplicitArchive(t *testing.T) {
	archive := testArchive(t)
	if code := run([]string{"-t", archive}); code != 0 {
		t.Fatalf("implicit archive list code %d", code)
	}
}

func TestRunOpenEncryptPromptError(t *testing.T) {
	old := stdinReader
	t.Cleanup(func() { stdinReader = old })
	stdinReader = bufio.NewReader(errReader{errors.New("stdin fail")})
	if code := run([]string{"-t", "-f", testArchive(t), "--encrypt="}); code != 2 {
		t.Fatalf("code %d", code)
	}
}

func TestRunCreatePromptPassword(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	work := t.TempDir()
	srcName := "p.txt"
	if err := os.WriteFile(filepath.Join(work, srcName), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "prompt.ufsr")
	if code := run([]string{"-c", "-f", archive, "-C", work, "--encrypt=cli-pass", srcName}); code != 0 {
		t.Fatalf("create code %d", code)
	}
	stdinReader = bufio.NewReader(strings.NewReader("cli-pass\n"))
	if code := run([]string{"-t", "-f", archive, "--encrypt="}); code != 0 {
		t.Fatalf("list code %d", code)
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
