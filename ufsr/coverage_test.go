package ufsr

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ufs "github.com/raidkon-world/ufsr-utils/internal/unifiedfs"
	ufsrfs "github.com/raidkon-world/ufsr-utils/internal/ufsrfs"
)

func TestCreateNoSources(t *testing.T) {
	if err := Create("/tmp/x.ufsr"); err == nil || err.Error() != "no input paths" {
		t.Fatalf("got %v", err)
	}
}

func TestNormArchivePath(t *testing.T) {
	if got := normArchivePath("./a/../b"); got != "b" {
		t.Fatalf("got %q", got)
	}
	if got := normArchivePath("../x"); got != "x" {
		t.Fatalf("got %q", got)
	}
}

func TestRegistryItemMethods(t *testing.T) {
	dir := registryItem{path: "d", dir: true, mode: 0o755, uid: 1, gid: 2, size: 3}
	if dir.GetType() != ufs.RegistryEntryDir || !dir.IsDir() || dir.IsFile() {
		t.Fatal("dir item")
	}
	file := registryItem{path: "f", mode: 0o644}
	if file.GetType() != ufs.RegistryEntryFile || file.IsDir() || !file.IsFile() {
		t.Fatal("file item")
	}
	if file.GetPath() != "f" || file.GetUid() != 0 || file.GetGid() != 0 || file.GetMode() != 0o644 || file.GetSizeBytes() != 0 {
		t.Fatal("getters")
	}
	reg := &dirRegistry{entries: []registryItem{dir, file}}
	all := reg.All()
	if len(all) != 2 {
		t.Fatalf("all: %d", len(all))
	}
}

func TestCreateViaGoSingleFile(t *testing.T) {
	src := filepath.Join(t.TempDir(), "one.txt")
	if err := os.WriteFile(src, []byte("solo"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "sub", "out.ufsr")
	if err := createViaGo(CreateOptions{}, archive, src); err != nil {
		t.Fatal(err)
	}
}

func TestCreateViaGoMissingSource(t *testing.T) {
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "a.ufsr"), "/no/such/file"); err == nil {
		t.Fatal("expected error")
	}
}

func TestCreateViaGoSymlinkAndTree(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "f.txt"), []byte("f"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("f.txt", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "tree.ufsr")
	if err := createViaGo(CreateOptions{}, archive, root); err != nil {
		t.Fatal(err)
	}
}

func TestOpenReaderAndWalkError(t *testing.T) {
	archive := testArchivePath(t)
	rc, err := OpenReader(archive, "hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 8)
	if _, err := rc.Read(buf); err != nil {
		t.Fatal(err)
	}
	_ = rc.Close()

	err = Walk(archive, func(Entry) error { return errors.New("stop") })
	if err == nil || err.Error() != "stop" {
		t.Fatalf("got %v", err)
	}
}

func TestCatAndListErrors(t *testing.T) {
	archive := testArchivePath(t)
	if _, err := Cat(archive, "missing.txt"); err == nil {
		t.Fatal("expected not found")
	}
	if _, err := Cat("/no/archive.ufsr", "x"); err == nil {
		t.Fatal("expected open error")
	}
	if _, err := List("/no/archive.ufsr"); err == nil {
		t.Fatal("expected list error")
	}
	if _, err := Info("/no/archive.ufsr"); err == nil {
		t.Fatal("expected info error")
	}
}

func TestExtractErrors(t *testing.T) {
	archive := testArchivePath(t)
	if err := Extract(archive, string([]byte{0})); err == nil {
		t.Fatal("expected mkdir error on invalid dest")
	}
}

func testArchivePath(t *testing.T) string {
	t.Helper()
	path := filepath.Join("..", "testdata", "hello.ufsr")
	if _, err := os.Stat(path); err != nil {
		t.Skip("testdata/hello.ufsr missing; run: make testdata")
	}
	return path
}

func TestCollectHostSourceWithPrefix(t *testing.T) {
	host := t.TempDir()
	if err := os.WriteFile(filepath.Join(host, "p.txt"), []byte("p"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := &dirRegistry{entries: []registryItem{{path: "", dir: true, mode: 0o755}}}
	var pending []hostPending
	if err := collectHostSource(reg, &pending, host, "pre"); err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].internal != "pre/p.txt" {
		t.Fatalf("pending: %#v", pending)
	}
}

func TestCollectHostSourceSingleFileWithPrefix(t *testing.T) {
	f := filepath.Join(t.TempDir(), "only.txt")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := &dirRegistry{entries: []registryItem{{path: "", dir: true, mode: 0o755}}}
	var pending []hostPending
	if err := collectHostSource(reg, &pending, f, "pre"); err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].internal != "pre/only.txt" {
		t.Fatalf("pending: %#v", pending)
	}
}

func TestCreateIntegration(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("A"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "b.txt"), []byte("B"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../a.txt", filepath.Join(root, "sub", "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.txt", filepath.Join(root, "toplink")); err != nil {
		t.Fatal(err)
	}

	archive := filepath.Join(t.TempDir(), "full.ufsr")
	if err := createViaGo(CreateOptions{}, archive, root); err != nil {
		t.Fatal(err)
	}
	if err := Create(archive+".copy.ufsr", root); err != nil {
		t.Fatal(err)
	}

	entries, err := List(archive)
	if err != nil {
		t.Fatal(err)
	}
	hasFile := false
	for _, e := range entries {
		if e.Type == TypeFile {
			hasFile = true
		}
	}
	if !hasFile {
		t.Fatalf("entries: %#v", entries)
	}

	dest := t.TempDir()
	if err := Extract(archive, dest); err != nil {
		t.Fatal(err)
	}
}

func TestCreateGo(t *testing.T) {
	src := filepath.Join(t.TempDir(), "solo.txt")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "nested", "out.ufsr")
	if err := Create(archive, src); err != nil {
		t.Fatal(err)
	}
}

func TestCreateViaGoDirectoryTree(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "nested", "f.txt"), []byte("f"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "tree.ufsr")
	if err := createViaGo(CreateOptions{}, archive, root); err != nil {
		t.Fatal(err)
	}
	data, err := Cat(archive, "nested/f.txt")
	if err != nil || string(data) != "f" {
		t.Fatalf("cat: %q %v", data, err)
	}
}

func TestCreateViaGoTopLevelSymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "t.txt"), []byte("t"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "lnk")
	if err := os.Symlink("t.txt", link); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "sym.ufsr")
	if err := createViaGo(CreateOptions{}, archive, link); err != nil {
		t.Fatal(err)
	}
}

func TestCreateViaGoBrokenSymlink(t *testing.T) {
	oldReadlink := archiveReadlink
	t.Cleanup(func() { archiveReadlink = oldReadlink })

	root := t.TempDir()
	link := filepath.Join(root, "broken")
	if err := os.Symlink("missing", link); err != nil {
		t.Fatal(err)
	}
	archiveReadlink = func(string) (string, error) { return "", errors.New("readlink fail") }
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "x.ufsr"), link); err == nil {
		t.Fatal("expected readlink error")
	}
}

func TestCreateViaGoFromFileError(t *testing.T) {
	oldFrom := archiveFromFile
	t.Cleanup(func() { archiveFromFile = oldFrom })
	archiveFromFile = func(string, string, bool) (*ufsrfs.UfsrFs, error) {
		return nil, errors.New("from file fail")
	}
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "a.ufsr"), t.TempDir()); err == nil {
		t.Fatal("expected fromFile error")
	}
}

func TestCollectHostSourceWalkError(t *testing.T) {
	oldWalk := archiveWalkDir
	t.Cleanup(func() { archiveWalkDir = oldWalk })
	archiveWalkDir = func(string, fs.WalkDirFunc) error { return errors.New("walk fail") }

	reg := &dirRegistry{entries: []registryItem{{path: "", dir: true, mode: 0o755}}}
	var pending []hostPending
	if err := collectHostSource(reg, &pending, t.TempDir(), ""); err == nil {
		t.Fatal("expected walk error")
	}
}

func TestCatDirectoryAndExtractFull(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "d", "f.txt"), []byte("F"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("f.txt", filepath.Join(root, "d", "slink")); err != nil {
		t.Fatal(err)
	}

	archive := filepath.Join(t.TempDir(), "full.ufsr")
	if err := createViaGo(CreateOptions{}, archive, root); err != nil {
		t.Fatal(err)
	}

	if _, err := Cat(archive, "d"); err == nil {
		t.Fatal("expected is a directory")
	}

	dest := t.TempDir()
	if err := Extract(archive, dest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "d", "f.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dest, "d", "slink")); err != nil {
		t.Fatal(err)
	}

	text, err := Info(archive)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "symlinks") {
		t.Fatalf("info: %s", text)
	}
}

func TestInfoStatError(t *testing.T) {
	archive := testArchivePath(t)
	old := statArchive
	t.Cleanup(func() { statArchive = old })
	statArchive = func(string) (os.FileInfo, error) { return nil, errors.New("stat fail") }
	if _, err := Info(archive); err == nil {
		t.Fatal("expected stat error")
	}
}

func TestWalkMockBranches(t *testing.T) {
	mount := "/mnt"
	fileEnt := ufs.NewEntity(mount + "/a.txt")
	dirEnt := ufs.NewEntity(mount + "/dir")
	linkEnt := ufs.NewEntity(mount + "/link")

	perms := uint32(0o644)
	size := int64(3)
	mtime := int64(1_700_000_000)
	fileInfo := ufs.NewEntityInfo(ufs.EntityInfoValues{
		Path: mount + "/a.txt", Exists: true, PathType: ufs.PathTypeFile,
		Mode: perms, Size: size, Mtime: mtime,
	})
	dirInfo := ufs.NewEntityInfo(ufs.EntityInfoValues{
		Path: mount + "/dir", Exists: true, PathType: ufs.PathTypeDir, Mode: 0o755,
	})
	missingInfo := ufs.NewEntityInfo(ufs.EntityInfoValues{Path: mount + "/gone", Exists: false})
	linkTarget := "tgt"
	linkInfo := ufs.NewEntityInfo(ufs.EntityInfoValues{
		Path: mount + "/link", Exists: true, PathType: ufs.PathTypeLink, Mode: 0o777,
	})
	childInfo := ufs.NewEntityInfo(ufs.EntityInfoValues{
		Path: mount + "/dir/child.txt", Exists: true, PathType: ufs.PathTypeFile, Size: 1,
	})
	childEnt := ufs.NewEntity(mount + "/dir/child.txt")

	st := &stubFs{
		root: mount,
		entitiesFn: func(path string) ufs.PathIterator {
			switch path {
			case mount:
				return &sliceEntityIter{items: []*ufs.Entity{&fileEnt, &dirEnt, &linkEnt, nil}}
			case mount + "/dir":
				return &sliceEntityIter{items: []*ufs.Entity{&childEnt}}
			default:
				return &emptyIter{}
			}
		},
		infoFn: func(path string) *ufs.EntityInfo {
			switch path {
			case mount + "/a.txt":
				i := fileInfo
				return &i
			case mount + "/dir":
				i := dirInfo
				return &i
			case mount + "/gone":
				i := missingInfo
				return &i
			case mount + "/link":
				i := linkInfo
				return &i
			case mount + "/dir/child.txt":
				i := childInfo
				return &i
			default:
				return nil
			}
		},
		contentFn: func(path string) *string {
			if path == mount+"/link" {
				return &linkTarget
			}
			return nil
		},
	}

	var out []Entry
	if err := walk(st, mount, "", &out); err != nil {
		t.Fatal(err)
	}
	if len(out) < 3 {
		t.Fatalf("entries: %#v", out)
	}

	st2 := &stubFs{
		root:       mount,
		entitiesFn: func(string) ufs.PathIterator { return &nilEntityIter{} },
	}
	out = nil
	_ = walk(st2, mount, "", &out)

	oldChild := walkChild
	t.Cleanup(func() { walkChild = oldChild })
	walkChild = func(ufs.Fs, string, string, *[]Entry) error { return errors.New("subtree") }
	if err := walk(st, mount, "", &out); err == nil {
		t.Fatal("expected subtree error")
	}
}

func TestCatCannotRead(t *testing.T) {
	archive := testArchivePath(t)
	old := catGetContent
	t.Cleanup(func() { catGetContent = old })
	catGetContent = func(*ufsrfs.UfsrFs, string) *string { return nil }
	if _, err := Cat(archive, "hello.txt"); err == nil {
		t.Fatal("expected cannot read")
	}
}

func TestOpenReaderError(t *testing.T) {
	if _, err := OpenReader(testArchivePath(t), "missing"); err == nil {
		t.Fatal("expected error")
	}
}

func TestListUsesWalk(t *testing.T) {
	archive := testArchivePath(t)
	entries, err := List(archive)
	if err != nil || len(entries) == 0 {
		t.Fatalf("list: %d %v", len(entries), err)
	}
}

type brokenDirEntry struct{}

func (brokenDirEntry) Name() string               { return "x" }
func (brokenDirEntry) IsDir() bool                { return false }
func (brokenDirEntry) Type() fs.FileMode          { return 0 }
func (brokenDirEntry) Info() (fs.FileInfo, error) { return nil, errors.New("info fail") }

func TestArchiveIOHookErrors(t *testing.T) {
	oldMkdir := archiveMkdirAll
	oldWrite := archiveWriteFile
	oldRead := archiveReadFile
	oldReadlink := archiveReadlink
	oldLstat := archiveLstat
	oldWalk := archiveWalkDir
	oldFrom := archiveFromFile
	t.Cleanup(func() {
		archiveMkdirAll = oldMkdir
		archiveWriteFile = oldWrite
		archiveReadFile = oldRead
		archiveReadlink = oldReadlink
		archiveLstat = oldLstat
		archiveWalkDir = oldWalk
		archiveFromFile = oldFrom
	})

	archiveMkdirAll = func(string, os.FileMode) error { return errors.New("mkdir fail") }
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "sub", "a.ufsr"), t.TempDir()); err == nil {
		t.Fatal("expected mkdir fail")
	}
	archiveMkdirAll = oldMkdir

	archiveWriteFile = func(string, []byte, os.FileMode) error { return errors.New("write fail") }
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "a.ufsr"), t.TempDir()); err == nil {
		t.Fatal("expected write fail")
	}
	archiveWriteFile = oldWrite

	src := t.TempDir()
	f := filepath.Join(src, "f.txt")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	archiveReadFile = func(path string) ([]byte, error) {
		if path == f {
			return nil, errors.New("read fail")
		}
		return os.ReadFile(path)
	}
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "a.ufsr"), f); err == nil {
		t.Fatal("expected read fail")
	}
	archiveReadFile = oldRead

	archiveLstat = func(string) (os.FileInfo, error) { return nil, errors.New("lstat fail") }
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "a.ufsr"), f); err == nil {
		t.Fatal("expected lstat fail")
	}
	archiveLstat = oldLstat

	archiveWalkDir = func(_ string, fn fs.WalkDirFunc) error {
		return fn("", nil, errors.New("walk err"))
	}
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "a.ufsr"), src); err == nil {
		t.Fatal("expected walk err")
	}
	archiveWalkDir = func(root string, fn fs.WalkDirFunc) error {
		return fn(filepath.Join(root, "x"), brokenDirEntry{}, nil)
	}
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "b.ufsr"), src); err == nil {
		t.Fatal("expected info err")
	}
	archiveWalkDir = oldWalk

	archive := testArchivePath(t)
	archiveMkdirAll = func(string, os.FileMode) error { return errors.New("extract mkdir") }
	if err := Extract(archive, t.TempDir()); err == nil {
		t.Fatal("expected extract mkdir fail")
	}
	archiveMkdirAll = oldMkdir

	archiveFromFile = func(string, string, bool) (*ufsrfs.UfsrFs, error) {
		return nil, errors.New("open fail")
	}
	if err := Extract(archive, t.TempDir()); err == nil {
		t.Fatal("expected list/open fail")
	}
	archiveFromFile = oldFrom

	dest := t.TempDir()
	if err := Extract(archive, dest); err != nil {
		t.Fatal(err)
	}
	archiveReadlink = func(string) (string, error) { return "", errors.New("readlink fail") }
	archiveWalkDir = func(root string, fn fs.WalkDirFunc) error {
		return fn(filepath.Join(root, "lnk"), symlinkDirEntry{target: "t"}, nil)
	}
	reg := &dirRegistry{entries: []registryItem{{path: "", dir: true, mode: 0o755}}}
	var pending []hostPending
	if err := collectHostSource(reg, &pending, t.TempDir(), ""); err == nil {
		t.Fatal("expected collect readlink fail")
	}
	archiveReadlink = oldReadlink
	archiveWalkDir = oldWalk
}

type symlinkDirEntry struct{ target string }

func (s symlinkDirEntry) Name() string      { return "lnk" }
func (s symlinkDirEntry) IsDir() bool       { return false }
func (s symlinkDirEntry) Type() fs.FileMode { return fs.ModeSymlink }
func (s symlinkDirEntry) Info() (fs.FileInfo, error) {
	return fakeFileInfo{mode: fs.ModeSymlink}, nil
}

type fakeFileInfo struct{ mode fs.FileMode }

func (f fakeFileInfo) Name() string       { return "x" }
func (f fakeFileInfo) Size() int64        { return 0 }
func (f fakeFileInfo) Mode() fs.FileMode  { return f.mode }
func (f fakeFileInfo) ModTime() time.Time { return time.Time{} }
func (f fakeFileInfo) IsDir() bool        { return f.mode&fs.ModeDir != 0 }
func (f fakeFileInfo) Sys() any           { return nil }

func mustOpenArchive(t *testing.T) *ufsrfs.UfsrFs {
	t.Helper()
	archive := filepath.Join(t.TempDir(), "m.ufsr")
	if err := os.WriteFile(archive, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	fsBackend, err := ufsrfs.FromFile(archive, defaultMount, true)
	if err != nil {
		t.Fatal(err)
	}
	reg := &dirRegistry{entries: []registryItem{{path: "", dir: true, mode: 0o755}}}
	fsBackend.InitRegistryFiles(reg)
	return fsBackend
}

func TestExtractMemberErrors(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "d", "f.txt"), []byte("F"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("f.txt", filepath.Join(root, "d", "slink")); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "ex.ufsr")
	if err := createViaGo(CreateOptions{}, archive, root); err != nil {
		t.Fatal(err)
	}

	oldMkdir := archiveMkdirAll
	t.Cleanup(func() { archiveMkdirAll = oldMkdir })
	archiveMkdirAll = func(path string, perm os.FileMode) error {
		if strings.Contains(path, "d") && perm == 0o755 {
			return errors.New("dir mkdir fail")
		}
		return os.MkdirAll(path, perm)
	}
	if err := Extract(archive, t.TempDir()); err == nil {
		t.Fatal("expected dir extract mkdir fail")
	}
}

func TestInfoListError(t *testing.T) {
	oldFrom := archiveFromFile
	t.Cleanup(func() { archiveFromFile = oldFrom })
	archiveFromFile = func(string, string, bool) (*ufsrfs.UfsrFs, error) {
		return nil, errors.New("open fail")
	}
	if _, err := Info(testArchivePath(t)); err == nil {
		t.Fatal("expected info list error")
	}
}

func TestWalkFnErrorPropagation(t *testing.T) {
	archive := testArchivePath(t)
	if err := Walk(archive, func(Entry) error { return errors.New("walk fn") }); err == nil {
		t.Fatal("expected walk fn error")
	}
}

func TestCreateViaGoHookFailures(t *testing.T) {
	oldPut := putArchiveContent
	oldSym := symlinkArchive
	oldAbs := archiveAbs
	t.Cleanup(func() {
		putArchiveContent = oldPut
		symlinkArchive = oldSym
		archiveAbs = oldAbs
	})

	src := t.TempDir()
	f := filepath.Join(src, "f.txt")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	putArchiveContent = func(*ufsrfs.UfsrFs, string, string) *int { return nil }
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "a.ufsr"), f); err == nil {
		t.Fatal("expected put fail")
	}

	link := filepath.Join(src, "l")
	if err := os.Symlink("f.txt", link); err != nil {
		t.Fatal(err)
	}
	putArchiveContent = oldPut
	symlinkArchive = func(*ufsrfs.UfsrFs, string, string) *bool { return nil }
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "b.ufsr"), link); err == nil {
		t.Fatal("expected symlink fail")
	}

	archiveAbs = func(string) (string, error) { return "", errors.New("abs fail") }
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "c.ufsr"), f); err == nil {
		t.Fatal("expected abs fail")
	}
}

func TestExtractAllTypeErrors(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "d", "f.txt"), []byte("F"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("f.txt", filepath.Join(root, "d", "slink")); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "all.ufsr")
	if err := createViaGo(CreateOptions{}, archive, root); err != nil {
		t.Fatal(err)
	}

	oldMkdir := archiveMkdirAll
	oldWrite := archiveWriteFile
	oldList := listArchive
	t.Cleanup(func() {
		archiveMkdirAll = oldMkdir
		archiveWriteFile = oldWrite
		listArchive = oldList
	})

	listArchive = func(string) ([]Entry, error) { return nil, errors.New("list fail") }
	if err := Extract(archive, t.TempDir()); err == nil {
		t.Fatal("expected list fail")
	}
	listArchive = oldList

	archiveMkdirAll = func(path string, perm os.FileMode) error {
		if perm == os.FileMode(0o755) && strings.HasSuffix(path, "d") {
			return errors.New("symlink parent mkdir fail")
		}
		return os.MkdirAll(path, perm)
	}
	if err := Extract(archive, t.TempDir()); err == nil {
		t.Fatal("expected symlink mkdir fail")
	}
	archiveMkdirAll = oldMkdir

	archiveMkdirAll = func(path string, perm os.FileMode) error {
		if filepath.Base(path) == "d" && perm == 0o755 {
			return errors.New("dir mkdir fail")
		}
		return os.MkdirAll(path, perm)
	}
	if err := Extract(archive, t.TempDir()); err == nil {
		t.Fatal("expected dir mkdir fail")
	}
	archiveMkdirAll = oldMkdir

	archiveWriteFile = func(string, []byte, os.FileMode) error { return errors.New("write fail") }
	if err := Extract(archive, t.TempDir()); err == nil {
		t.Fatal("expected file write fail")
	}
	archiveWriteFile = oldWrite

	listArchive = func(path string) ([]Entry, error) {
		all, err := List(path)
		if err != nil {
			return nil, err
		}
		var files []Entry
		for _, e := range all {
			if e.Type == TypeFile {
				files = append(files, e)
			}
		}
		return files, nil
	}
	archiveMkdirAll = func(path string, perm os.FileMode) error {
		if filepath.Base(path) == "d" && perm == 0o755 {
			return errors.New("file parent mkdir fail")
		}
		return os.MkdirAll(path, perm)
	}
	if err := Extract(archive, t.TempDir()); err == nil {
		t.Fatal("expected file parent mkdir fail")
	}
}

func TestCollectHostSourceHookFailures(t *testing.T) {
	oldAbs := archiveAbs
	oldWalk := archiveWalkDir
	oldRel := archiveRel
	oldRead := archiveReadFile
	oldSym := symlinkArchive
	t.Cleanup(func() {
		archiveAbs = oldAbs
		archiveWalkDir = oldWalk
		archiveRel = oldRel
		archiveReadFile = oldRead
		symlinkArchive = oldSym
	})

	src := t.TempDir()
	f := filepath.Join(src, "f.txt")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	archiveAbs = func(string) (string, error) { return "", errors.New("abs fail") }
	reg := &dirRegistry{entries: []registryItem{{path: "", dir: true, mode: 0o755}}}
	var pending []hostPending
	if err := collectHostSource(reg, &pending, f, ""); err == nil {
		t.Fatal("expected abs fail")
	}
	archiveAbs = oldAbs

	archiveWalkDir = func(string, fs.WalkDirFunc) error { return errors.New("walk err") }
	if err := collectHostSource(reg, &pending, src, ""); err == nil {
		t.Fatal("expected walk err")
	}
	archiveWalkDir = func(_ string, fn fs.WalkDirFunc) error {
		return fn("", nil, errors.New("inner walk err"))
	}
	if err := collectHostSource(reg, &pending, src, ""); err == nil {
		t.Fatal("expected inner walk err")
	}
	archiveWalkDir = func(_ string, fn fs.WalkDirFunc) error {
		return fn(filepath.Join(src, "f.txt"), fileDirEntry{}, nil)
	}
	archiveRel = func(string, string) (string, error) { return "", errors.New("rel fail") }
	if err := collectHostSource(reg, &pending, src, ""); err == nil {
		t.Fatal("expected rel fail")
	}
	archiveRel = oldRel
	archiveWalkDir = func(_ string, fn fs.WalkDirFunc) error {
		return fn(filepath.Join(src, "lnk"), symlinkDirEntry{}, nil)
	}
	archiveReadlink = func(string) (string, error) { return "t", nil }
	symlinkArchive = func(*ufsrfs.UfsrFs, string, string) *bool { return nil }
	fsBackend := mustOpenArchive(t)
	reg = &dirRegistry{entries: []registryItem{{path: "", dir: true, mode: 0o755}}}
	pending = nil
	_ = collectHostSource(reg, &pending, src, "")
	fsBackend.InitRegistryFiles(reg)
	for _, item := range pending {
		if item.kind == pendingSymlink {
			if ok := symlinkArchive(fsBackend, defaultMount+"/"+item.internal, item.data); ok == nil {
				break
			}
		}
	}
	archiveWalkDir = func(_ string, fn fs.WalkDirFunc) error {
		return fn(filepath.Join(src, "f.txt"), fileDirEntry{}, nil)
	}
	archiveReadFile = func(string) ([]byte, error) { return nil, errors.New("read fail") }
	if err := collectHostSource(reg, &pending, src, ""); err == nil {
		t.Fatal("expected read fail")
	}
}

func TestInfoListArchiveError(t *testing.T) {
	oldList := listArchive
	t.Cleanup(func() { listArchive = oldList })
	listArchive = func(string) ([]Entry, error) { return nil, errors.New("list fail") }
	if _, err := Info(testArchivePath(t)); err == nil {
		t.Fatal("expected list fail")
	}
}

func TestWalkNilCurrent(t *testing.T) {
	st := &stubFs{
		root:       "/mnt",
		entitiesFn: func(string) ufs.PathIterator { return &nilEntityIter{} },
	}
	var out []Entry
	if err := walk(st, "/mnt", "", &out); err != nil {
		t.Fatal(err)
	}
}

type fileDirEntry struct{}

func (fileDirEntry) Name() string               { return "f.txt" }
func (fileDirEntry) IsDir() bool                { return false }
func (fileDirEntry) Type() fs.FileMode          { return 0 }
func (fileDirEntry) Info() (fs.FileInfo, error) { return fakeFileInfo{}, nil }

func TestEnsureRegistryParents(t *testing.T) {
	reg := &dirRegistry{entries: []registryItem{{path: "", dir: true, mode: 0o755}}}
	ensureRegistryParents(reg, "a/b/c.txt")
	found := false
	for _, e := range reg.entries {
		if e.path == "a" && e.dir {
			found = true
		}
	}
	if !found {
		t.Fatalf("parents: %#v", reg.entries)
	}
}

func TestExtractSelectedMember(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "d", "f.txt"), []byte("F"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "ex2.ufsr")
	if err := createViaGo(CreateOptions{}, archive, root); err != nil {
		t.Fatal(err)
	}

	dest := t.TempDir()
	if err := Extract(archive, dest, "d/f.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "d", "f.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestCreateViaGoRelErrorInWalk(t *testing.T) {
	oldWalk := archiveWalkDir
	oldRel := archiveRel
	t.Cleanup(func() {
		archiveWalkDir = oldWalk
		archiveRel = oldRel
	})
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	archiveWalkDir = func(root string, fn fs.WalkDirFunc) error {
		return fn(filepath.Join(root, "a.txt"), fileDirEntry{}, nil)
	}
	archiveRel = func(string, string) (string, error) { return "", errors.New("rel") }
	reg := &dirRegistry{entries: []registryItem{{path: "", dir: true, mode: 0o755}}}
	var pending []hostPending
	if err := collectHostSource(reg, &pending, src, ""); err == nil {
		t.Fatal("expected rel error")
	}
}

func TestCreateViaGoSymlinkReadErrorInWalk(t *testing.T) {
	oldWalk := archiveWalkDir
	oldReadlink := archiveReadlink
	t.Cleanup(func() {
		archiveWalkDir = oldWalk
		archiveReadlink = oldReadlink
	})
	src := t.TempDir()
	archiveWalkDir = func(root string, fn fs.WalkDirFunc) error {
		return fn(filepath.Join(root, "lnk"), symlinkDirEntry{}, nil)
	}
	archiveReadlink = func(string) (string, error) { return "", errors.New("readlink") }
	reg := &dirRegistry{entries: []registryItem{{path: "", dir: true, mode: 0o755}}}
	var pending []hostPending
	if err := collectHostSource(reg, &pending, src, ""); err == nil {
		t.Fatal("expected readlink error")
	}
}

func TestCreateViaGoPendingSymlinkFail(t *testing.T) {
	oldSym := symlinkArchive
	t.Cleanup(func() { symlinkArchive = oldSym })
	symlinkArchive = func(*ufsrfs.UfsrFs, string, string) *bool { b := false; return &b }

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "t.txt"), []byte("t"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("t.txt", filepath.Join(root, "lnk")); err != nil {
		t.Fatal(err)
	}
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "fail.ufsr"), root); err == nil {
		t.Fatal("expected symlink fail in pending phase")
	}
}

func TestCreateViaGoPendingPutFail(t *testing.T) {
	oldPut := putArchiveContent
	t.Cleanup(func() { putArchiveContent = oldPut })
	putArchiveContent = func(*ufsrfs.UfsrFs, string, string) *int { return nil }

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "f.txt"), []byte("f"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "fail.ufsr"), root); err == nil {
		t.Fatal("expected put fail in pending phase")
	}
}

func TestEnsureRegistryParentsDot(t *testing.T) {
	reg := &dirRegistry{entries: []registryItem{{path: "", dir: true, mode: 0o755}}}
	ensureRegistryParents(reg, "file.txt")
}

func TestCollectHostSourceSingleFileSymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "target.txt"), []byte("t"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "rel.link")
	if err := os.Symlink("target.txt", link); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "sym.ufsr")
	if err := createViaGo(CreateOptions{}, archive, link); err != nil {
		t.Fatal(err)
	}
}

func TestCreateErrorMessage(t *testing.T) {
	if err := Create(""); err == nil {
		t.Fatal("expected error")
	}
	if err := Create(filepath.Join(t.TempDir(), "x.ufsr"), "/nonexistent"); err == nil {
		t.Fatal("expected error")
	}
}

func TestCreateViaGoAbsFailOnSource(t *testing.T) {
	oldAbs := archiveAbs
	t.Cleanup(func() { archiveAbs = oldAbs })
	archiveAbs = func(string) (string, error) { return "", fmt.Errorf("abs") }
	if err := createViaGo(CreateOptions{}, filepath.Join(t.TempDir(), "a.ufsr"), "."); err == nil {
		t.Fatal("expected abs error")
	}
}
