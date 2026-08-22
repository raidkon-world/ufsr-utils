package ufsr

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	ufs "github.com/raidkon-world/ufsr-utils/internal/unifiedfs"
	ufsrfs "github.com/raidkon-world/ufsr-utils/internal/ufsrfs"
)

// walkChild is set in tests to simulate subtree walk errors.
var walkChild func(ufs.Fs, string, string, *[]Entry) error

// statArchive is overridden in tests.
var statArchive = func(path string) (os.FileInfo, error) { return os.Stat(path) }

// catGetContent is overridden in tests.
var catGetContent = func(fsBackend *ufsrfs.UfsrFs, p string) *string {
	return fsBackend.GetContent(p, nil)
}

var (
	archiveMkdirAll  = os.MkdirAll
	archiveWriteFile = os.WriteFile
	archiveReadFile  = os.ReadFile
	archiveReadlink  = os.Readlink
	archiveLstat     = os.Lstat
	archiveWalkDir   = filepath.WalkDir
	archiveFromFile  = func(path string, mount string, allowWrite bool) (*ufsrfs.UfsrFs, error) {
		return ufsrfs.FromFile(path, mount, allowWrite)
	}
	archiveAbs = filepath.Abs
	listArchive  = func(path string) ([]Entry, error) { return List(path) }
	archiveRel   = filepath.Rel
	archiveRelSymlink func(string, string) (string, error)
	archiveSymlink = os.Symlink
	putArchiveContent = func(b *ufsrfs.UfsrFs, path, data string) *int {
		return b.PutContent(path, data, nil)
	}
	symlinkArchive = func(b *ufsrfs.UfsrFs, path, target string) *bool {
		return b.SymlinkTo(path, target)
	}
)

const defaultMount = ufsrfs.PackMount

// Create packs files and directories into a new UFSR 0.0.1 image.
func Create(archivePath string, sources ...string) error {
	if len(sources) == 0 {
		return fmt.Errorf("no input paths")
	}
	return createViaGo(archivePath, sources...)
}

func createViaGo(archivePath string, sources ...string) error {
	dir := filepath.Dir(archivePath)
	if dir != "." {
		if err := archiveMkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := archiveWriteFile(archivePath, nil, 0o644); err != nil {
		return err
	}

	fsBackend, err := archiveFromFile(archivePath, defaultMount, true)
	if err != nil {
		return err
	}

	reg := &dirRegistry{entries: []registryItem{{path: "", dir: true, mode: 0o755}}}
	var pending []hostPending
	for _, source := range sources {
		if err := collectHostSource(reg, &pending, source, ""); err != nil {
			return err
		}
	}
	fsBackend.InitRegistryFiles(reg)

	mount := defaultMount
	for _, item := range pending {
		switch item.kind {
		case pendingSymlink:
			if ok := symlinkArchive(fsBackend, mount+"/"+item.internal, item.data); ok == nil || !*ok {
				return fmt.Errorf("symlink %s", item.internal)
			}
		case pendingFile:
			if putArchiveContent(fsBackend, mount+"/"+item.internal, item.data) == nil {
				return fmt.Errorf("write %s", item.internal)
			}
		}
	}
	return nil
}

type pendingKind int

const (
	pendingFile pendingKind = iota
	pendingSymlink
)

type hostPending struct {
	kind     pendingKind
	internal string
	data     string
}

func collectHostSource(reg *dirRegistry, pending *[]hostPending, source, prefix string) error {
	abs, err := archiveAbs(source)
	if err != nil {
		return err
	}
	info, err := archiveLstat(abs)
	if err != nil {
		return err
	}

	if info.IsDir() {
		return archiveWalkDir(abs, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if path == abs {
				return nil
			}
			rel, err := archiveRel(abs, path)
			if err != nil {
				return err
			}
			internal := normArchivePath(rel)
			if prefix != "" {
				internal = normArchivePath(filepath.Join(prefix, rel))
			}
			ensureRegistryParents(reg, internal)

			switch {
			case d.Type()&fs.ModeSymlink != 0:
				target, err := archiveReadlink(path)
				if err != nil {
					return err
				}
				*pending = append(*pending, hostPending{kind: pendingSymlink, internal: internal, data: target})
			case d.IsDir():
				reg.entries = append(reg.entries, registryItem{
					path: internal,
					dir:  true,
					mode: 0o755,
				})
			default:
				data, err := archiveReadFile(path)
				if err != nil {
					return err
				}
				mode := uint32(0o644)
				if fi, err := d.Info(); err == nil {
					mode = uint32(fi.Mode().Perm())
				}
				reg.entries = append(reg.entries, registryItem{
					path: internal,
					mode: mode,
					size: int64(len(data)),
				})
				*pending = append(*pending, hostPending{kind: pendingFile, internal: internal, data: string(data)})
			}
			return nil
		})
	}

	base := filepath.Base(abs)
	internal := base
	if prefix != "" {
		internal = normArchivePath(filepath.Join(prefix, base))
	}
	ensureRegistryParents(reg, internal)

	if info.Mode()&os.ModeSymlink != 0 {
		target, err := archiveReadlink(abs)
		if err != nil {
			return err
		}
		*pending = append(*pending, hostPending{kind: pendingSymlink, internal: internal, data: target})
		return nil
	}

	data, err := archiveReadFile(abs)
	if err != nil {
		return err
	}
	reg.entries = append(reg.entries, registryItem{
		path: internal,
		mode: uint32(info.Mode().Perm()),
		size: int64(len(data)),
	})
	*pending = append(*pending, hostPending{kind: pendingFile, internal: internal, data: string(data)})
	return nil
}

func ensureRegistryParents(reg *dirRegistry, internal string) {
	parent := normArchivePath(filepath.Dir(internal))
	if parent == "." || parent == "" {
		return
	}
	for _, e := range reg.entries {
		if e.path == parent && e.dir {
			return
		}
	}
	ensureRegistryParents(reg, parent)
	reg.entries = append(reg.entries, registryItem{path: parent, dir: true, mode: 0o755})
}

func openArchive(archivePath string) (*ufsrfs.UfsrFs, error) {
	return archiveFromFile(archivePath, defaultMount, false)
}

// List returns all entries in the archive (recursive).
func List(archivePath string) ([]Entry, error) {
	fsBackend, err := openArchive(archivePath)
	if err != nil {
		return nil, err
	}
	var out []Entry
	err = walk(fsBackend, fsBackend.GetRootDir(), "", &out)
	return out, err
}

// Cat reads one member and returns its bytes.
func Cat(archivePath, member string) ([]byte, error) {
	fsBackend, err := openArchive(archivePath)
	if err != nil {
		return nil, err
	}
	member = strings.TrimPrefix(normArchivePath(member), "/")
	p := fsBackend.GetRootDir() + "/" + member
	info := fsBackend.GetInfo(p)
	if info == nil || !info.Exists() {
		return nil, fmt.Errorf("%s: not found in archive", member)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s: is a directory", member)
	}
	content := catGetContent(fsBackend, p)
	if content == nil {
		return nil, fmt.Errorf("%s: cannot read", member)
	}
	return []byte(*content), nil
}

// Extract writes archive members into destDir.
// When members is empty, everything is extracted.
func Extract(archivePath, destDir string, members ...string) error {
	if err := archiveMkdirAll(destDir, 0o755); err != nil {
		return err
	}

	all, err := listArchive(archivePath)
	if err != nil {
		return err
	}

	filter := map[string]struct{}{}
	if len(members) > 0 {
		for _, m := range members {
			filter[normArchivePath(m)] = struct{}{}
		}
	}

	for _, ent := range all {
		if len(filter) > 0 {
			if _, ok := filter[ent.Name]; !ok {
				continue
		}
		}
		target := filepath.Join(destDir, filepath.FromSlash(ent.Name))
		switch ent.Type {
		case TypeDir:
			if err := archiveMkdirAll(target, os.FileMode(ent.Mode)); err != nil {
				return err
			}
		case TypeSymlink:
			if err := archiveMkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := archiveSymlink(ent.LinkTarget, target); err != nil {
				return err
			}
		case TypeFile:
			data, err := Cat(archivePath, ent.Name)
			if err != nil {
				return err
			}
			if err := archiveMkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := archiveWriteFile(target, data, os.FileMode(ent.Mode)); err != nil {
				return err
			}
		}
	}
	return nil
}

// Walk calls fn for every archive entry.
func Walk(archivePath string, fn func(Entry) error) error {
	entries, err := listArchive(archivePath)
	if err != nil {
		return err
	}
	for _, ent := range entries {
		if err := fn(ent); err != nil {
			return err
		}
	}
	return nil
}

// OpenReader returns a ReadCloser for one archive member.
func OpenReader(archivePath, member string) (io.ReadCloser, error) {
	data, err := Cat(archivePath, member)
	if err != nil {
		return nil, err
	}
	return io.NopCloser(strings.NewReader(string(data))), nil
}

// Info returns format metadata for an archive.
func Info(archivePath string) (string, error) {
	fsBackend, err := openArchive(archivePath)
	if err != nil {
		return "", err
	}
	entries, err := listArchive(archivePath)
	if err != nil {
		return "", err
	}
	fi, err := statArchive(archivePath)
	if err != nil {
		return "", err
	}
	var files, dirs, links int
	for _, e := range entries {
		switch e.Type {
		case TypeDir:
			dirs++
		case TypeFile:
			files++
		case TypeSymlink:
			links++
		}
	}
	return fmt.Sprintf(
		"UFSR 0.0.1 image: %s\nmount: %s\nsize: %d bytes\nentries: %d (%d files, %d dirs, %d symlinks)\n",
		archivePath,
		fsBackend.GetRootDir(),
		fi.Size(),
		len(entries),
		files,
		dirs,
		links,
	), nil
}

func walk(fsBackend ufs.Fs, mount, internal string, out *[]Entry) error {
	dirPath := mount
	if internal != "" {
		dirPath = mount + "/" + internal
	}

	it := fsBackend.Entities(dirPath)
	for it.Next() {
		cur := it.Current()
		if cur == nil {
			continue
		}
		name := cur.String()
		rel := strings.TrimPrefix(name, mount+"/")

		info := fsBackend.GetInfo(name)
		if info == nil || !info.Exists() {
			continue
		}

		ent := Entry{Name: rel}
		if p := info.GetPerms(); p != nil {
			ent.Mode = *p
		}
		if s := info.GetSize(); s != nil {
			ent.Size = *s
		}
		if m := info.GetModificationTime(); m != nil {
			ent.ModTime = time.Unix(*m, 0)
		}

		switch {
		case info.IsDir():
			ent.Type = TypeDir
			*out = append(*out, ent)
			nextWalk := walk
			if walkChild != nil {
				nextWalk = walkChild
			}
			if err := nextWalk(fsBackend, mount, rel, out); err != nil {
				return err
			}
		case info.IsLink():
			ent.Type = TypeSymlink
			if content := fsBackend.GetContent(name, nil); content != nil {
				ent.LinkTarget = *content
				ent.Size = int64(len(*content))
			}
			*out = append(*out, ent)
		default:
			ent.Type = TypeFile
			*out = append(*out, ent)
		}
	}
	return nil
}
