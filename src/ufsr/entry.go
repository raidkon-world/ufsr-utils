package ufsr

import "time"

// Type describes a node inside a UFSR archive.
type Type int

const (
	TypeDir Type = iota + 1
	TypeFile
	TypeSymlink
)

// Entry is one path inside a UFSR image.
type Entry struct {
	Name       string
	Type       Type
	Size       int64
	Mode       uint32
	ModTime    time.Time
	LinkTarget string
}
