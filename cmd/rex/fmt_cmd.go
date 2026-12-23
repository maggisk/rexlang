package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/formatter"
	"github.com/maggisk/rexlang/internal/modules"
)

// runFmt formats files, and all of those in directories. It goes on after a file with a mistake, which stays as it is.
func runFmt(args []string) {
	var check, diff bool
	var files []string
	for _, a := range args {
		switch {
		case a == "--check":
			check = true
		case a == "--diff":
			diff = true
		case strings.HasPrefix(a, "-"):
			failUsage("rex fmt has no option %s, only --check and --diff", a)
		default:
			files = append(files, rexFiles(a)...)
		}
	}
	if len(files) == 0 {
		exitUsage("Usage: rex fmt [--check] [--diff] <file.rex or directory>...")
	}

	ok := true
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			printError(err)
			ok = false
			continue
		}
		formatted, err := formatter.Format(string(src))
		if err != nil {
			if syntax := modules.Syntax(path, path, string(src)); syntax != nil {
				err = syntax
			} else {
				err = &diag.Diagnostic{Kind: "Cannot format", File: path, Msg: err.Error()}
			}
			printError(err)
			ok = false
			continue
		}
		switch {
		case formatted == string(src):
		case check:
			fmt.Fprintf(os.Stderr, "%s: not formatted\n", path)
			ok = false
		case diff:
			fmt.Printf("--- %s\n+++ %s (formatted)\n%s", path, path, lineDiff(string(src), formatted))
		default:
			if err := os.WriteFile(path, []byte(formatted), 0644); err != nil {
				printError(err)
				ok = false
				continue
			}
			fmt.Printf("formatted %s\n", path)
		}
	}
	if !ok {
		os.Exit(1)
	}
}

// rexFiles returns the .rex files in a directory, without those of other packages and of tools. A file is returned as
// it is.
func rexFiles(path string) []string {
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return []string{path}
	}
	var files []string
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && p != path && (strings.HasPrefix(d.Name(), ".") || d.Name() == "rex_modules" || d.Name() == "node_modules"):
			return filepath.SkipDir
		case !d.IsDir() && filepath.Ext(p) == ".rex":
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		fail(err)
	}
	if len(files) == 0 {
		failUsage("there are no .rex files in %s", path)
	}
	return files
}

// lineDiff returns the lines that differ, with their numbers in the first text and in the second one.
func lineDiff(a, b string) string {
	from, to := strings.Split(a, "\n"), strings.Split(b, "\n")
	var out strings.Builder
	i, j := 0, 0
	for i < len(from) || j < len(to) {
		if i < len(from) && j < len(to) && from[i] == to[j] {
			i, j = i+1, j+1
			continue
		}
		// Find the closest place from which some lines are the same again
		const enough = 2
		ni, nj := len(from), len(to)
	search:
		for distance := 1; distance <= len(from)-i+len(to)-j; distance++ {
			for di := 0; di <= distance; di++ {
				x, y := i+di, j+distance-di
				if x > len(from) || y > len(to) {
					continue
				}
				same := 0
				for same < enough && x+same < len(from) && y+same < len(to) && from[x+same] == to[y+same] {
					same++
				}
				if same == enough || same > 0 && x+same == len(from) && y+same == len(to) {
					ni, nj = x, y
					break search
				}
			}
		}
		for ; i < ni; i++ {
			fmt.Fprintf(&out, "%5d - %s\n", i+1, from[i])
		}
		for ; j < nj; j++ {
			fmt.Fprintf(&out, "%5d + %s\n", j+1, to[j])
		}
	}
	return out.String()
}
