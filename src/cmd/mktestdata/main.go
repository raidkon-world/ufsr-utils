package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/raidkon-world/ufsr-utils/ufsr"
)

func main() {
	root := filepath.Join("testdata", "hello-src")
	if err := os.MkdirAll(root, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("Hi\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out := filepath.Join("testdata", "hello.ufsr")
	if err := ufsr.Create(out, filepath.Join(root, "hello.txt")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fi, err := os.Stat(out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("wrote %d\n", fi.Size())
}
