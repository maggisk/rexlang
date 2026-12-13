// Package callgraph builds a function dependency graph from a lowered IR program
// and emits it as a Graphviz DOT file.
package callgraph

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
)

// Node represents a function in the call graph.
type Node struct {
	Name       string // unique in the graph, such as Std$List$map
	Module     string // Std:List, or "" for the file that the graph is of
	Short      string // map
	IsExternal bool   // implemented in Go or JavaScript
}

// Edge represents a call/reference from one function to another.
type Edge struct {
	From string
	To   string
}

// Graph is a function dependency graph.
type Graph struct {
	Nodes map[string]*Node
	Edges []Edge
}

// Build constructs a call graph from a lowered IR program. Functions of the
// module that the graph is of stand out from the others.
func Build(prog *ir.Program, of *symbol.Module) *Graph {
	g := &Graph{Nodes: make(map[string]*Node)}

	// First pass: register all top-level definitions as nodes.
	nodes := map[*symbol.Symbol]string{}
	add := func(s *symbol.Symbol, external bool) {
		node := &Node{Name: s.Name, Short: s.Name, IsExternal: external}
		if s.Module != of {
			node.Module = s.Module.String()
			node.Name = strings.NewReplacer(":", "$", ".", "$").Replace(node.Module) + "$" + s.Name
		}
		g.Nodes[node.Name] = node
		nodes[s] = node.Name
	}
	ir.Definitions(prog, func(s *symbol.Symbol, _ func(func(*symbol.Symbol))) { add(s, false) })
	for _, d := range prog.Decls {
		if ext, ok := d.(ir.DExternal); ok {
			add(ext.Sym, true)
		}
	}

	// Second pass: collect edges from function bodies.
	seen := make(map[Edge]bool)
	ir.Definitions(prog, func(s *symbol.Symbol, refs func(func(*symbol.Symbol))) {
		refs(func(ref *symbol.Symbol) {
			to, ok := nodes[ref]
			edge := Edge{From: nodes[s], To: to}
			if ok && edge.From != edge.To && !seen[edge] { // without self-loops, for cleaner graphs
				seen[edge] = true
				g.Edges = append(g.Edges, edge)
			}
		})
	})
	return g
}

// WriteDot writes the call graph as a Graphviz DOT file.
func (g *Graph) WriteDot(w io.Writer) {
	fmt.Fprintln(w, "digraph callgraph {")
	fmt.Fprintln(w, `    rankdir=LR;`)
	fmt.Fprintln(w, `    node [fontname="Helvetica", fontsize=11];`)
	fmt.Fprintln(w, `    edge [color="#666666"];`)
	fmt.Fprintln(w)

	// Group nodes by module.
	modules := make(map[string][]string)
	for name, node := range g.Nodes {
		modules[node.Module] = append(modules[node.Module], name)
	}

	// Sort module names for deterministic output.
	var modNames []string
	for m := range modules {
		modNames = append(modNames, m)
	}
	sort.Strings(modNames)

	for _, mod := range modNames {
		names := modules[mod]
		sort.Strings(names)

		if mod == "" {
			// User-defined functions — no cluster, prominent styling.
			for _, name := range names {
				node := g.Nodes[name]
				style := `shape=box, style="filled,rounded", fillcolor="#d4edda"`
				if name == "main" {
					style = `shape=box, style="filled,bold,rounded", fillcolor="#b8daff", penwidth=2`
				}
				fmt.Fprintf(w, "    %s [label=%q, %s];\n", dotID(name), node.Short, style)
			}
		} else {
			// Stdlib/package module — cluster with subdued styling.
			clusterID := strings.NewReplacer(":", "_", "$", "_", ".", "_").Replace(mod)
			fmt.Fprintf(w, "    subgraph cluster_%s {\n", clusterID)
			fmt.Fprintf(w, "        label=%q;\n", mod)
			fmt.Fprintf(w, "        style=filled;\n")
			fmt.Fprintf(w, `        fillcolor="#f8f9fa";`)
			fmt.Fprintln(w)
			fmt.Fprintf(w, `        color="#dee2e6";`)
			fmt.Fprintln(w)
			for _, name := range names {
				node := g.Nodes[name]
				style := `shape=ellipse, style=filled, fillcolor="#e9ecef"`
				if node.IsExternal {
					style = `shape=ellipse, style="filled,dashed", fillcolor="#e9ecef"`
				}
				fmt.Fprintf(w, "        %s [label=%q, %s];\n", dotID(name), node.Short, style)
			}
			fmt.Fprintln(w, "    }")
		}
		fmt.Fprintln(w)
	}

	// Edges.
	for _, e := range g.Edges {
		fmt.Fprintf(w, "    %s -> %s;\n", dotID(e.From), dotID(e.To))
	}

	fmt.Fprintln(w, "}")
}

// dotID wraps a name as a quoted DOT identifier.
func dotID(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `\"`) + `"`
}
