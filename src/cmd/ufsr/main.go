package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	ufsrlib "github.com/raidkon-world/ufsr-utils/ufsr"
)

func main() {
	osExit(run(os.Args[1:]))
}

var osExit = os.Exit

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	create := false
	extract := false
	list := false
	info := false
	file := ""
	chdir := ""

	fs := flag.NewFlagSet("ufsr", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.BoolVar(&create, "c", false, "create archive")
	fs.BoolVar(&extract, "x", false, "extract archive")
	fs.BoolVar(&list, "t", false, "list archive contents")
	fs.BoolVar(&info, "I", false, "print archive info")
	fs.StringVar(&file, "f", "", "archive file")
	fs.StringVar(&chdir, "C", "", "change to directory before operation")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()

	if file == "" && len(rest) > 0 && looksLikeArchive(rest[0]) {
		file = rest[0]
		rest = rest[1:]
	}
	if file == "" {
		fmt.Fprintln(os.Stderr, "ufsr: archive file required (-f)")
		return 2
	}

	switch {
	case create:
		if chdir != "" {
			if err := os.Chdir(chdir); err != nil {
				fmt.Fprintf(os.Stderr, "ufsr: %v\n", err)
				return 1
			}
		}
		if len(rest) == 0 {
			fmt.Fprintln(os.Stderr, "ufsr: no input paths for create")
			return 2
		}
		if err := ufsrlib.Create(file, rest...); err != nil {
			fmt.Fprintf(os.Stderr, "ufsr: %v\n", err)
			return 1
		}
	case extract:
		dest := "."
		members := rest
		if chdir != "" {
			dest = chdir
			members = rest
		}
		if err := ufsrlib.Extract(file, dest, members...); err != nil {
			fmt.Fprintf(os.Stderr, "ufsr: %v\n", err)
			return 1
		}
	case list:
		entries, err := ufsrlib.List(file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ufsr: %v\n", err)
			return 1
		}
		for _, ent := range entries {
			fmt.Println(ent.Name)
		}
	case info:
		text, err := ufsrlib.Info(file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ufsr: %v\n", err)
			return 1
		}
		fmt.Print(text)
	default:
		usage()
		return 2
	}
	return 0
}

func looksLikeArchive(path string) bool {
	return filepath.Ext(path) == ".ufsr"
}

func usage() {
	fmt.Fprintf(os.Stderr, `Usage:
  ufsr -c -f ARCHIVE [PATH...]     create archive from files/directories
  ufsr -t -f ARCHIVE              list members
  ufsr -x -f ARCHIVE [-C DIR] [MEMBER...]  extract (all or selected)
  ufsr -I -f ARCHIVE              print archive metadata

`)
}
