package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/compile"
	"github.com/maggisk/rexlang/internal/diag"
)

// This file prints errors and warnings. All commands use it, so a mistake looks
// the same whatever finds it.

var colorRed, colorYellow, colorReset string

func init() {
	if info, err := os.Stderr.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
		colorRed, colorYellow, colorReset = "\033[31m", "\033[33m", "\033[0m"
	}
}

// printError prints an error with the source line that it is about.
func printError(err error) { printErrorTo(os.Stderr, err) }

func printErrorTo(w io.Writer, err error) {
	d := diag.Of(err)
	header := strings.ToUpper(d.Kind)
	if d.File != "" {
		header += " ── " + d.File
	}
	fmt.Fprintf(w, "\n%s-- %s %s\n\n%s\n\n", colorRed, header, colorReset, strings.TrimRight(d.Msg, "\n"))
	if d.Line > 0 {
		fmt.Fprintf(w, "  %s%4d|%s %s\n\n", colorRed, d.Line, colorReset, d.Source)
	}
}

// fail prints an error and ends the program.
func fail(err error) {
	printError(err)
	os.Exit(1)
}

// printedWarnings keeps a warning from being printed again when several files
// that are tested import the same module.
var printedWarnings = map[string]bool{}

func printWarning(d *diag.Diagnostic) {
	key := fmt.Sprintf("%s:%d: %s", d.File, d.Line, d.Msg)
	if printedWarnings[key] {
		return
	}
	printedWarnings[key] = true
	where := d.File
	if d.Line > 0 {
		where = fmt.Sprintf("%s:%d", d.File, d.Line)
	}
	fmt.Fprintf(os.Stderr, "%sWarning%s: %s: %s\n", colorYellow, colorReset, where, d.Msg)
}

// check checks a file and prints what it finds. It reports whether the program
// can be used: a todo that is left stops what makes a finished program, and with
// --safe every command.
func (o options) check(path string, purpose compile.Purpose) (*compile.Result, bool) {
	r, err := compile.Check(compile.Options{Path: path, Target: o.target, For: purpose, Phase: compileTiming.phase})
	if err != nil {
		for _, w := range r.Source.Warnings { // they can be the reason
			printWarning(w)
		}
		printError(err)
		return nil, false
	}
	for _, w := range r.Warnings {
		printWarning(w)
	}
	if !slices.ContainsFunc(r.Warnings, func(w *diag.Diagnostic) bool { return w.Todo }) {
		return r, true
	}
	switch {
	case o.safe:
		fmt.Fprintf(os.Stderr, "%s--safe: todo must be resolved before running%s\n", colorRed, colorReset)
		return nil, false
	case o.finished:
		fmt.Fprintf(os.Stderr, "%sError%s: todo must be resolved before building or testing\n", colorRed, colorReset)
		return nil, false
	}
	return r, true
}

// mustCheck is check for commands that stop when something is wrong.
func (o options) mustCheck(path string, purpose compile.Purpose) *compile.Result {
	r, ok := o.check(path, purpose)
	if !ok {
		os.Exit(1)
	}
	return r
}
