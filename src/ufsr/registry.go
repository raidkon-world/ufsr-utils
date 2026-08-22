package ufsr

import (
	ufs "github.com/raidkon-world/ufsr-utils/internal/unifiedfs"
)

type dirRegistry struct {
	entries []registryItem
}

type registryItem struct {
	path string
	dir  bool
	mode uint32
	uid  int
	gid  int
	size int64
}

func (this *dirRegistry) All() []ufs.RegistryEntry {
	out := make([]ufs.RegistryEntry, len(this.entries))
	for i := range this.entries {
		out[i] = &this.entries[i]
	}
	return out
}

func (this *registryItem) GetType() ufs.RegistryEntryType {
	if this.dir {
		return ufs.RegistryEntryDir
	}
	return ufs.RegistryEntryFile
}

func (this *registryItem) GetPath() string     { return this.path }
func (this *registryItem) GetUid() int         { return this.uid }
func (this *registryItem) GetGid() int         { return this.gid }
func (this *registryItem) GetMode() uint32     { return this.mode }
func (this *registryItem) GetSizeBytes() int64 { return this.size }
func (this *registryItem) IsDir() bool         { return this.dir }
func (this *registryItem) IsFile() bool        { return !this.dir }
