// Package modules finds and parses the modules of a program.
//
// Load starts from one or more entry files and follows their imports. It knows
// packages (rex.toml), the standard library, and the files that a module has for
// one target only (Foo.browser.rex next to Foo.rex). Every file is read and
// parsed once, and every module has one identity, however it is imported.
//
// What the names in the modules mean is the business of package resolve.
package modules

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/lexer"
	"github.com/maggisk/rexlang/internal/parser"
	"github.com/maggisk/rexlang/internal/symbol"
)

// Program is everything that has been loaded.
type Program struct {
	Target string
	// Modules holds the modules of the program, each after those that it
	// imports. The first one is the Prelude. What only the tests of an entry
	// module import comes after that module.
	Modules []*Module
	Prelude *Module
	Entries []*Module
	// Packages holds the packages that the modules are from, without the
	// standard library.
	Packages []*Package
	Warnings []*diag.Diagnostic
}

// Module is one module with its source.
type Module struct {
	ID      *symbol.Module
	Package *Package
	// Files are the files that the module consists of: Foo.rex, then
	// Foo.browser.rex or Foo.native.rex. One of them can be missing.
	Files []*File
	Decls []ast.Expr // of all files
	// Imports gives the module for each name in an import statement. Those in
	// tests only count in an entry module.
	Imports  map[string]*Module
	Entry    bool
	ForTests bool // only tests use it

	// The file that implements the externals of the module for the target, if
	// it has externals and there is such a file.
	Companion *File
	// CompanionName is what that file should be called if there is none. It is ""
	// for a module that cannot have one.
	CompanionName string
}

// File is a source file.
type File struct {
	Name string // what to call it in messages
	Path string // where it is, or "" if it is part of the compiler
	Text string

	first int // the number of its first line, counted through all files of the module
}

// Lines of a module
//
// A module can consist of two files. The line numbers in its syntax tree run
// through both: the second file goes on where the first one ends. That way one
// number says both the file and the line.

// Locate returns the file and the line in it for a line of the module.
func (m *Module) Locate(line int) (*File, int) {
	for i := len(m.Files) - 1; i > 0; i-- {
		if f := m.Files[i]; line >= f.first {
			return f, line - f.first + 1
		}
	}
	return m.Files[0], line
}

// LineOf returns the line of the module for a line of one of its files. It is the opposite of Locate.
func (m *Module) LineOf(path string, line int) int {
	for i, f := range m.Files {
		if f.Path == path && i > 0 {
			return line + f.first - 1
		}
	}
	return line
}

// ReportAll returns the errors that an error in this module consists of, each with its file and source line, in the
// order of the source.
func (m *Module) ReportAll(err error) []*diag.Diagnostic {
	errs := diag.InOrder(slices.Clone(diag.All(err)))
	for i, d := range errs {
		errs[i] = m.Report(d)
	}
	return errs
}

// Report returns an error in this module with its file and source line.
func (m *Module) Report(err error) *diag.Diagnostic {
	d := diag.Of(err)
	if d.File != "" {
		return d // an error in another module
	}
	located := *d
	file, line := m.Locate(d.Line)
	located.File, located.Path, located.Line = file.Name, file.Path, line
	if d.At.Line > 0 {
		before := int32(d.Line - line)
		located.At.Line, located.At.EndLine = d.At.Line-before, d.At.EndLine-before
	}
	located.Source = file.line(line)
	return &located
}

// LineFrom says where a line of the module is, for a message about another one:
// "line 3", or with the name of the file if that is a different one.
func (m *Module) LineFrom(here, line int) string {
	file, n := m.Locate(line)
	if other, _ := m.Locate(here); other != file {
		return fmt.Sprintf("line %d of %s", n, file.Name)
	}
	return fmt.Sprintf("line %d", n)
}

// line returns the text of a line, or "".
func (f *File) line(n int) string {
	rest := f.Text
	for i := 1; rest != ""; i++ {
		line, after, _ := strings.Cut(rest, "\n")
		if i == n {
			return strings.TrimSuffix(line, "\r")
		}
		rest = after
	}
	return ""
}

// parse parses the files of a module.
func (m *Module) parse() error {
	first := 1
	for _, f := range m.Files {
		f.first = first
		exprs, err := parseFile(f)
		if err != nil {
			return err
		}
		m.Decls = append(m.Decls, exprs...)
		first += strings.Count(f.Text, "\n") + 1
	}
	return nil
}

// Syntax returns the mistakes in the syntax of a file, or nil. name is the one that messages use.
func Syntax(name, path, text string) error {
	_, err := parseFile(&File{Name: name, Path: path, Text: strings.TrimPrefix(text, "\ufeff"), first: 1})
	return err
}

func parseFile(f *File) ([]ast.Expr, error) {
	exprs, err := parser.ParseFrom(f.Text, f.first)
	kind := "Parse error"
	if err == nil {
		kind = "Syntax error"
		err = parser.ValidateToplevel(exprs)
	}
	if err == nil {
		kind = "Indentation error"
		err = parser.ValidateIndentation(exprs)
	}
	if err == nil {
		return exprs, nil
	}
	if f.first > 1 {
		// The messages of the parser contain line numbers. Parse the file on
		// its own to get those that the user knows.
		alone := *f
		alone.first = 1
		if _, err := parseFile(&alone); err != nil {
			return nil, err
		}
	}
	return nil, f.problems(kind, err)
}

// problems returns the errors of the parser or lexer in a file.
func (f *File) problems(kind string, err error) error {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var errs []*diag.Diagnostic
		for _, e := range joined.Unwrap() {
			errs = append(errs, diag.All(f.problems(kind, e))...)
		}
		return diag.Together(diag.InOrder(errs))
	}
	d := &diag.Diagnostic{Kind: kind, Msg: err.Error(), File: f.Name, Path: f.Path}
	var parseErr *parser.ParseError
	var lexErr *lexer.LexError
	switch {
	case errors.As(err, &parseErr):
		d.Msg, d.Line, d.At = parseErr.Msg, parseErr.Line, parseErr.At
	case errors.As(err, &lexErr):
		line, col := int32(lexErr.Line), int32(lexErr.Col)
		d.Msg, d.Line, d.At = lexErr.Msg, lexErr.Line, diag.Span{Line: line, Col: col, EndLine: line, EndCol: col + 1}
		if lexErr.Rest {
			d.At.EndCol = math.MaxInt32
		}
	}
	d.Source = f.line(d.Line)
	return d
}

// decodeModule has the trait of Card:decoder, and the function that makes Card:decode of it.
const decodeModule = "Std:Json.Decode"

// DecodeImport returns the module that Card:decode and Card:decoder in this one need, without an import
// statement for it. It is nil if there is none, or if this is that module itself.
func (m *Module) DecodeImport() *Module {
	if d := m.Imports[decodeModule]; d != m {
		return d
	}
	return nil
}

// importsOf returns the import statements of a module, or those in its tests. An expression such as
// Card:decode counts as one.
func importsOf(decls []ast.Expr, inTests bool) []ast.Import {
	var imports []ast.Import
	for _, decl := range decls {
		switch d := decl.(type) {
		case ast.Import:
			if !inTests {
				imports = append(imports, d)
			}
		case ast.TestDecl:
			if inTests {
				imports = append(imports, importsOf(d.Body, false)...)
			}
		default:
			if inTests {
				continue
			}
			ast.Walk(d, func(expr ast.Expr) bool {
				if member, ok := expr.(ast.TypeMember); ok && member.Decodes() {
					imports = append(imports, ast.Import{Module: decodeModule, Line: member.Line})
				}
				return true
			})
		}
	}
	return imports
}

// ImportOf returns the line of the first import in a module that leads to a file
// of another one, directly or through others, or 0 if there is none.
func (m *Module) ImportOf(path string) int {
	seen := map[*Module]bool{}
	var leadsThere func(m *Module) bool
	leadsThere = func(m *Module) bool {
		if m == nil || seen[m] {
			return false
		}
		seen[m] = true
		if slices.ContainsFunc(m.Files, func(f *File) bool { return f.Path == path }) {
			return true
		}
		for _, imported := range m.Imports {
			if leadsThere(imported) {
				return true
			}
		}
		return false
	}
	for _, imp := range append(importsOf(m.Decls, false), importsOf(m.Decls, true)...) {
		if leadsThere(m.Imports[imp.Module]) {
			return imp.Line
		}
	}
	return 0
}

// ModuleOf returns the module that a file is part of, or nil.
func (p *Program) ModuleOf(path string) *Module {
	for _, m := range p.Modules {
		if slices.ContainsFunc(m.Files, func(f *File) bool { return f.Path == path }) {
			return m
		}
	}
	return nil
}

func hasExternals(decls []ast.Expr) bool {
	for _, decl := range decls {
		if _, ok := decl.(ast.ExternalDecl); ok {
			return true
		}
	}
	return false
}
