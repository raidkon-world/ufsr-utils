package ufsr

import (
	"errors"
	"os"
	"testing"

	ufs "github.com/raidkon-world/ufsr-utils/internal/unifiedfs"
	ufsrfs "github.com/raidkon-world/ufsr-utils/internal/ufsrfs"
)

func TestExtractSymlinkMkdirError(t *testing.T) {
	oldList := listArchive
	oldMkdir := archiveMkdirAll
	t.Cleanup(func() {
		listArchive = oldList
		archiveMkdirAll = oldMkdir
	})
	listArchive = func(string) ([]Entry, error) {
		return []Entry{{Name: "d/slink", Type: TypeSymlink, LinkTarget: "f", Mode: 0o777}}, nil
	}
	calls := 0
	archiveMkdirAll = func(path string, perm os.FileMode) error {
		calls++
		if calls == 1 {
			return os.MkdirAll(path, perm)
		}
		return errors.New("sym mkdir")
	}
	if err := Extract("fake.ufsr", t.TempDir()); err == nil {
		t.Fatal("expected symlink mkdir error")
	}
}

func TestExtractSymlinkCreateError(t *testing.T) {
	oldList := listArchive
	oldMkdir := archiveMkdirAll
	oldLink := archiveSymlink
	t.Cleanup(func() {
		listArchive = oldList
		archiveMkdirAll = oldMkdir
		archiveSymlink = oldLink
	})
	listArchive = func(string) ([]Entry, error) {
		return []Entry{{Name: "d/slink", Type: TypeSymlink, LinkTarget: "f", Mode: 0o777}}, nil
	}
	archiveMkdirAll = os.MkdirAll
	archiveSymlink = func(string, string) error { return errors.New("symlink fail") }
	if err := Extract("fake.ufsr", t.TempDir()); err == nil {
		t.Fatal("expected symlink create error")
	}
}

func TestExtractFileCatError(t *testing.T) {
	oldList := listArchive
	oldMkdir := archiveMkdirAll
	oldCat := catGetContent
	t.Cleanup(func() {
		listArchive = oldList
		archiveMkdirAll = oldMkdir
		catGetContent = oldCat
	})
	listArchive = func(string) ([]Entry, error) {
		return []Entry{{Name: "only.txt", Type: TypeFile, Mode: 0o644}}, nil
	}
	archiveMkdirAll = os.MkdirAll
	catGetContent = func(*ufsrfs.UfsrFs, string) *string { return nil }
	if err := Extract("fake.ufsr", t.TempDir()); err == nil {
		t.Fatal("expected cat error")
	}
}

func TestWalkListError(t *testing.T) {
	oldList := listArchive
	t.Cleanup(func() { listArchive = oldList })
	listArchive = func(string) ([]Entry, error) { return nil, errors.New("list fail") }
	if err := Walk("fake.ufsr", func(Entry) error { return nil }); err == nil {
		t.Fatal("expected list error")
	}
}

func TestWalkSkipsMissingInfo(t *testing.T) {
	gone := ufs.NewEntity("/mnt/gone")
	st := &stubFs{
		root: "/mnt",
		entitiesFn: func(string) ufs.PathIterator {
			return &sliceEntityIter{items: []*ufs.Entity{&gone}}
		},
		infoFn: func(string) *ufs.EntityInfo { return nil },
	}
	var out []Entry
	if err := walk(st, "/mnt", "", &out); err != nil {
		t.Fatal(err)
	}
}
