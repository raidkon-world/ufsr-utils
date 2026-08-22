package unifiedfs

type Entity struct {
	path string
}

func NewEntity(path string) Entity {
	return Entity{path: path}
}

func (this Entity) String() string { return this.path }

type EntityInfo struct {
	path     string
	exists   bool
	pathType PathType
	size     int64
	mode     uint32
	uid      int
	gid      int
	inode    int64
	atime    int64
	mtime    int64
	ctime    int64
}

type EntityInfoValues struct {
	Path     string
	Exists   bool
	PathType PathType
	Size     int64
	Mode     uint32
	UID      int
	GID      int
	Inode    int64
	Atime    int64
	Mtime    int64
	Ctime    int64
}

func NewEntityInfo(v EntityInfoValues) EntityInfo {
	return EntityInfo{
		path:     v.Path,
		exists:   v.Exists,
		pathType: v.PathType,
		size:     v.Size,
		mode:     v.Mode,
		uid:      v.UID,
		gid:      v.GID,
		inode:    v.Inode,
		atime:    v.Atime,
		mtime:    v.Mtime,
		ctime:    v.Ctime,
	}
}

func (this EntityInfo) Exists() bool       { return this.exists }
func (this EntityInfo) IsFile() bool       { return this.pathType == PathTypeFile }
func (this EntityInfo) IsDir() bool        { return this.pathType == PathTypeDir }
func (this EntityInfo) IsLink() bool       { return this.pathType == PathTypeLink }
func (this EntityInfo) IsReadable() bool   { return this.exists }
func (this EntityInfo) IsWritable() bool   { return this.exists }
func (this EntityInfo) IsExecutable() bool { return this.exists && (this.mode&0o111) != 0 }
func (this EntityInfo) GetSize() *int64 {
	if !this.exists {
		return nil
	}
	v := this.size
	return &v
}
func (this EntityInfo) GetPerms() *uint32 {
	if !this.exists {
		return nil
	}
	v := this.mode
	return &v
}
func (this EntityInfo) GetModificationTime() *int64 {
	if !this.exists {
		return nil
	}
	v := this.mtime
	return &v
}

type PathIterator interface {
	Next() bool
	Current() *Entity
}

type sliceIterator struct {
	items []*Entity
	idx   int
}

func NewSliceIterator(items []*Entity) PathIterator {
	return &sliceIterator{items: items}
}

func (this *sliceIterator) Next() bool {
	if this.idx >= len(this.items) {
		return false
	}
	this.idx++
	return true
}

func (this *sliceIterator) Current() *Entity {
	if this.idx == 0 || this.idx > len(this.items) {
		return nil
	}
	return this.items[this.idx-1]
}
