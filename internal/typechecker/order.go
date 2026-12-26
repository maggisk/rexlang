package typechecker

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
)

// This file sorts the definitions of a module, so that every constant comes after all that
// is needed to work it out. The names in it are not enough for that. In
//
//	title = show Card
//
//	impl Show Card where
//	    show _ = prefix ++ "card"
//
//	prefix = "a "
//
// title needs prefix, although neither mentions the other. So this looks at the evidence in
// the typed tree.
//
// A constant needs the constants that it mentions, those that the functions it mentions
// do, and so on. An operator such as == mentions the method that it stands for, and "${x}"
// mentions show. If the code that this reaches mentions a method for which the impl is
// known, the method of that impl counts too. If it passes the evidence of an impl to
// something, then it depends on which methods that something calls. A method of the impl
// counts if any code that was reached calls the method without knowing the impl. That can be too much,
// but then a program has to be rather strange: the constant needs a method of an impl
// that is never called for it, and the impl needs the constant.
//
// Following this for each constant would take long in a module with many. So first all
// methods of an impl count for whoever mentions its evidence, which makes one graph
// for the whole module. Only for constants that this finds in a circle the question is
// answered exactly, and if one needs itself, that is an error.

// mentioned is what the body of a definition or method mentions.
type mentioned struct {
	names   []*core.Binding  // definitions, and methods of known impls
	passed  []*core.Impl     // as evidence for something
	methods []*symbol.Symbol // without knowing the impl
}

// mentionedBy returns what a binding at top level mentions.
func (p *program) mentionedBy(b *core.Binding) *mentioned {
	if m := p.mentions[b]; m != nil {
		return m
	}
	m := &mentioned{}
	p.mentions[b] = m
	seen := map[any]bool{}
	first := func(of any) bool { was := seen[of]; seen[of] = true; return !was }
	var evidence func([]core.Evidence)
	evidence = func(list []core.Evidence) {
		for _, e := range list {
			if by, ok := e.(*core.ByImpl); ok && first(by) {
				if first(by.Impl) {
					m.passed = append(m.passed, by.Impl)
				}
				evidence(by.Needs)
			}
		}
	}
	method := func(s *symbol.Symbol, of core.Evidence) {
		switch by := of.(type) {
		case *core.ByImpl:
			i := slices.IndexFunc(by.Impl.Methods, func(b *core.Binding) bool { return b.Sym == s })
			if method := by.Impl.Methods[i]; first(method) {
				m.names = append(m.names, method)
			}
			evidence(by.Needs)
		case core.Given:
			if first(s) {
				m.methods = append(m.methods, s)
			}
		}
	}
	core.Walk(b.Body, func(e core.Expr) bool {
		switch e := e.(type) {
		case *core.Interp:
			for _, show := range e.Shows {
				if show != nil {
					method(p.source.Prelude.ShowMethod, show)
				}
			}
		case *core.Assert:
			if e.Show != nil {
				method(p.source.Prelude.ShowMethod, e.Show)
			}
		case *core.Binary:
			if s := p.source.Prelude.MethodOf(core.TraitOf(e.Evidence)); s != nil && !core.ComparesDirectly(e.Op, e.Left.Type()) {
				method(s, e.Evidence)
			}
		case *core.Var:
			if e.Sym.Kind == symbol.Method {
				method(e.Sym, e.Evidence[0])
				evidence(e.Evidence[1:])
				break
			}
			if d := p.trees[e.Sym]; d != nil && first(d) {
				m.names = append(m.names, d)
			}
			evidence(e.Evidence)
		}
		return true
	})
	return m
}

// needed is what evaluating a constant can need.
type needed struct {
	all []*core.Binding
	// What led to each of them
	from map[*core.Binding]*core.Binding
}

func (p *program) neededBy(constant *core.Binding) needed {
	n := needed{all: []*core.Binding{constant}, from: map[*core.Binding]*core.Binding{}}
	passed, methods := map[*core.Impl]bool{}, map[*symbol.Symbol]bool{}
	reach := func(b, from *core.Binding) {
		if n.from[b] == nil {
			n.from[b] = from
			if b != constant {
				n.all = append(n.all, b)
			}
		}
	}
	for i := 0; i < len(n.all); i++ {
		b := n.all[i]
		m := p.mentionedBy(b)
		for _, name := range m.names {
			reach(name, b)
		}
		for _, impl := range m.passed {
			if !passed[impl] {
				passed[impl] = true
				for _, method := range impl.Methods {
					if methods[method.Sym] {
						reach(method, b)
					}
				}
			}
		}
		for _, s := range m.methods {
			if methods[s] {
				continue
			}
			methods[s] = true
			for impl := range passed {
				for _, method := range impl.Methods {
					if method.Sym == s {
						reach(method, b)
					}
				}
			}
		}
	}
	return n
}

// sortDefinitions returns the definitions and impls of the module in the order that
// core.Module.Steps promises, and otherwise as they stand in the source. Impls go first,
// right after what they mention.
func (tc *checker) sortDefinitions() ([]core.Step, error) {
	// The nodes are the methods of impls, and after those the definitions
	var nodes []*core.Binding
	number := map[*core.Binding]int{}
	implOf := map[*core.Binding]*instance{}
	left := map[*instance]int{} // how many of its methods are not in the result yet
	var steps []core.Step
	add := func(b *core.Binding) {
		number[b] = len(nodes)
		nodes = append(nodes, b)
	}
	for _, inst := range slices.Concat(tc.impls, tc.derivedHere) {
		if left[inst] = len(inst.tree.Methods); left[inst] == 0 {
			steps = append(steps, core.Step{Impl: inst.tree})
		}
		for _, b := range inst.tree.Methods {
			add(b)
			implOf[b] = inst
		}
	}
	for _, d := range tc.definitions {
		add(d.tree)
		tc.trees[d.sym] = d.tree
	}
	names, all := make([][]int, len(nodes)), make([][]int, len(nodes))
	for i, b := range nodes {
		m := tc.mentionedBy(b)
		for _, name := range m.names {
			if j, own := number[name]; own {
				all[i] = append(all[i], j)
				if implOf[name] == nil {
					names[i] = append(names[i], j)
				}
			}
		}
		for _, impl := range m.passed {
			for _, method := range impl.Methods {
				if j, own := number[method]; own {
					all[i] = append(all[i], j)
				}
			}
		}
	}

	finish := func(component []int, uses [][]int) {
		if inst := implOf[nodes[component[0]]]; inst != nil {
			if left[inst]--; left[inst] == 0 {
				steps = append(steps, core.Step{Impl: inst.tree})
			}
			return
		}
		g := &core.Group{Recursive: len(component) > 1 || slices.Contains(uses[component[0]], component[0])}
		for _, i := range component {
			g.Bindings = append(g.Bindings, nodes[i])
		}
		steps = append(steps, core.Step{Group: g})
	}
	for _, component := range resolve.Components(resolve.InOrder(len(nodes)), all) {
		if len(component) == 1 {
			finish(component, names)
			continue
		}
		// Within a circle, names decide, and what constants need
		for _, i := range component {
			if _, isFunction := nodes[i].Body.(*core.Lambda); isFunction || nodes[i].PerUse {
				continue
			}
			n := tc.neededBy(nodes[i])
			if n.from[nodes[i]] != nil {
				return nil, tc.needsItself(nodes[i], n)
			}
			for _, b := range n.all[1:] {
				if j, own := number[b]; own && implOf[b] == nil && slices.Contains(component, j) {
					names[i] = append(names[i], j)
				}
			}
		}
		for _, part := range resolve.Components(component, within(names, component)) {
			finish(part, names)
		}
	}
	return steps, nil
}

// within returns what is used of some nodes by each of them.
func within(uses [][]int, nodes []int) [][]int {
	inside := map[int]bool{}
	for _, i := range nodes {
		inside[i] = true
	}
	out := make([][]int, len(uses))
	for _, i := range nodes {
		for _, j := range uses[i] {
			if inside[j] {
				out[i] = append(out[i], j)
			}
		}
	}
	return out
}

// needsItself reports that a constant cannot be worked out, because an impl that is needed
// for it needs the constant. If only names lead back to it, checkCycles has found that.
func (tc *checker) needsItself(constant *core.Binding, n needed) error {
	implOf := map[*core.Binding]*core.Impl{}
	for _, all := range []map[instanceKey]*instance{tc.instances, tc.program.derived} {
		for _, inst := range all {
			if inst.tree != nil { // otherwise it is one of Num
				for _, b := range inst.tree.Methods {
					implOf[b] = inst.tree
				}
			}
		}
	}
	name := func(b *core.Binding) string {
		if impl := implOf[b]; impl != nil {
			return fmt.Sprintf("%s of impl %s %s", b.Sym.Name, impl.Trait.Name, tc.print.Code().Argument(impl.Scheme.Ty))
		}
		if d := tc.definitionOf[b.Sym]; d != nil {
			return d.label()
		}
		return tc.print.Symbols(b.Sym)[0]
	}
	path := []string{name(constant)}
	var trait *symbol.Symbol // of a method on the way
	for b := n.from[constant]; b != constant; b = n.from[b] {
		path = append(path, name(b))
		if impl := implOf[b]; impl != nil {
			trait = impl.Trait
		}
	}
	path = append(path, name(constant))
	slices.Reverse(path)
	d := tc.definitionOf[constant.Sym]
	advice := parameterInstead(d)
	if advice != "" && trait != nil && tc.needsItselfFirst(constant) { // a function would call itself without end
		advice += ". That alone would never end. " + tc.laterInstead(trait)
	}
	return diag.At(errorAt(d.line, "the constant %s is defined through itself: %s. A constant cannot mention itself, not even inside a function or an impl%s",
		path[0], strings.Join(path, " -> "), advice), d.line, d.sym.At)
}

// parameterInstead tells how to make a function of a constant.
func parameterInstead(d *definition) string {
	if d.pattern != "" {
		return ""
	}
	return fmt.Sprintf(". Give it a parameter: %s _ = ..., and write %s () where you use it", d.label(), d.label())
}
