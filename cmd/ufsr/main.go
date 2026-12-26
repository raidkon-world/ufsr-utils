package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	ufsrlib "github.com/raidkon-world/ufsr-utils/ufsr"
)

func main() {
	osExit(run(os.Args[1:]))
}

var osExit = os.Exit

var stdinReader = bufio.NewReader(os.Stdin)

type optionalString struct {
	set bool
	val string
}

func (o *optionalString) String() string { return o.val }
func (o *optionalString) Set(s string) error {
	o.set = true
	o.val = s
	return nil
}

type optionalBool struct {
	set   bool
	value bool
}

// multiValue накапливает значения повторяющегося флага.
type multiValue []string

func (m *multiValue) String() string { return strings.Join(*m, ",") }
func (m *multiValue) Set(s string) error {
	*m = append(*m, s)
	return nil
}

func (o *optionalBool) String() string {
	if o.value {
		return "true"
	}
	return "false"
}
func (o *optionalBool) Set(s string) error {
	v, err := ufsrlib.ParseEncryptNames(s)
	if err != nil {
		return err
	}
	o.set = true
	o.value = v
	return nil
}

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
	var compressMode string
	var compressSet bool
	encrypt := optionalString{}
	encryptNames := optionalBool{value: true}

	fs := flag.NewFlagSet("ufsr", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.BoolVar(&create, "c", false, "create archive")
	fs.BoolVar(&extract, "x", false, "extract archive")
	fs.BoolVar(&list, "t", false, "list archive contents")
	fs.BoolVar(&info, "I", false, "print archive info")
	fs.StringVar(&file, "f", "", "archive file")
	fs.StringVar(&chdir, "C", "", "change to directory before operation")
	fs.Func("compress", "compress payloads: fast, optimal (default), high", func(s string) error {
		compressSet = true
		compressMode = s
		return nil
	})
	fs.Var(&encrypt, "encrypt", "encrypt payloads; optional password (prompt if omitted)")
	fs.Var(&encryptNames, "encrypt-names", "encrypt entry names when --encrypt is set (default true)")
	var exclude multiValue
	fs.Var(&exclude, "exclude", "skip files with this basename (repeatable)")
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

	openOpts, err := openOptionsFromEncrypt(encrypt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ufsr: %v\n", err)
		return 2
	}

	switch {
	case create:
		createOpts, err := createOptionsFromFlags(compressSet, compressMode, encrypt, encryptNames, exclude...)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ufsr: %v\n", err)
			return 2
		}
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
		if err := ufsrlib.CreateWith(createOpts, file, rest...); err != nil {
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
		if err := ufsrlib.ExtractWith(openOpts, file, dest, members...); err != nil {
			fmt.Fprintf(os.Stderr, "ufsr: %v\n", err)
			return 1
		}
	case list:
		entries, err := ufsrlib.ListWith(openOpts, file)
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

func createOptionsFromFlags(compressSet bool, compressMode string, encrypt optionalString, encryptNames optionalBool, exclude ...string) (ufsrlib.CreateOptions, error) {
	opts := ufsrlib.CreateOptions{EncryptNames: true, Exclude: exclude}
	if compressSet {
		mode, err := ufsrlib.ParseCompressMode(compressMode)
		if err != nil {
			return opts, err
		}
		opts.Compress = mode
	}
	if encrypt.set {
		pass := encrypt.val
		if pass == "" {
			var err error
			pass, err = promptPassword("Encryption password: ")
			if err != nil {
				return opts, err
			}
		}
		opts.Password = pass
		if encryptNames.set {
			opts.EncryptNames = encryptNames.value
		}
	}
	return opts, nil
}

func openOptionsFromEncrypt(encrypt optionalString) (ufsrlib.OpenOptions, error) {
	if !encrypt.set {
		return ufsrlib.OpenOptions{}, nil
	}
	pass := encrypt.val
	if pass == "" {
		var err error
		pass, err = promptPassword("Password: ")
		if err != nil {
			return ufsrlib.OpenOptions{}, err
		}
	}
	return ufsrlib.OpenOptions{Password: pass}, nil
}

func promptPassword(label string) (string, error) {
	fmt.Fprint(os.Stderr, label)
	line, err := stdinReader.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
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

Create options:
  --compress[=fast|optimal|high]  compress file payloads (default: optimal)
  --encrypt[=PASS]                encrypt payloads (prompt if PASS omitted)
  --encrypt-names[=true|false]    encrypt entry names when --encrypt is set (default: true)
  --exclude=NAME                  skip files with this basename (repeatable)

Extract/list options:
  --encrypt[=PASS]                decrypt encrypted archives (prompt if PASS omitted)

`)
}
