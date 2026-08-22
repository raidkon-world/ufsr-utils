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
	file := ""
	fs := flag.NewFlagSet("ufcat", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&file, "f", "", "archive file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()

	if file == "" && len(rest) > 0 && looksLikeArchive(rest[0]) {
		file = rest[0]
		rest = rest[1:]
	}
	if file == "" || len(rest) == 0 {
		fmt.Fprintln(os.Stderr, "usage: ufcat [-f ARCHIVE.ufsr] MEMBER [MEMBER...]")
		return 2
	}

	for i, member := range rest {
		data, err := ufsrlib.Cat(file, member)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ufcat: %v\n", err)
			return 1
		}
		if _, err := os.Stdout.Write(data); err != nil {
			fmt.Fprintf(os.Stderr, "ufcat: %v\n", err)
			return 1
		}
		if i < len(rest)-1 && len(data) > 0 && data[len(data)-1] != '\n' {
			_, _ = os.Stdout.Write([]byte{'\n'})
		}
	}
	return 0
}

func looksLikeArchive(path string) bool {
	return filepath.Ext(path) == ".ufsr"
}
