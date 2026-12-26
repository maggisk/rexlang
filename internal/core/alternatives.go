package core

import (
	"slices"

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file prepares alternatives in patterns, a | b, for the backends. If the arm uses no variable of them, they are
// only a question about the value, and stay as they are without variables. Otherwise each alternative gets an arm of its
// own, and what the arm does becomes a function that all of these call:
//
//	match e                       match e
//	    when A r | B _ r ->           when value ->
//	        body                          let arm r = body
//	                                      in match value
//	                                          when A r1 -> arm r1
//	                                          when B _ r2 -> arm r2
//
// The function is a part of the one around it if the match is at the end of that, see loops.go in package ir.

// splitAlternatives does this in an expression. It changes the tree.
func splitAlternatives(expr Expr) {
	Walk(expr, func(e Expr) bool {
		if match, ok := e.(*Match); ok && slices.ContainsFunc(match.Arms, func(arm Arm) bool { return hasVariables(arm.Pat, false) }) {
			match.splitAlternatives()
		}
		return true
	})
}

func (e *Match) splitAlternatives() {
	var arms []Arm
	var functions []*Binding
	for _, arm := range e.Arms {
		if !hasVariables(arm.Pat, false) {
			arms = append(arms, arm)
			continue
		}
		used := map[*symbol.Symbol]bool{}
		Walk(arm.Body, func(part Expr) bool {
			if v, ok := part.(*Var); ok {
				used[v.Sym] = true
			}
			return true
		})
		pats := split(arm.Pat, used)
		if len(pats) == 1 {
			arms = append(arms, Arm{Pat: pats[0], Body: arm.Body})
			continue
		}
		var vars []*PVar // that the arm uses, each once
		variables(pats[0], func(v *PVar) {
			if used[v.Sym] {
				vars = append(vars, v)
			}
		})
		at := arm.Body.Place()
		function := &Binding{Sym: symbol.NewLocal("_arm", diag.Span{}), Body: arm.Body}
		for _, v := range slices.Backward(vars) {
			function.Body = &Lambda{Node: Node{Ty: types.TFun(v.Ty, function.Body.Type()), At: at}, Param: v.Sym, Body: function.Body}
		}
		function.Scheme.Ty = function.Body.Type()
		functions = append(functions, function)
		for _, pat := range pats {
			own := map[*symbol.Symbol]*symbol.Symbol{}
			pat = renamed(pat, own)
			call := Expr(&Var{Node: Node{Ty: function.Scheme.Ty, At: at}, Sym: function.Sym})
			for _, v := range vars {
				_, result, _ := types.SplitFun(call.Type())
				call = &App{Node: Node{Ty: result, At: at}, Func: call, Arg: &Var{Node: Node{Ty: v.Ty, At: at}, Sym: own[v.Sym]}}
			}
			arms = append(arms, Arm{Pat: pat, Body: call})
		}
	}
	if len(functions) == 0 {
		e.Arms = arms
		return
	}
	of := Node{Ty: e.Scrutinee.Type(), At: e.At}
	value := symbol.NewLocal("_value", diag.Span{})
	inside := Expr(&Match{Node: e.Node, Scrutinee: &Var{Node: of, Sym: value}, Arms: arms})
	for _, function := range slices.Backward(functions) {
		inside = &Let{Node: e.Node, Group: &Group{Bindings: []*Binding{function}}, Body: inside}
	}
	e.Arms = []Arm{{Pat: &PVar{Node: of, Sym: value}, Body: inside}}
}

// parts returns the patterns inside of a pattern.
func parts(pat Pattern) []Pattern {
	switch p := pat.(type) {
	case *PCons:
		return []Pattern{p.Head, p.Tail}
	case *PTuple:
		return p.Items
	case *PCtor:
		return p.Args
	case *PRecord:
		return mapped(p.Fields, func(f PField) Pattern { return f.Pat })
	case *POr:
		return p.Alts
	}
	return nil
}

// withParts returns a pattern with others inside of it.
func withParts(pat Pattern, parts []Pattern) Pattern {
	switch p := pat.(type) {
	case *PCons:
		return &PCons{Node: p.Node, Head: parts[0], Tail: parts[1]}
	case *PTuple:
		return &PTuple{Node: p.Node, Items: parts}
	case *PCtor:
		return &PCtor{Node: p.Node, Sym: p.Sym, Args: parts}
	case *PRecord:
		i := -1
		return &PRecord{Node: p.Node, Fields: mapped(p.Fields, func(f PField) PField {
			i++
			return PField{Name: f.Name, Pat: parts[i]}
		})}
	case *POr:
		return &POr{Node: p.Node, Alts: parts}
	}
	return pat
}

// hasVariables reports whether some alternatives in a pattern have variables, or one that is inside of alternatives.
func hasVariables(pat Pattern, inside bool) bool {
	if _, ok := pat.(*PVar); ok {
		return inside
	}
	_, or := pat.(*POr)
	return slices.ContainsFunc(parts(pat), func(part Pattern) bool { return hasVariables(part, inside || or) })
}

// variables visits the variables of a pattern, of alternatives those of the first one.
func variables(pat Pattern, visit func(*PVar)) {
	switch p := pat.(type) {
	case *PVar:
		visit(p)
	case *POr:
		variables(p.Alts[0], visit)
	default:
		for _, part := range parts(pat) {
			variables(part, visit)
		}
	}
}

// split returns patterns that match the same together, tried in this order, and in which no alternatives have
// variables. The arm uses some variables, and the others are not needed.
func split(pat Pattern, used map[*symbol.Symbol]bool) []Pattern {
	if or, ok := pat.(*POr); ok {
		needed := false
		variables(or, func(v *PVar) { needed = needed || used[v.Sym] })
		if !needed {
			return []Pattern{withoutVariables(or)}
		}
		var all []Pattern
		for _, alt := range or.Alts {
			all = append(all, split(alt, used)...)
		}
		return all
	}
	// Each way to choose one for every part, where the first part changes last
	ways := [][]Pattern{nil}
	for _, part := range parts(pat) {
		var more [][]Pattern
		choices := split(part, used)
		for _, way := range ways {
			for _, choice := range choices {
				more = append(more, append(slices.Clone(way), choice))
			}
		}
		ways = more
	}
	return mapped(ways, func(way []Pattern) Pattern { return withParts(pat, way) })
}

func withoutVariables(pat Pattern) Pattern {
	if v, ok := pat.(*PVar); ok {
		return &PWild{Node: v.Node}
	}
	return withParts(pat, mapped(parts(pat), withoutVariables))
}

// renamed returns a pattern with variables of its own, and notes which one stands for which.
func renamed(pat Pattern, own map[*symbol.Symbol]*symbol.Symbol) Pattern {
	if v, ok := pat.(*PVar); ok {
		own[v.Sym] = symbol.NewLocal(v.Sym.Name, v.Sym.At)
		return &PVar{Node: v.Node, Sym: own[v.Sym]}
	}
	return withParts(pat, mapped(parts(pat), func(part Pattern) Pattern { return renamed(part, own) }))
}

func mapped[A, B any](list []A, of func(A) B) []B {
	out := make([]B, len(list))
	for i, a := range list {
		out[i] = of(a)
	}
	return out
}
