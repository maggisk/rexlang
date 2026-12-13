// Package compile is the pipeline from source files to a program. Every command
// uses it, so they all see the same modules, names, types and errors.
//
//	modules.Load       files → parsed modules
//	resolve.Resolve    names → symbols
//	typechecker        types
//	ir.Lower, Shake    one program in A-normal form
//	codegen            Go or JavaScript (native.go, browser.go)
package compile

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/typechecker"
	"github.com/maggisk/rexlang/internal/types"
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
	Types    typechecker.TypeEnv // of the names in the entry module
	Warnings []*diag.Diagnostic

	ir *ir.Program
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
	defer o.phase("Types")()
	return r, r.check(r.Entry)
}

// load finds the modules of the program and resolves their names.
func (r *Result) load(entries ...string) error {
	done := r.phase("Parse")
	var err error
	r.Source, err = modules.Load(modules.Config{Target: r.Target, Entries: entries, Contents: r.Contents})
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
	}
	return nil
}

const typeError = "Type error"

func (r *Result) check(m *resolve.Module) error {
	// The checker still loads modules itself, until it works on the resolved
	// program
	typechecker.SetTarget(r.Target)
	roots := map[string]string{}
	for _, p := range r.Source.Packages {
		if p.Name != "" {
			roots[p.Name] = p.Src
		}
	}
	typechecker.SetPackageRoots(roots)
	check := typechecker.CheckFile
	if r.For == Program || r.For == Library && len(m.Exports("main")) > 0 {
		check = typechecker.CheckProgram
	}
	entry := m.Source
	env, warnings, err := check(entry.Decls, entry.Package.Src)
	for _, w := range warnings {
		d := entry.Report(&diag.Diagnostic{Severity: diag.Warning, Kind: "Warning", Msg: w.Msg, Line: w.Line, Todo: w.Todo})
		r.Warnings = append(r.Warnings, d)
	}
	r.Types = env
	if te, ok := err.(*types.TypeError); ok {
		d := &diag.Diagnostic{Kind: typeError, Msg: te.Msg, Line: te.Line, File: te.File}
		if te.File == "" {
			return entry.Report(d)
		}
		if text := strings.Split(te.Source, "\n"); te.Line > 0 && te.Line <= len(text) {
			d.Source = text[te.Line-1]
		}
		return d
	}
	if err != nil {
		return diag.Of(err)
	}
	return nil
}

// IR returns the program that the backends translate. It only has what can run.
func (r *Result) IR() (*ir.Program, error) {
	if r.ir != nil {
		return r.ir, nil
	}
	defer r.phase("Lowering")()
	prog, err := ir.Lower(r.Program, ir.Options{Tests: r.For == Tests, TypeOf: func(s *symbol.Symbol) types.Type { return r.TypeOf(s).Ty }})
	if err != nil {
		return nil, internalError(err)
	}
	if r.For == Tests || r.For == Program {
		prog = ir.Shake(prog)
	}
	r.ir = prog
	return prog, nil
}

// TypeOf returns the type of a definition or external.
func (r *Result) TypeOf(s *symbol.Symbol) types.Scheme {
	if s.Module == r.Entry.ID {
		return r.Types[s.Name]
	}
	scheme, _ := typechecker.TypeIn(s.Module.String(), s.Name)
	return scheme
}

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
	d.Kind = "Compiler error"
	return &d
}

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

// companionOf returns the companion file of a module, or nil.
func (r *Result) companionOf(m *symbol.Module) *modules.File {
	i := slices.IndexFunc(r.Source.Modules, func(other *modules.Module) bool { return other.ID == m })
	return r.Source.Modules[i].Companion
}

// goRequires returns the Go modules that companion files need, with their
// versions. The package of the entry comes last, so it decides.
func (r *Result) goRequires() map[string]string {
	requires := map[string]string{}
	for _, p := range r.Source.Packages {
		for mod, version := range p.Requires {
			requires[mod] = version
		}
	}
	return requires
}

func errorf(format string, args ...any) error {
	return &diag.Diagnostic{Kind: "Error", Msg: fmt.Sprintf(format, args...)}
}
