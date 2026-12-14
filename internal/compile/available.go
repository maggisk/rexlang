package compile

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/codegen"
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/symbol"
)

// This file finds out whether a program can reach an external that the target does not have, such as readFile in a
// browser. What can be reached is what ir.Shake leaves, so a program can import a module of which it does not use
// everything.
//
// A test that can reach one does not run, and says so. Anything else that can is an error.

// onlyAvailable returns the program without the tests that the target cannot run. lacks reports whether it does not have
// an external.
func (r *Result) onlyAvailable(prog *ir.Program, lacks func(*symbol.Symbol) bool) (*ir.Program, error) {
	missing := map[*symbol.Symbol]bool{}
	for _, d := range prog.Decls {
		if ext, ok := d.(ir.DExternal); ok && lacks(ext.Sym) {
			missing[ext.Sym] = true
		}
	}
	if len(missing) == 0 {
		return prog, nil
	}
	isMissing := func(s *symbol.Symbol) bool { return missing[s] }

	shaken := *prog
	shaken.Decls = slices.Clone(prog.Decls)
	for i, d := range shaken.Decls {
		var start *symbol.Symbol
		var way []*symbol.Symbol
		switch d := d.(type) {
		case ir.DTest:
			if way := ir.Way(prog, refsOf(d.Body), isMissing); way != nil {
				shaken.Decls[i] = ir.DTest{Name: d.Name, Body: ir.EAtom{A: ir.AUnit{}}, Skip: r.isNotAvailable(way[len(way)-1])}
			}
		case ir.DConst:
			if d.Sym.Name == "_" { // it is evaluated when the program starts
				start, way = d.Sym, ir.Way(prog, refsOf(d.Body), isMissing)
			}
		}
		if way != nil {
			return nil, r.cannotReach(prog, append([]*symbol.Symbol{start}, way...))
		}
	}
	if prog.Start != nil {
		if way := ir.Way(prog, prog.StartRefs, isMissing); way != nil {
			return nil, r.cannotReach(prog, way)
		}
	}
	left := ir.Shake(&shaken)
	for _, d := range left.Decls {
		if ext, ok := d.(ir.DExternal); ok && isMissing(ext.Sym) {
			return nil, internalError(fmt.Errorf("nothing seems to lead to %s", ext.Sym.Qualified()))
		}
	}
	if verifies() {
		if err := ir.Verify(left); err != nil {
			return nil, internalError(err)
		}
	}
	return left, nil
}

func refsOf(body ir.Expr) func(func(*symbol.Symbol)) {
	return func(visit func(*symbol.Symbol)) { ir.Refs(body, visit) }
}

// isNotAvailable is also what a test says that does not run.
func (r *Result) isNotAvailable(ext *symbol.Symbol) string {
	return fmt.Sprintf("%s is not available on the %s target", ext.Qualified(), r.Target)
}

// A definition is what stands behind a symbol of the IR.
type definition struct {
	module  *core.Module
	binding *core.Binding
	impl    *core.Impl // of a method or a dictionary
}

// cannotReach returns the error for a way from the start of the program to an external that the target does not have. It
// stands where the last definition of the user on this way mentions the next one.
func (r *Result) cannotReach(prog *ir.Program, way []*symbol.Symbol) error {
	definitions := r.definitions(prog)
	ext := way[len(way)-1]
	isUser := func(s *symbol.Symbol) bool { // something that the user wrote, and no derived impl
		d := definitions[s]
		return d.binding != nil && (d.impl == nil || !d.impl.Derived) && (d.module.ID.Own || d.module.ID.Package == r.Entry.ID.Package)
	}
	at := len(way) - 2
	for at > 0 && !isUser(way[at]) {
		at--
	}
	if !isUser(way[at]) { // something that a package does when the program starts
		at = len(way) - 2
	}
	var names []string
	for _, s := range way {
		d := definitions[s]
		switch {
		case s.Name == "_":
			names = append(names, "_ = ...")
		case d.impl != nil && d.binding != nil:
			of := *s // the method, in the module of the impl
			of.Name = d.binding.Sym.Name
			names = append(names, fmt.Sprintf("%s for %s", r.nameOf(&of), d.impl.Target))
		case d.impl == nil:
			names = append(names, r.nameOf(s))
		}
	}
	msg := r.isNotAvailable(ext) + "."
	if len(names) > 2 {
		msg += " The program gets there like this: " + strings.Join(names, " → ") + "."
	}
	here := definitions[way[at]]
	source := here.module.Source
	line := cmp.Or(mention(here.binding.Body, way[at+1], definitions[way[at+1]].impl), here.binding.Sym.Line)
	file, _ := source.Locate(line)
	if _, only := modules.SplitTarget(file.Name); only != "" {
		msg += " Leave it out here."
	} else {
		name := strings.TrimSuffix(filepath.Base(file.Name), ".rex")
		msg += fmt.Sprintf(" Leave it out here, or put what differs into a file for each target: %s.native.rex and %s.browser.rex.", name, name)
	}
	return source.Report(diag.Errorf("Not available", line, "%s", msg+r.howToWrite(prog, ext)))
}

// nameOf returns what to call a definition. What is in the file that the program starts with goes without its module.
func (r *Result) nameOf(s *symbol.Symbol) string {
	if s.Module == r.Entry.ID {
		return s.Name
	}
	return s.Qualified()
}

// definitions returns what the symbols of the IR were made from.
func (r *Result) definitions(prog *ir.Program) map[*symbol.Symbol]definition {
	found := map[*symbol.Symbol]definition{}
	impls := map[*core.Impl]*core.Module{}
	for _, m := range r.Types.Program.Modules {
		for _, step := range m.Steps {
			if step.Impl != nil {
				impls[step.Impl] = m
				continue
			}
			for _, b := range step.Group.Bindings {
				found[b.Sym] = definition{module: m, binding: b}
			}
		}
	}
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case ir.DFuncs:
			for _, f := range d.Funcs {
				if f.Impl != nil {
					i := slices.IndexFunc(f.Impl.Decl.Methods, func(b *core.Binding) bool { return b.Sym == f.Method })
					found[f.Sym] = definition{impls[f.Impl.Decl], f.Impl.Decl.Methods[i], f.Impl.Decl}
				}
			}
		case ir.DDict:
			if d.Impl != nil {
				found[d.Sym] = definition{impl: d.Impl.Decl}
			}
		}
	}
	return found
}

// mention returns the line where an expression first mentions a definition or an external, or depends on an impl. It
// returns 0 if it does not.
func mention(body core.Expr, s *symbol.Symbol, impl *core.Impl) int {
	var uses func(evidence core.Evidence) bool
	uses = func(evidence core.Evidence) bool {
		by, ok := evidence.(*core.ByImpl)
		return ok && (by.Impl == impl || slices.ContainsFunc(by.Needs, uses))
	}
	line := 0
	core.Walk(body, func(e core.Expr) bool {
		isIt := false
		switch e := e.(type) {
		case *core.Var:
			isIt = e.Sym == s || slices.ContainsFunc(e.Evidence, uses)
		case *core.Binary:
			isIt = uses(e.Evidence)
		case *core.Interp:
			isIt = slices.ContainsFunc(e.Shows, uses)
		}
		if isIt && line == 0 {
			line = int(e.Place().Line)
		}
		return line == 0
	})
	return line
}

// howToWrite says where an external that somebody has written belongs, and what is there. Those of the standard library
// cannot be added.
func (r *Result) howToWrite(prog *ir.Program, ext *symbol.Symbol) string {
	m := r.sourceOf(ext.Module)
	switch {
	case ext.Module.Package == symbol.StdPackage:
		return ""
	case m.CompanionName == "":
		return "\n\nIt is an external, and only modules in the src directory of a project can have a file with those."
	}
	i := slices.IndexFunc(prog.Decls, func(d ir.Decl) bool { e, ok := d.(ir.DExternal); return ok && e.Sym == ext })
	decl, text := prog.Decls[i].(ir.DExternal), ""
	if r.Target == "browser" {
		text = codegen.JSSignature(decl)
	} else {
		text = codegen.GoSignature(decl)
	}
	if m.Companion == nil {
		if r.Target == "native" {
			text = codegen.GoPackageClause(ext.Module) + "\n\n" + text
		}
		return fmt.Sprintf("\n\nIt is an external, and there is no file %s that has it for this target. If it can exist there, write it:\n\n%s", m.CompanionName, text)
	}
	return fmt.Sprintf("\n\nIt is an external, and %s, which has those for this target, does not have it. If it can exist there, write it:\n\n%s", m.Companion.Name, text)
}

// isHere reports whether the target has an external.
func (r *Result) isHere(ext *symbol.Symbol) bool {
	if r.Target == "native" {
		return r.implementsInGo(ext) != nil
	}
	if codegen.IsInJSRuntime(ext) {
		return true
	}
	file := r.sourceOf(ext.Module).Companion
	if file == nil {
		return false
	}
	if r.inJS[file] == nil {
		if r.inJS == nil {
			r.inJS = map[*modules.File]func(string) bool{}
		}
		r.inJS[file] = codegen.JSExportNames(file.Text)
	}
	return r.inJS[file](ext.Name)
}

// isForOtherTarget reports whether the other target has an external that this one does not have. Those of the standard library are native.
func (r *Result) isForOtherTarget(ext *symbol.Symbol) bool {
	own := r.sourceOf(ext.Module)
	if ext.Module.Package == symbol.StdPackage || own.CompanionName == "" {
		return r.Target == "browser" && ext.Module.Package == symbol.StdPackage
	}
	if r.Target == "native" {
		text, err := os.ReadFile(nextTo(own, ".mjs"))
		return err == nil && codegen.JSExportNames(string(text))(ext.Name)
	}
	return slices.ContainsFunc(r.Source.Modules, func(m *modules.Module) bool { // all Go files of a package are one, see implementsInGo
		if m.ID.Package != ext.Module.Package {
			return false
		}
		text, err := os.ReadFile(nextTo(m, ".go"))
		return err == nil && (definesInGo(string(text), codegen.CompanionName(ext)) || goDefinitions(string(text))[codegen.CompanionName(ext)])
	})
}
