package typechecker

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file finds the cause of errors that show up somewhere else, and what to write
// instead.
//
// A constant that is worked out once has one type (see values.go). If two uses need
// different ones, the second use is the error, but the constant is what to change. And
// if no use in the module decides the type, a test that uses the constant is the
// error.
//
// Nothing in the error says which constant it is, if any. So the checker tries it out:
// it checks the module again with the change that the message would suggest, and only
// suggests it if the error is gone then. That costs time, but only after an error.

// advise returns an error in a module with better advice, if there is any. tc is the
// checker that found it, also if it is in a test.
func (p *program) advise(tc *checker, f failure, starts bool) error {
	d := f.err
	if f.explained == nil || d.Msg != f.explained.Msg {
		return d // this one has its own advice
	}
	tc.explained, tc.hinted, tc.current = f.explained, f.hinted, f.current
	// What is found out on the way must not get into the result
	tries := *p
	tries.tree, tries.bindings, tries.types, tries.known = &core.Program{}, maps.Clone(p.bindings), maps.Clone(p.types), maps.Clone(p.known)
	tries.derived, tries.modules = maps.Clone(p.derived), maps.Clone(p.modules)
	hint := tries.adviseSignature(tc, d, starts)
	if hint == "" {
		hint = tries.adviseDeciding(tc, d, starts)
	}
	p.checks = tries.checks
	if hint != "" {
		better := *d
		better.Msg = strings.TrimSuffix(d.Msg, tc.hinted) + hint
		return &better
	}
	return d
}

// mostAdvised is for how many errors of a module it does that.
const mostAdvised = 10

// mostTries limits how often a module is checked to find out which constants matter.
// That is enough to find one among a hundred. What is left when it runs out helps too,
// but not all of it may be needed.
const mostTries = 16

// mostNames is how many of them a message names.
const mostNames = 3

// gone reports whether an error is not there any more after a change, as far as the checker trial has found out.
// Another one can be there instead.
func gone(before *diag.Diagnostic, now error, trial *checker, current int) bool {
	return now == nil || !trial.skipped[current] &&
		!slices.ContainsFunc(diag.All(now), func(d *diag.Diagnostic) bool { return d.Line == before.Line })
}

// test returns the test that is being checked, or nil.
func (tc *checker) test() *resolve.Test {
	if i := tc.current - len(tc.uses); i >= 0 {
		return tc.module.Tests[i]
	}
	return nil
}

// used returns what the definition, impl or test that is being checked uses, directly
// and through others, and itself. Nothing else can matter for its types.
func (tc *checker) used() map[int]bool {
	found, queue := map[int]bool{tc.current: true}, []int(nil)
	if test := tc.test(); test != nil {
		index := map[*symbol.Symbol]int{}
		for _, d := range tc.definitions {
			index[d.sym] = d.number
		}
		for _, e := range test.Body {
			queue = append(queue, resolve.Uses(e, index)...)
		}
	} else {
		queue = append(queue, tc.uses[tc.current]...)
	}
	for len(queue) > 0 {
		i := queue[len(queue)-1]
		if queue = queue[:len(queue)-1]; !found[i] {
			found[i] = true
			queue = append(queue, tc.uses[i]...)
		}
	}
	return found
}

// adviseSignature looks for constants that should have a general type, with
// constraints. A signature can say so, if they create no actors.
func (p *program) adviseSignature(tc *checker, d *diag.Diagnostic, starts bool) string {
	var changed []*definition
	used := tc.used()
	for _, h := range tc.held {
		if !h.cells && used[h.in] {
			changed = append(changed, h.def)
		}
	}
	tries := 0
	helps := func(defs []*definition) bool {
		tries++
		open := map[*symbol.Symbol]bool{}
		for _, def := range defs {
			open[def.sym] = true
		}
		trial, err := p.check(tc.module, starts, open)
		if err == nil && tc.test() != nil {
			err = trial.checkTests()
		}
		return gone(d, err, trial, tc.current)
	}
	if len(changed) == 0 || !helps(changed) {
		return ""
	}
	// Leave out what does not matter, first many at once
	for size := (len(changed) + 1) / 2; size > 0 && tries < mostTries; size /= 2 {
		for i := 0; i < len(changed) && tries < mostTries; {
			if fewer := slices.Delete(slices.Clone(changed), i, min(i+size, len(changed))); len(fewer) > 0 && helps(fewer) {
				changed = fewer
			} else {
				i += size
			}
		}
	}
	helps(changed) // this one is the last, for the types

	var parameters, own, plain []*definition // what to do with it
	var needs []*symbol.Symbol
	for _, h := range tc.held {
		if !slices.ContainsFunc(changed, func(d *definition) bool { return d.sym == h.def.sym }) {
			continue
		}
		for _, trait := range h.needs {
			if !slices.Contains(needs, trait) {
				needs = append(needs, trait)
			}
		}
		switch {
		case h.def.pattern != "": // has no name
		case h.def.isPart():
			own = append(own, h.def)
		case h.def.sym.Kind == symbol.Local:
			parameters = append(parameters, h.def)
		default:
			plain = append(plain, h.def)
		}
	}
	if len(parameters)+len(own)+len(plain) == 0 {
		return ""
	}
	slices.SortFunc(needs, compareSymbols)
	code := types.Printer{In: tc.module.Names()}.Code()
	signatures := ""
	shown := slices.Concat(plain, own)
	for _, def := range shown[:min(len(shown), mostNames)] {
		if p.bindings[def.sym] == nil { // the other error came before it
			return ""
		}
		signatures += signatureOf(def, code.Scheme(p.bindings[def.sym].scheme))
	}
	if len(shown) > mostNames {
		signatures += "\n    ..."
	}
	if len(code.Nameless()) > 0 { // no signature would work
		parameters, plain, own = slices.Concat(parameters, plain, own), nil, nil
	}
	hint := fmt.Sprintf(".\n%s one type for all uses, because the type needs %s and the value is only worked out once. ",
		subject(slices.Concat(parameters, plain, own), "has", "have"), joinAnd(tc.print.Symbols(needs...)))
	var advice []string
	if len(parameters) > 0 {
		name := parameters[0].sym.Name
		advice = append(advice, fmt.Sprintf("Give %s a parameter to work it out for each use: %s _ = ..., and write %s () where you use it", subject(parameters, "", ""), name, name))
	}
	if len(own) > 0 {
		advice = append(advice, fmt.Sprintf("Give %s a definition in place of the pattern. With a signature, it is worked out for each use", subject(own, "", "")))
	}
	if len(plain) > 0 {
		advice = append(advice, fmt.Sprintf("Give %s a signature to work it out for each use", subject(plain, "", "")))
	}
	hint += strings.Join(advice, ". ")
	if signatures == "" || len(plain)+len(own) == 0 {
		return hint
	}
	return hint + ":\n" + signatures + code.Imports("and import what it needs")
}

// subject lists definitions at the start of a sentence, with one of two verbs.
func subject(defs []*definition, one, more string) string {
	names := make([]string, min(len(defs), mostNames))
	for i := range names {
		names[i] = "'" + defs[i].sym.Name + "'"
	}
	if more := len(defs) - len(names); more == 1 {
		names = append(names, "another one")
	} else if more > 1 {
		names = append(names, fmt.Sprintf("%d others", more))
	}
	verb := one
	if len(defs) > 1 {
		verb = more
	}
	return strings.TrimSpace(joinAnd(names) + " " + verb)
}

// signatureOf returns the signature to write for a definition, on a line of its own.
func signatureOf(d *definition, ty string) string {
	signature := fmt.Sprintf("\n    %s : %s", d.sym.Name, ty)
	if d.isPart() {
		signature += fmt.Sprintf("\n    %s = ...", d.sym.Name)
	}
	return signature
}

// adviseDeciding looks for definitions with a type that only the failing test decides.
func (p *program) adviseDeciding(tc *checker, d *diag.Diagnostic, starts bool) string {
	test := tc.test()
	if test == nil {
		return ""
	}
	trial := p.again(tc)
	if trial.checkDefinitions(starts) != nil {
		return ""
	}
	open := make([][]*types.Var, len(trial.unfinished))
	for i, u := range trial.unfinished {
		open[i] = unknowns(u.binding.scheme.Ty)
	}
	if _, err := trial.checkTest(test); !gone(d, err, trial, tc.current) {
		return ""
	}
	code := types.Printer{In: tc.module.Names()}.Code()
	var kinds []string
	signatures, complete, own := "", true, false
	var seen []*types.Var
	for i, u := range trial.unfinished { // a definition comes after what it uses
		decided := func(v *types.Var) bool {
			_, unknown := types.Prune(v).(*types.Var)
			return !unknown && !slices.Contains(seen, v)
		}
		if u.def.pattern != "" || !slices.ContainsFunc(open[i], decided) {
			continue
		}
		seen = append(seen, open[i]...)
		scheme := u.binding.scheme
		scheme.Ty = types.Resolve(scheme.Ty)
		complete = complete && len(unknowns(scheme.Ty)) == 0
		own = own || u.def.isPart()
		kinds = append(kinds, fmt.Sprintf("of '%s' is %s", u.def.sym.Name, tc.print.Scheme(tc.bindings[u.def.sym].scheme)))
		signatures += signatureOf(u.def, code.Scheme(scheme))
	}
	if len(kinds) == 0 {
		return ""
	}
	hint := fmt.Sprintf(".\nThe type %s, and only this test says what _ is there. A module does not depend on its tests. Say it in a signature", joinAnd(kinds))
	if own {
		hint += ", with a definition in place of the pattern"
	}
	if !complete || len(code.Nameless()) > 0 {
		return hint
	}
	return hint + ":\n" + signatures + code.Imports("and import what it needs")
}

// isPart reports whether a definition is one name of a pattern at top level.
func (d *definition) isPart() bool {
	let, ok := d.body.(ast.LetPat)
	if !ok {
		return false
	}
	whole, ok := let.Body.(ast.Var)
	return ok && strings.HasPrefix(whole.Name, ast.PatternPrefix)
}

// check checks a module without its tests. The constants in open get a general type
// with constraints, as if a signature said so.
func (p *program) check(m *resolve.Module, starts bool, open map[*symbol.Symbol]bool) (*checker, error) {
	check := func(ignoreMain bool) (*checker, error) {
		tc := p.checker(m)
		tc.open, tc.ignoreMain = open, ignoreMain
		err := tc.checkModule(starts)
		for err == errCheckAgain { // each time, more is known about some impl
			tc = p.again(tc)
			err = tc.checkModule(starts)
		}
		return tc, err
	}
	tc, err := check(false)
	if err != nil && tc.usedMain {
		// Only the end of the module is left then. Its main looked like one that starts a
		// program, but nothing starts with it, so the module can do without that
		return check(true)
	}
	return tc, err
}

// again returns a new checker for the module of another one, which knows already what
// the impls of the module need.
func (p *program) again(first *checker) *checker {
	tc := p.checker(first.module)
	tc.open, tc.ignoreMain, tc.needs = first.open, first.ignoreMain, first.needs
	return tc
}
