package ufsr

import (
	ufs "github.com/raidkon-world/ufsr-utils/internal/unifiedfs"
	"github.com/raidkon-world/ufsr-utils/internal/stream"
)

type emptyIter struct{}

func (emptyIter) Next() bool           { return false }
func (emptyIter) Current() *ufs.Entity { return nil }

type sliceEntityIter struct {
	items []*ufs.Entity
	idx   int
}

func (s *sliceEntityIter) Next() bool {
	if s.idx >= len(s.items) {
		return false
	}
	s.idx++
	return true
}

func (s *sliceEntityIter) Current() *ufs.Entity {
	if s.idx == 0 || s.idx > len(s.items) {
		return nil
	}
	return s.items[s.idx-1]
}

type nilEntityIter struct {
	done bool
}

func (n *nilEntityIter) Next() bool {
	if n.done {
		return false
	}
	n.done = true
	return true
}

func (n *nilEntityIter) Current() *ufs.Entity { return nil }

type stubFs struct {
	root       string
	entitiesFn func(string) ufs.PathIterator
	infoFn     func(string) *ufs.EntityInfo
	contentFn  func(string) *string
}

func (s *stubFs) GetRootDir() string { return s.root }
func (s *stubFs) IsOwn(string) bool  { return true }
func (s *stubFs) Entities(path string) ufs.PathIterator {
	if s.entitiesFn != nil {
		return s.entitiesFn(path)
	}
	return &emptyIter{}
}
func (s *stubFs) ClearCache(string) {}
func (s *stubFs) GetInfo(path string) *ufs.EntityInfo {
	if s.infoFn != nil {
		return s.infoFn(path)
	}
	return nil
}
func (s *stubFs) GetContent(path string, _ *ufs.ReadOption) *string {
	if s.contentFn != nil {
		return s.contentFn(path)
	}
	return nil
}
func (s *stubFs) PutContent(string, string, *ufs.WriteOption) *int { return nil }
func (s *stubFs) Open(string, string, *ufs.OpenOption) stream.Interface {
	return nil
}
func (s *stubFs) Hash(string, string, *ufs.HashOption) *string { return nil }
func (s *stubFs) SetChmod(string, uint32) *bool               { return nil }
func (s *stubFs) SetChown(string, any) *bool                  { return nil }
func (s *stubFs) SetChgrp(string, any) *bool                  { return nil }
func (s *stubFs) Touch(string, int64, int64) *bool            { return nil }
func (s *stubFs) Unlink(string, stream.Interface) *bool       { return nil }
func (s *stubFs) Mkdir(string, *ufs.DirOption) *bool          { return nil }
func (s *stubFs) Rmdir(string, stream.Interface) *bool        { return nil }
func (s *stubFs) RenameTo(string, string, stream.Interface) *bool {
	return nil
}
func (s *stubFs) CopyTo(string, string, stream.Interface) *bool { return nil }
func (s *stubFs) LinkTo(string, string, stream.Interface) *bool { return nil }
func (s *stubFs) SymlinkTo(string, string) *bool                { return nil }
func (s *stubFs) Realpath(string) *string                        { return nil }
func (s *stubFs) IsUpload(string) bool                           { return false }
func (s *stubFs) MoveUpload(string, string) bool                 { return false }
func (s *stubFs) DiskFreeSpace(string) int64                     { return 0 }
func (s *stubFs) DiskTotalSpace(string) int64                    { return 0 }
func (s *stubFs) IsBuffering() bool                              { return false }
func (s *stubFs) StartBuffering()                                {}
func (s *stubFs) StopBuffering()                                 {}
func (s *stubFs) InitRegistryFiles(ufs.RegistryFiles)            {}
