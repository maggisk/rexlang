package resolve

import (
	"slices"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/symbol"
)

// Group is a part of a module that has to be evaluated together: definitions
// that use each other, or an impl. Recursive says that the definitions do, also
// if it is a single one that uses itself.
type Group struct {
	Definitions []*Definition
	Recursive   bool
	Impl        *ast.ImplDecl
}

// Uses returns the numbers of the definitions that each definition of the module
// uses, and after those what each impl uses.
func (m *Module) Uses() [][]int {
	index := make(map[*symbol.Symbol]int, len(m.Definitions))
	for i, d := range m.Definitions {
		index[d.Sym] = i
	}
	uses := make([][]int, 0, len(m.Definitions)+len(m.Impls))
	for _, d := range m.Definitions {
		uses = append(uses, Uses(d.Body, index))
	}
	for _, impl := range m.Impls {
		uses = append(uses, Uses(impl, index))
	}
	return uses
}

// Order returns the definitions and impls of the module in an order in which each
// comes after what it uses, as far as possible. The backends evaluate constants
// in this order. uses is the result of Uses.
func (m *Module) Order(uses [][]int) []Group {
	// Impls count as nodes after the definitions, but go first: they come right
	// after what they use, so that what uses them comes later.
	order := make([]int, 0, len(uses))
	for i := range m.Impls {
		order = append(order, len(m.Definitions)+i)
	}
	for i := range m.Definitions {
		order = append(order, i)
	}
	var groups []Group
	for _, component := range Components(order, uses) {
		if i := component[0]; i >= len(m.Definitions) {
			groups = append(groups, Group{Impl: &m.Impls[i-len(m.Definitions)]})
			continue
		}
		g := Group{Recursive: len(component) > 1 || slices.Contains(uses[component[0]], component[0])}
		for _, i := range component {
			g.Definitions = append(g.Definitions, m.Definitions[i])
		}
		groups = append(groups, g)
	}
	return groups
}

// Mentions calls visit for the symbol of every value that an expression
// mentions, in the order of the source.
func Mentions(expr ast.Expr, visit func(*symbol.Symbol)) {
	ast.Walk(expr, func(e ast.Expr) bool {
		switch e := e.(type) {
		case ast.Var:
			visit(e.Sym)
		case ast.TaggedTemplate:
			visit(e.Sym)
		}
		return true
	})
}

// Uses returns the numbers that index gives to the values that an expression
// mentions, without repeats, in the order of the source.
func Uses(expr ast.Expr, index map[*symbol.Symbol]int) []int {
	var out []int
	seen := map[int]bool{}
	Mentions(expr, func(s *symbol.Symbol) {
		if i, ok := index[s]; ok && !seen[i] {
			seen[i] = true
			out = append(out, i)
		}
	})
	return out
}

// Components groups nodes that can reach each other (Tarjan's algorithm). A
// group comes after the groups it uses, and otherwise as early as its first
// member comes in order. The members of a group are sorted.
func Components(order []int, uses [][]int) [][]int {
	var (
		result  [][]int
		stack   []int
		next    = 1
		number  = make([]int, len(uses)) // 0: not visited yet
		lowest  = make([]int, len(uses))
		onStack = make([]bool, len(uses))
		visit   func(n int)
	)
	visit = func(n int) {
		number[n], lowest[n] = next, next
		next++
		stack = append(stack, n)
		onStack[n] = true
		for _, m := range uses[n] {
			if number[m] == 0 {
				visit(m)
				lowest[n] = min(lowest[n], lowest[m])
			} else if onStack[m] {
				lowest[n] = min(lowest[n], number[m])
			}
		}
		if lowest[n] != number[n] {
			return
		}
		var component []int
		for onStack[n] {
			m := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[m] = false
			component = append(component, m)
		}
		slices.Sort(component)
		result = append(result, component)
	}
	for _, n := range order {
		if number[n] == 0 {
			visit(n)
		}
	}
	return result
}

// InOrder returns 0, 1, ... n-1.
func InOrder(n int) []int {
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	return order
}
