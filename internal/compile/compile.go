// Package compile is the pipeline from source files to a program. Every command
// uses it, so they all see the same modules, names, types and errors.
//
//	modules.Load       files → parsed modules
//	resolve.Resolve    names → symbols
//	typechecker        types; the typed program (package core)
//	core.Specialize    local definitions for the types that they are used with
//	ir.Lower, Shake    one program in A-normal form
//	codegen            Go or JavaScript (native.go, browser.go)
package compile

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/typechecker"
)

// Options says what to compile and how.
type Options struct {
	Path   string // the entry file
	Target string // native or browser
	For    Purpose
	// Contents replaces what is on disk, by absolute path.
	Contents map[string]string
	// Phase is called at the start of each phase and returns what to call at its
	// end. It can be nil.
	Phase func(name string) (done func())
}

// Purpose is what a file is compiled for.
type Purpose int

const (
	// Library is for looking at a file. A function called main is nothing
	// special, unless the file exports it and so looks like a program.
	Library Purpose = iota
	// Editing is the same, but main is never special.
	Editing
	// Program is for running it, so it needs a main.
	Program
	// Tests is for running its tests.
	Tests
)

// Result is a checked program. Warnings can come with or without an error.
type Result struct {
	Options
	Source   *modules.Program
	Program  *resolve.Program
	Entry    *resolve.Module
	Types    *typechecker.Result
	Warnings []*diag.Diagnostic

	ir         *ir.Program
	companions map[string]*modules.File // the companion files in a Go program, by their names there

	// What companionFor, implementsInGo and exportsInJS have found out
	others map[*modules.Module]*modules.File   // the companion files for the other target, or nil where there is none
	inGo   map[*modules.File]goNames           // what those in Go define
	inJS   map[*modules.File]func(string) bool // what those in JavaScript export
}

func (o Options) phase(name string) func() {
	if o.Phase == nil {
		return func() {}
	}
	return o.Phase(name)
}

// Check finds out whether a file is correct. An error is a *diag.Diagnostic.
func Check(o Options) (*Result, error) {
	r := &Result{Options: o}
	if err := r.load(o.Path); err != nil {
		return r, err
	}
	r.Entry = r.Program.Entries[0]
	if o.For == Program {
		if err := checkHasMain(r.Entry); err != nil {
			return r, err
		}
	}
	return r, r.check()
}

// CheckAll finds out whether some files of a project are correct. They are the entries of one program. There is a result
// in any case, but without Program if a file cannot be loaded.
func CheckAll(o Options, entries []string) (*Result, error) {
	r := &Result{Options: o}
	if err := r.load(entries...); err != nil {
		return r, err
	}
	return r, r.check()
}

// load finds the modules of the program and resolves their names.
func (r *Result) load(entries ...string) error {
	done := r.phase("Parse")
	var err error
	r.Source, err = modules.Load(modules.Config{Target: r.Target, Entries: entries, Contents: r.Contents})
	r.Warnings = r.Source.Warnings
	done()
	if err != nil {
		return err
	}
	defer r.phase("Names")()
	r.Program, err = resolve.Resolve(r.Source)
	return err
}

// checkHasMain makes sure that a file can be run. Its type is checked later.
func checkHasMain(m *resolve.Module) error {
	main := m.Main()
	switch {
	case main == nil:
		return m.Source.Report(diag.Errorf(typeError, 0, "no main function — add 'export main args = ...'"))
	case main.Module != m.ID:
		return m.Source.Report(diag.Errorf(typeError, 0, "a program starts with the main of its own file, but here main is the one of %s. Do not import it, but define it here, as in: export main args = ...", main.Module))
	case main.Kind != symbol.Value:
		return m.Source.Report(diag.Errorf(typeError, main.Line, "main has to be a function, because the program starts by calling it: main args = ..."))
	}
	return nil
}

const typeError = "Type error"

// check checks the types of the program.
func (r *Result) check() error {
	defer r.phase("Types")()
	starts := func(m *resolve.Module) bool {
		return r.For == Program || r.For == Library && len(m.Exports("main")) > 0
	}
	var err error
	r.Types, err = typechecker.Check(r.Program, starts)
	r.Warnings = slices.Concat(r.Source.Warnings, r.Types.Warnings)
	if err == nil && verifies() {
		if problem := core.Verify(r.Types.Program); problem != nil {
			return internalError(problem)
		}
	}
	return err
}

// IR returns the program that the backends translate. It only has what can run.
func (r *Result) IR() (*ir.Program, error) {
	if r.ir != nil {
		return r.ir, nil
	}
	defer r.phase("Lowering")()
	core.Specialize(r.Types.Program)
	if verifies() {
		if err := core.Verify(r.Types.Program); err != nil {
			return nil, internalError(err)
		}
	}
	prog := ir.Lower(r.Types.Program, r.For == Tests)
	if r.For == Tests || r.For == Program {
		prog = ir.Shake(prog)
	}
	if verifies() {
		if err := ir.Verify(prog); err != nil {
			return nil, internalError(err)
		}
	}
	r.ir = prog
	return prog, nil
}

// verifies reports whether the typed program and the IR are checked for mistakes
// that the compiler made. Our tests ask for it. It takes a while and can find
// nothing that a user of rex could do something about.
func verifies() bool { return os.Getenv("REX_VERIFY") != "" }

// Reachable returns the program with only what the given definitions use.
func (r *Result) Reachable(from []*symbol.Symbol) (*ir.Program, error) {
	prog, err := r.IR()
	if err != nil {
		return nil, err
	}
	return ir.ShakeFrom(prog, from), nil
}

// internalError is for what should never happen with a program that was checked.
func internalError(err error) error {
	d := *diag.Of(err)
	d.Kind = compilerError
	return &d
}

const compilerError = "Compiler error"

// Definitions returns the names that the entry module defines, in the order of
// the source.
func (r *Result) Definitions() []*symbol.Symbol {
	var names []*symbol.Symbol
	for _, d := range r.Entry.Definitions {
		if d.Sym.Name != "_" && !strings.HasPrefix(d.Sym.Name, ast.PatternPrefix) {
			names = append(names, d.Sym)
		}
	}
	return names
}

// goRequires returns the Go modules that companion files need, with their
// versions. What the project itself says counts more than what packages say.
func (r *Result) goRequires() map[string]string {
	requires := map[string]string{}
	for _, own := range []bool{false, true} {
		for _, p := range r.Source.Packages {
			if p.Own == own {
				maps.Copy(requires, p.Requires)
			}
		}
	}
	return requires
}

func errorf(format string, args ...any) error {
	return &diag.Diagnostic{Kind: "Error", Msg: fmt.Sprintf(format, args...)}
}
