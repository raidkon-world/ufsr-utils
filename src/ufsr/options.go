package ufsr

import (
	"fmt"

	"github.com/raidkon-world/ufsr-utils/internal/codec"
)

// CreateOptions configures archive creation.
// CreateOptions configures packing.
type CreateOptions struct {
	Compress     codec.CompressMode
	Password     string
	EncryptNames bool

	// Exclude — имена файлов, которые не попадают в архив.
	//
	// Сравнивается базовое имя, без пути: нужно для служебных файлов
	// вызывающей стороны (у zetep-build это манифест .build.files.rcop,
	// который описывает дерево, но сам его частью не является).
	Exclude []string
}

// OpenOptions configures reading encrypted archives.
type OpenOptions struct {
	Password string
}

func encodeOpts(opts CreateOptions) codec.EncodeOptions {
	return codec.EncodeOptions{
		Compress:     opts.Compress,
		Password:     opts.Password,
		EncryptNames: opts.Password != "" && opts.EncryptNames,
	}
}

func decodeOpts(opts OpenOptions) codec.DecodeOptions {
	return codec.DecodeOptions{Password: opts.Password}
}

func transformInternalPath(path string, opts CreateOptions) (string, error) {
	if opts.Password == "" || !opts.EncryptNames {
		return path, nil
	}
	return encryptInternalPath(path, opts.Password)
}

var encryptInternalPath = codec.EncryptPath

func revealEntryName(name string, opts OpenOptions) (string, error) {
	if opts.Password == "" {
		return name, nil
	}
	return codec.DecryptPath(name, opts.Password)
}

// ParseCompressMode parses a CLI compress level string.
func ParseCompressMode(raw string) (codec.CompressMode, error) {
	return codec.ParseCompressMode(raw)
}

// ParseEncryptNames parses --encrypt-names=true|false.
func ParseEncryptNames(raw string) (bool, error) {
	switch raw {
	case "", "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("invalid encrypt-names value %q (want true or false)", raw)
	}
}
