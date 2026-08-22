package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	ufsrlib "github.com/raidkon-world/ufsr-utils/ufsr"
)

var listEntries = ufsrlib.List

func main() {
	osExit(run(os.Args[1:]))
}

var osExit = os.Exit

func run(args []string) int {
	long := false
	file := ""
	fs := flag.NewFlagSet("ufls", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.BoolVar(&long, "l", false, "long listing")
	fs.StringVar(&file, "f", "", "archive file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()

	if file == "" && len(rest) > 0 && looksLikeArchive(rest[0]) {
		file = rest[0]
		rest = rest[1:]
	}
	if file == "" {
		fmt.Fprintln(os.Stderr, "usage: ufls [-l] [-f ARCHIVE.ufsr] [ARCHIVE.ufsr]")
		return 2
	}

	entries, err := listEntries(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ufls: %v\n", err)
		return 1
	}

	for _, ent := range entries {
		if !long {
			fmt.Println(ent.Name)
			continue
		}
		kind := byte('-')
		switch ent.Type {
		case ufsrlib.TypeDir:
			kind = 'd'
		case ufsrlib.TypeSymlink:
			kind = 'l'
		}
		mod := ent.ModTime
		if mod.IsZero() {
			mod = time.Unix(0, 0)
		}
		if ent.Type == ufsrlib.TypeSymlink {
			fmt.Printf("%c%04o %8d %s %s -> %s\n", kind, ent.Mode, ent.Size, mod.Format("Jan _2 15:04"), ent.Name, ent.LinkTarget)
			continue
		}
		fmt.Printf("%c%04o %8d %s %s\n", kind, ent.Mode, ent.Size, mod.Format("Jan _2 15:04"), ent.Name)
	}
	return 0
}

func looksLikeArchive(path string) bool {
	return filepath.Ext(path) == ".ufsr"
}
