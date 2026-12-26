package ir

import (
	"fmt"
	"slices"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file finds out which code may wait for a message. JavaScript cannot stop in the middle of a
// function, unless that is a generator, which is slower. So only what may wait should become one.
//
// # Arrows
//
// The result is in the types. A function of the type a ~> b may wait once it gets its argument, one of the type
// a -> b never does. Where an a ~> b is asked for, an a -> b is fine too. The externals that wait are
//
//	receive : Pid a ~> a
//	receiveTimeout : Pid a -> Int ~> Maybe a
//	call : Pid b -> (Pid a ~> b) ~> a
//
// and tryCall, which is like call. What calls something that waits may wait itself, so its own arrow is a ~> too:
// the last one of a Func or a lambda, which is where it has all its arguments. Apart from that, this
// is checking types once more: if a function goes into a field, a list, a message or a variable, the type of
// that has to fit. Verify checks that all of this is so.
//
// A host function waits for no message of Rex. All other functions in the type of an external are a ~> b: those
// that it gets can be anything, and it can give back what it got at another time. Only try of Std:Result waits
// if its argument does.
//
// A companion file outside of the standard library can also put such a function into something. So if it gives back a value of a declared
// type, or calls a function of the program with one, each function in the fields of that type can wait. The same is true for
// the type parameters of its externals, as in keep : a -> () and kept : () -> a, for every type that a use gives them: directly, or as a
// type parameter of the definition that the use is in (see isHost). That is also so where such a file only gets something: if it keeps
// a function that gets a function, then who calls it later can give it one that waits. Where the program calls what is in there, the
// code may wait then. The functions that it puts there itself stay as they are.
//
// # Versions
//
// Whether map waits depends on the function that it gets. If it were one answer for the program, a single
//
//	map (\pid -> call pid Get) pids
//
// would make every map slow. So a function at top level can exist twice: the quiet version for uses in which nothing
// that it gets may wait, and the waiting version, a copy, for the others. Both look the same to the rest of the
// compiler. A use needs the waiting version if one of the arrows that the caller decides is a ~> there.
// Everything else has one type for the whole program: local functions, constants, the fields of constructors and the
// methods of traits.
//
// # How it works
//
// While this runs, each arrow in each type has a third argument, the type parameter that stands for the answer, called
// its node. One walk over the program gives every type its nodes, and notes which of them follow from which others:
// if a function goes from one place to another and the first type says ~>, the second has to. Then all nodes that
// follow from a wait are true, and no others. A last walk puts the answers in.

// waiter finds out what may wait.
type waiter struct {
	isSet   map[node]bool
	then    map[node][]node
	whenSet map[node][]func()
	queue   []node // set, but what follows from them is not yet
	todo    []func()
	current node // of the code that is being looked at
	uses    map[*symbol.Symbol]*use
	host    map[*types.Param]node // see isHost
	hosts   bool                  // there are companion files that can keep things
	tree    *core.Program
	// What the program declares, with nodes
	types  map[*symbol.Symbol]*core.Type
	ctors  map[*symbol.Symbol]types.Scheme
	slots  map[*symbol.Symbol]waitingFunc
	funcs  map[*symbol.Symbol]waitingFunc
	values map[*symbol.Symbol]types.Scheme // constants and local variables
}

// node is something that may wait or not. nil never does.
type node = *types.Param

// waitingFunc is a function or a method with the types in which each arrow has its node.
type waitingFunc struct {
	types.Scheme
	takes int       // arguments at once
	waits node      // once it has them
	of    *versions // at top level
}

// versions has the two versions of a group of functions at top level.
type versions struct {
	quiet, waiting *FuncGroup // the second is nil as long as nothing needs it
	marked         *FuncGroup // the waiting version with nodes
}

// use is a mention of a known function. While this runs, it has a symbol of its own.
type use struct {
	sym   *symbol.Symbol
	waits node
}

// Waiting returns the program with the answers in its types, and with the versions that it needs. It stays
// as it is if nothing waits.
func Waiting(prog *Program) *Program {
	if !slices.ContainsFunc(prog.Decls, func(d Decl) bool {
		external, ok := d.(DExternal)
		return ok && waitsItself(external.Sym)
	}) {
		return prog
	}
	return (&waiter{
		isSet: map[node]bool{}, then: map[node][]node{}, whenSet: map[node][]func(){},
		uses:  map[*symbol.Symbol]*use{},
		host:  map[*types.Param]node{},
		tree:  prog.Tree,
		types: map[*symbol.Symbol]*core.Type{}, ctors: map[*symbol.Symbol]types.Scheme{},
		slots: map[*symbol.Symbol]waitingFunc{}, funcs: map[*symbol.Symbol]waitingFunc{}, values: map[*symbol.Symbol]types.Scheme{},
	}).program(prog)
}

// waitsItself reports whether an external waits for a message.
func waitsItself(s *symbol.Symbol) bool {
	return s.Module.IsStd("Process") && slices.Contains([]string{"receive", "receiveTimeout", "call", "tryCall"}, s.Name)
}

// Waits reports whether a function of some type may wait for a message when it gets the n-th of its arguments, counted
// from 1.
func Waits(ty types.Type, n int) bool {
	for ; n > 1; n-- {
		_, ty, _ = types.SplitFun(ty)
	}
	con, ok := ty.(types.TCon)
	return ok && con.Sym == symbol.WaitingFun
}

// isTry reports whether an external is the one that only calls its argument.
func isTry(s *symbol.Symbol) bool { return s.Module.IsStd("Result") && s.Name == "try" }

// ---------------------------------------------------------------------------
// Nodes
// ---------------------------------------------------------------------------

func (w *waiter) newNode() node { return &types.Param{Name: "waits"} }

func (w *waiter) isTrue(n node) bool { return w.isSet[n] }

func (w *waiter) set(n node) {
	if n != nil && !w.isSet[n] {
		w.isSet[n] = true
		w.queue = append(w.queue, n)
	}
}

// follows notes that if one thing may wait, another one may too.
func (w *waiter) follows(from, to node) {
	switch {
	case from == nil || from == to:
	case w.isSet[from]:
		w.set(to)
	default:
		w.then[from] = append(w.then[from], to)
	}
}

// settle works out everything that follows, until there is nothing more to do.
func (w *waiter) settle() {
	for len(w.queue)+len(w.todo) > 0 {
		if len(w.todo) > 0 {
			next := w.todo[0]
			w.todo = w.todo[1:]
			next()
			continue
		}
		n := w.queue[len(w.queue)-1]
		w.queue = w.queue[:len(w.queue)-1]
		for _, to := range w.then[n] {
			w.set(to)
		}
		w.todo = append(w.todo, w.whenSet[n]...)
		delete(w.then, n)
		delete(w.whenSet, n)
	}
}

// ---------------------------------------------------------------------------
// Types with nodes
// ---------------------------------------------------------------------------

// marked returns a type in which each arrow has a new node.
func (w *waiter) marked(ty types.Type) types.Type {
	con, ok := ty.(types.TCon)
	if !ok {
		return ty
	}
	args := each(con.Args, w.marked)
	if con.Sym == symbol.Fun {
		args = append(args, w.newNode())
	}
	return types.TCon{Sym: con.Sym, Args: args}
}

// splitMarked returns the parts of a function type with nodes.
func splitMarked(ty types.Type) (param, result types.Type, waits node) {
	con := ty.(types.TCon)
	if con.Sym != symbol.Fun {
		panic("no function: " + types.TypeToString(ty))
	}
	return con.Args[0], con.Args[1], con.Args[2].(node)
}

// resultAfter returns what is left of a function type after some arguments, and the node of the last one.
func resultAfter(ty types.Type, args int) (result types.Type, waits node) {
	for range args {
		_, ty, waits = splitMarked(ty)
	}
	return ty, waits
}

// flow notes that a value of one type goes to a place of another one. They are the same but for their nodes.
func (w *waiter) flow(from, to types.Type) {
	a, ok := from.(types.TCon)
	if !ok {
		return
	}
	b := to.(types.TCon)
	switch a.Sym {
	case symbol.Fun:
		w.follows(a.Args[2].(node), b.Args[2].(node))
		w.flow(b.Args[0], a.Args[0])
		w.flow(a.Args[1], b.Args[1])
	case symbol.List, symbol.Tuple:
		for i := range a.Args {
			w.flow(a.Args[i], b.Args[i])
		}
	default: // how a declared type uses its arguments is not known here
		for i := range a.Args {
			w.flow(a.Args[i], b.Args[i])
			w.flow(b.Args[i], a.Args[i])
		}
	}
}

// arrow is an arrow in the type of a definition: the one with a certain number, from the left.
type arrow struct {
	node
	// Who uses the definition decides it, or the definition does. In an argument of a declared type, both do
	isInput, isOutput bool
}

func arrows(ty types.Type, isInput, isOutput bool, list []arrow) []arrow {
	con, ok := ty.(types.TCon)
	if !ok {
		return list
	}
	switch con.Sym {
	case symbol.Fun:
		list = arrows(con.Args[0], isOutput, isInput, list)
		list = arrows(con.Args[1], isInput, isOutput, list)
		return append(list, arrow{con.Args[2].(node), isInput, isOutput})
	case symbol.List, symbol.Tuple:
	default:
		isInput, isOutput = true, true
	}
	for _, arg := range con.Args {
		list = arrows(arg, isInput, isOutput, list)
	}
	return list
}

// found returns a type with the answers instead of nodes.
func (w *waiter) found(ty types.Type) types.Type {
	con, ok := ty.(types.TCon)
	if !ok {
		return ty
	}
	args := each(con.Args, w.found)
	if con.Sym == symbol.Fun && len(args) == 3 { // some parts of a program that are no functions are never marked
		if args = args[:2:2]; w.isSet[con.Args[2].(node)] {
			return types.TCon{Sym: symbol.WaitingFun, Args: args}
		}
	}
	return types.TCon{Sym: con.Sym, Args: args}
}

// ---------------------------------------------------------------------------
// The program
// ---------------------------------------------------------------------------

func (w *waiter) program(prog *Program) *Program {
	ofGroup := map[*symbol.Symbol]*versions{} // by the first function
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case DType:
			w.declareType(d.Decl)
		case DTrait:
			for _, m := range d.Methods {
				scheme := m.Scheme
				scheme.Ty = w.marked(scheme.Ty)
				w.slots[m.Sym] = w.waitingFunc(scheme, m.Params, nil)
			}
		case DFuncs:
			v := &versions{quiet: &d.FuncGroup}
			if d.Funcs[0].Impl != nil {
				v = nil
			}
			for _, f := range d.Funcs {
				w.declareFunc(f, v)
			}
			ofGroup[d.Funcs[0].Sym] = v
		case DConst:
			w.values[d.Sym] = types.Scheme{Params: d.Scheme.Params, Ty: w.marked(d.Scheme.Ty)}
		}
	}
	for _, d := range prog.Decls {
		if d, ok := d.(DExternal); ok && isCompanion(d.Sym) {
			w.hosts = true
			for _, p := range d.Scheme.Params {
				w.set(w.isHost(p))
			}
			w.gives(d.Scheme.Ty, true, map[given]bool{})
		}
	}
	marked := make([]Decl, len(prog.Decls))
	constWaits, testWaits := map[*symbol.Symbol]node{}, map[string]node{}
	for i, d := range prog.Decls {
		marked[i] = d
		switch d := d.(type) {
		case DImpl:
			w.impl(d.Impl)
		case DFuncs:
			marked[i] = DFuncs{*w.group(&d.FuncGroup)}
		case DConst:
			constWaits[d.Sym] = w.newNode()
			w.current = constWaits[d.Sym]
			body, ty := w.expr(d.Body)
			w.flow(ty, w.values[d.Sym].Ty)
			marked[i] = DConst{Sym: d.Sym, Scheme: w.values[d.Sym], Body: body}
		case DTest:
			testWaits[d.Name] = w.newNode()
			w.current = testWaits[d.Name]
			body, _ := w.expr(d.Body)
			marked[i] = DTest{Name: d.Name, Body: body, Skip: d.Skip}
		}
	}
	var start *Callee
	if prog.Start != nil {
		callee, _ := w.callee(*prog.Start)
		start = &callee
	}
	w.settle()

	out := &Program{Tests: prog.Tests, Marked: true, Tree: prog.Tree}
	c := copier{waits: w}
	for _, d := range marked {
		switch d := d.(type) {
		case DType:
			d.Decl = w.foundType(d.Decl)
			out.Decls = append(out.Decls, d)
		case DTrait:
			d.Methods = each(d.Methods, func(m MethodSlot) MethodSlot {
				m.Scheme.Ty, m.Waits = w.found(w.slots[m.Sym].Ty), w.isSet[w.slots[m.Sym].waits]
				return m
			})
			out.Decls = append(out.Decls, d)
		case DFuncs:
			groups := []*FuncGroup{&d.FuncGroup}
			if v := ofGroup[d.Funcs[0].Sym]; v != nil && v.waiting != nil {
				groups = append(groups, v.marked)
			}
			for _, g := range groups {
				out.Decls = append(out.Decls, DFuncs{FuncGroup{Funcs: each(g.Funcs, c.function), Loop: g.Loop, Joined: g.Joined}})
			}
		case DConst:
			out.Decls = append(out.Decls, DConst{Sym: d.Sym, Scheme: c.scheme(d.Scheme), Body: c.expr(d.Body), Waits: w.isSet[constWaits[d.Sym]]})
		case DTest:
			out.Decls = append(out.Decls, DTest{Name: d.Name, Body: c.expr(d.Body), Waits: w.isSet[testWaits[d.Name]], Skip: d.Skip})
		default:
			out.Decls = append(out.Decls, d)
		}
	}
	if start != nil {
		found := c.callee(*start)
		out.Start = &found
	}
	return Shake(out) // not every function needs its quiet version
}

func (w *waiter) declareType(t *core.Type) {
	marked := &core.Type{Sym: t.Sym, Params: t.Params, Record: t.Record}
	args := make([]types.Type, len(t.Params))
	for i, p := range t.Params {
		args[i] = p
	}
	for _, c := range t.Ctors {
		ctor := &core.Ctor{Sym: c.Sym, Args: each(c.Args, w.marked), Fields: c.Fields}
		marked.Ctors = append(marked.Ctors, ctor)
		var ty types.Type = types.TCon{Sym: t.Sym, Args: args}
		for _, arg := range slices.Backward(ctor.Args) { // making a value waits for nothing
			ty = types.TCon{Sym: symbol.Fun, Args: []types.Type{arg, ty, w.newNode()}}
		}
		w.ctors[c.Sym] = types.Scheme{Params: t.Params, Ty: ty}
	}
	w.types[t.Sym] = marked
}

func (w *waiter) foundType(t *core.Type) *core.Type {
	found := &core.Type{Sym: t.Sym, Params: t.Params, Record: t.Record}
	for _, c := range w.types[t.Sym].Ctors {
		found.Ctors = append(found.Ctors, &core.Ctor{Sym: c.Sym, Args: each(c.Args, w.found), Fields: c.Fields})
	}
	return found
}

func (w *waiter) declareFunc(f *Func, of *versions) {
	scheme := f.Scheme
	scheme.Ty = w.marked(scheme.Ty)
	w.funcs[f.Sym] = w.waitingFunc(scheme, len(f.Params), of)
}

func (w *waiter) waitingFunc(scheme types.Scheme, takes int, of *versions) waitingFunc {
	f := waitingFunc{Scheme: scheme, takes: takes, waits: w.newNode(), of: of}
	if takes > 0 {
		_, f.waits = resultAfter(scheme.Ty, takes)
	}
	return f
}

// group looks at functions that are declared already.
func (w *waiter) group(g *FuncGroup) *FuncGroup {
	return &FuncGroup{Loop: g.Loop, Joined: g.Joined, Funcs: each(g.Funcs, func(f *Func) *Func {
		declared := w.funcs[f.Sym]
		marked := *f
		marked.Scheme = declared.Scheme
		outer := w.current
		w.current = declared.waits
		var result types.Type
		marked.Params, result = w.params(f.Params, declared.Ty)
		body, ty := w.expr(f.Body)
		w.flow(ty, result)
		w.current = outer
		marked.Body = body
		return &marked
	})}
}

// params gives parameters the types that the one of the function says, and returns that of the result.
func (w *waiter) params(params []Param, ty types.Type) ([]Param, types.Type) {
	return each(params, func(p Param) Param {
		p.Ty, ty, _ = splitMarked(ty)
		w.values[p.Sym] = types.Scheme{Ty: p.Ty}
		return p
	}), ty
}

// ---------------------------------------------------------------------------
// What companion files can make
// ---------------------------------------------------------------------------

// isCompanion reports whether an external is in a companion file that can keep what it gets, and give it back at another
// time. Those of the standard library do not.
func isCompanion(external *symbol.Symbol) bool { return external.Module.Package != symbol.StdPackage }

// given is a declared type that a companion file gives to the program, or gets.
type given struct {
	*symbol.Symbol
	toProgram bool
}

// gives notes what can be in the values that a companion file gives to the program, as far as it is in the fields of a type. All
// types that it sees go through this, since it can also give something to a function that it has got.
func (w *waiter) gives(ty types.Type, toProgram bool, seen map[given]bool) {
	con, isKnown := ty.(types.TCon)
	if !isKnown { // isHost is for these
		return
	}
	switch con.Sym {
	case symbol.Fun:
		w.gives(con.Args[0], !toProgram, seen)
		w.gives(con.Args[1], toProgram, seen)
		return
	case symbol.List, symbol.Tuple:
		for _, arg := range con.Args {
			w.gives(arg, toProgram, seen)
		}
		return
	}
	for _, arg := range con.Args { // how the type uses them is not known here
		w.gives(arg, true, seen)
		w.gives(arg, false, seen)
	}
	declared := w.types[con.Sym]
	if declared == nil || seen[given{con.Sym, toProgram}] {
		return
	}
	seen[given{con.Sym, toProgram}] = true
	for _, c := range declared.Ctors {
		for _, field := range c.Args {
			for _, a := range arrows(field, !toProgram, toProgram, nil) {
				if a.isOutput {
					w.set(a.node)
				}
			}
			w.gives(field, toProgram, seen)
		}
	}
}

// isHost returns the node that says whether a companion file can keep a value of a type parameter, or give one that it has kept.
func (w *waiter) isHost(p *types.Param) node {
	if w.host[p] == nil {
		w.host[p] = w.newNode()
	}
	return w.host[p]
}

// instance notes what stands for type parameters in a use.
func (w *waiter) instance(params []*types.Param, args []types.Type) {
	if !w.hosts {
		return
	}
	for i, p := range params {
		from := w.isHost(p)
		for _, a := range arrows(args[i], true, true, nil) {
			w.follows(from, a.node)
		}
		for _, q := range paramsOf(args[i], nil) {
			w.follows(from, w.isHost(q))
		}
	}
}

// paramsOf adds the type parameters in a type to a list. In a type with nodes these do not count.
func paramsOf(ty types.Type, list []*types.Param) []*types.Param {
	con, isKnown := ty.(types.TCon)
	if !isKnown {
		return append(list, ty.(*types.Param))
	}
	args := con.Args
	if con.Sym == symbol.Fun {
		args = args[:2]
	}
	for _, arg := range args {
		list = paramsOf(arg, list)
	}
	return list
}

// impl notes that the functions of an impl can be called through a dictionary.
func (w *waiter) impl(impl *Impl) {
	of := impl.Decl.Scheme
	for _, s := range impl.Methods {
		f := w.funcs[s]
		slot, own := w.slots[w.methodOf(impl, s)], f.Params[len(of.Params):]
		args := []types.Type{w.marked(of.Ty)}
		for _, p := range own {
			args = append(args, p)
		}
		w.flow(f.Ty, types.Substitute(slot.Ty, slot.Params, args))
		for i, arg := range args {
			for _, p := range paramsOf(arg, nil) {
				w.follows(w.isHost(p), w.isHost(slot.Params[i]))
			}
		}
		if f.takes == 0 { // then it has no arrow that says so
			w.follows(f.waits, slot.waits)
		}
	}
}

func (w *waiter) methodOf(impl *Impl, s *symbol.Symbol) *symbol.Symbol {
	return impl.Decl.Methods[slices.Index(impl.Methods, s)].Sym
}

// ---------------------------------------------------------------------------
// Mentions of functions
// ---------------------------------------------------------------------------

// callee returns a use of a known function with nodes, and its type there.
func (w *waiter) callee(c Callee) (Callee, types.Type) {
	c.Types = each(c.Types, w.marked)
	if f, ok := w.funcs[c.Sym]; ok && c.Of == nil && f.of != nil {
		w.instance(f.Params, c.Types)
		return w.useOfVersions(c, f)
	}
	scheme, waits := w.defined(c)
	w.instance(scheme.Params, c.Types)
	return w.newUse(c, waits), types.Substitute(scheme.Ty, scheme.Params, c.Types)
}

// jump does the same for where a function jumps to, which is in the same version.
func (w *waiter) jump(c Callee) (Callee, types.Type) {
	c.Types = each(c.Types, w.marked)
	f := w.funcs[c.Sym]
	w.instance(f.Params, c.Types)
	return w.newUse(c, f.waits), types.Substitute(f.Ty, f.Params, c.Types)
}

func (w *waiter) newUse(c Callee, waits node) Callee {
	u := &use{sym: c.Sym, waits: waits}
	c.Sym = symbol.Copy(c.Sym)
	w.uses[c.Sym] = u
	return c
}

// defined returns the type that something has for the whole program, and the node that says whether a call of it waits.
func (w *waiter) defined(c Callee) (types.Scheme, node) {
	switch {
	case c.Of != nil && !isFromInt(c.Sym):
		slot := w.slots[c.Sym]
		return slot.Scheme, slot.waits
	case c.Sym.Kind == symbol.Constructor:
		return w.ctors[c.Sym], nil
	case c.Sym.Kind == symbol.Builtin:
		scheme := core.Builtins[c.Sym]
		scheme.Ty = w.marked(scheme.Ty)
		return scheme, nil
	case c.Sym.Kind == symbol.External:
		return w.external(c.Sym)
	}
	f, ok := w.funcs[c.Sym]
	if !ok {
		panic("no function: " + c.Sym.Qualified())
	}
	return f.Scheme, f.waits
}

// external returns the type that an external has for one use, see the first comment.
func (w *waiter) external(s *symbol.Symbol) (types.Scheme, node) {
	scheme := w.tree.SchemeOf(s)
	takes := arity(scheme.Ty)
	scheme.Ty = w.marked(scheme.Ty)
	var inside []arrow // all arrows but those between its own arguments
	var waits node
	rest := scheme.Ty
	for range takes {
		var param types.Type
		param, rest, waits = splitMarked(rest)
		inside = arrows(param, true, false, inside)
	}
	inside = arrows(rest, false, true, inside)
	if isTry(s) {
		w.follows(inside[0].node, waits)
		return scheme, waits
	}
	for _, a := range inside {
		w.set(a.node)
	}
	if waitsItself(s) {
		w.set(waits)
	}
	return scheme, waits
}

// useOfVersions returns a use of a function that can have two versions. It starts as one of the quiet version.
func (w *waiter) useOfVersions(c Callee, f waitingFunc) (Callee, types.Type) {
	// The use has nodes of its own, in the same order as those of the function
	quiet := arrows(f.Ty, false, true, nil)
	own := map[node]node{}
	for _, a := range quiet {
		own[a.node] = w.newNode()
	}
	ty := types.Map(f.Ty, func(leaf types.Type) types.Type {
		p := leaf.(*types.Param)
		if n := own[p]; n != nil {
			return n
		}
		if i := slices.Index(f.Params, p); i >= 0 {
			return c.Types[i]
		}
		return leaf
	})
	waits := own[f.waits]
	if waits == nil { // it has no parameters
		waits = w.newNode()
		w.follows(f.waits, waits)
	}
	made := w.newUse(c, waits)
	u := w.uses[made.Sym]
	needsWaiting := func() {
		if u.sym != c.Sym {
			return // already so
		}
		u.sym = w.waitingVersion(f.of, c.Sym)
		waiting := w.funcs[u.sym]
		if c.Params == 0 {
			w.follows(waiting.waits, waits)
		}
		for i, a := range arrows(waiting.Ty, false, true, nil) {
			here := own[quiet[i].node]
			w.follows(a.node, here)
			if a.isInput {
				w.follows(here, a.node)
			}
		}
	}
	for _, a := range quiet {
		w.follows(a.node, own[a.node]) // also for an input: a loop can give itself something that waits
		if a.isInput {
			w.whenever(own[a.node], needsWaiting)
		}
	}
	return made, ty
}

// whenever does something once a node is set.
func (w *waiter) whenever(n node, do func()) {
	if w.isSet[n] {
		w.todo = append(w.todo, do)
	} else {
		w.whenSet[n] = append(w.whenSet[n], do)
	}
}

// waitingVersion returns the symbol of a function in the waiting version of its group.
func (w *waiter) waitingVersion(v *versions, s *symbol.Symbol) *symbol.Symbol {
	if v.waiting == nil {
		v.waiting = copyOfGroup(v.quiet)
		for _, f := range v.waiting.Funcs {
			w.declareFunc(f, nil)
		}
		v.marked = w.group(v.waiting)
	}
	return v.waiting.Funcs[slices.IndexFunc(v.quiet.Funcs, func(f *Func) bool { return f.Sym == s })].Sym
}

// foundCallee returns a use with the answers.
func (w *waiter) foundCallee(c Callee) Callee {
	u := w.uses[c.Sym]
	c.Sym, c.Waits = u.sym, w.isSet[u.waits]
	c.Types = each(c.Types, w.found)
	return c
}

// ---------------------------------------------------------------------------
// Expressions
// ---------------------------------------------------------------------------

func (w *waiter) atoms(atoms []Atom) ([]Atom, []types.Type) {
	tys := make([]types.Type, len(atoms))
	i := -1
	return each(atoms, func(a Atom) Atom {
		i++
		a, tys[i] = w.atom(a)
		return a
	}), tys
}

func (w *waiter) atom(a Atom) (Atom, types.Type) {
	switch a := a.(type) {
	case AVar:
		scheme, ok := w.values[a.Sym]
		switch {
		case ok:
		case a.Sym.Kind == symbol.Constructor:
			scheme = w.ctors[a.Sym]
		case a.Sym.Kind == symbol.External:
			scheme, _ = w.external(a.Sym)
		default:
			panic("no value: " + a.Sym.Qualified())
		}
		a.Types = each(a.Types, w.marked)
		w.instance(scheme.Params, a.Types)
		a.Ty = types.Substitute(scheme.Ty, scheme.Params, a.Types)
		return a, a.Ty
	case AFunc:
		a.Callee, a.Ty = w.callee(a.Callee)
		return a, a.Ty
	}
	return a, TypeOf(a)
}

// call looks at the arguments of a known function, and returns the type of what comes out.
func (w *waiter) call(c Callee, args []Atom, callee func(Callee) (Callee, types.Type)) (Callee, []Atom, types.Type) {
	args, tys := w.atoms(args)
	c, ty := callee(c)
	for _, arg := range tys {
		var param types.Type
		param, ty, _ = splitMarked(ty)
		w.flow(arg, param)
	}
	return c, args, ty
}

// expr returns an expression with nodes, and its type.
func (w *waiter) expr(expr Expr) (Expr, types.Type) {
	switch e := expr.(type) {
	case EAtom:
		a, ty := w.atom(e.A)
		return EAtom{a}, ty
	case EComplex:
		c, ty := w.cexpr(e.C)
		return EComplex{c}, ty
	case ELet:
		bind, ty := w.cexpr(e.Bind)
		e.Scheme.Ty = ty
		w.values[e.Sym] = e.Scheme
		body, result := w.expr(e.Body)
		return ELet{Sym: e.Sym, Scheme: e.Scheme, Bind: bind, Body: body}, result
	case EFuncs:
		for _, g := range e.Groups {
			for _, f := range g.Funcs {
				w.declareFunc(f, nil)
			}
		}
		groups := each(e.Groups, w.group)
		body, ty := w.expr(e.Body)
		return EFuncs{Groups: groups, Body: body}, ty
	case ELetDict:
		body, ty := w.expr(e.Body)
		return ELetDict{DictDef: e.DictDef, Body: body}, ty
	case EJump:
		c, args, ty := w.call(e.Callee, e.Args, w.jump)
		w.follows(w.uses[c.Sym].waits, w.current)
		return EJump{Callee: c, Args: args, Ty: ty}, ty
	}
	panic(fmt.Sprintf("unknown expression %T", expr))
}

// cexpr does the same for a complex expression.
func (w *waiter) cexpr(expr CExpr) (CExpr, types.Type) {
	switch c := expr.(type) {
	case CAtom:
		a, ty := w.atom(c.A)
		return CAtom{a}, ty
	case CCall:
		c.Callee, c.Args, c.Ty = w.call(c.Callee, c.Args, w.callee)
		w.follows(w.uses[c.Sym].waits, w.current)
		return c, c.Ty
	case CPartial:
		c.Callee, c.Args, c.Ty = w.call(c.Callee, c.Args, w.callee)
		return c, c.Ty
	case CApp:
		var f, arg, param types.Type
		var waits node
		c.Func, f = w.atom(c.Func)
		c.Arg, arg = w.atom(c.Arg)
		param, c.Ty, waits = splitMarked(f)
		w.flow(arg, param)
		w.follows(waits, w.current)
		return c, c.Ty
	case CBinop:
		var left, right types.Type
		c.Left, left = w.atom(c.Left)
		c.Right, right = w.atom(c.Right)
		if c.Op == "Cons" {
			c.Ty = w.marked(c.Ty)
			w.flow(types.TList(left), c.Ty)
			w.flow(right, c.Ty)
		}
		return c, c.Ty
	case CIf:
		var then, or types.Type
		c.Ty = w.marked(c.Ty)
		c.Then, then = w.expr(c.Then)
		c.Else, or = w.expr(c.Else)
		w.flow(then, c.Ty)
		w.flow(or, c.Ty)
		return c, c.Ty
	case CMatch:
		var scrutinee types.Type
		c.Scrutinee, scrutinee = w.atom(c.Scrutinee)
		c.Ty = w.marked(c.Ty)
		c.Arms = each(c.Arms, func(arm MatchArm) MatchArm {
			pat := w.pattern(arm.Pat, scrutinee)
			body, ty := w.expr(arm.Body)
			w.flow(ty, c.Ty)
			return MatchArm{Pat: pat, Body: body}
		})
		return c, c.Ty
	case CLambda:
		c.Ty = w.marked(c.Ty)
		params, result := w.params(c.Params, c.Ty)
		outer := w.current
		_, w.current = resultAfter(c.Ty, len(c.Params))
		body, ty := w.expr(c.Body)
		w.flow(ty, result)
		w.current = outer
		return CLambda{Params: params, Body: body, Ty: c.Ty}, c.Ty
	case CRecord:
		con := w.marked(c.Ty).(types.TCon)
		c.Ty = con
		c.Fields = each(c.Fields, func(f FieldInit) FieldInit {
			value, ty := w.atom(f.Value)
			w.flow(ty, w.types[con.Sym].Field(f.Name, con.Args))
			return FieldInit{Name: f.Name, Value: value}
		})
		return c, c.Ty
	case CFieldAccess:
		var record types.Type
		c.Record, record = w.atom(c.Record)
		c.Ty = w.types[c.Type].Field(c.Field, record.(types.TCon).Args)
		return c, c.Ty
	case CRecordUpdate:
		c.Record, c.Ty = w.atom(c.Record)
		c.Updates = each(c.Updates, func(u FieldUpdate) FieldUpdate {
			at := c.Ty
			for i, field := range u.Path {
				at = w.types[u.Types[i]].Field(field, at.(types.TCon).Args)
			}
			value, ty := w.atom(u.Value)
			w.flow(ty, at)
			return FieldUpdate{Path: u.Path, Types: u.Types, Value: value}
		})
		return c, c.Ty
	case CList:
		items, tys := w.atoms(c.Items)
		c.Ty = w.marked(c.Ty)
		for _, ty := range tys {
			w.flow(types.TList(ty), c.Ty)
		}
		return CList{Items: items, Ty: c.Ty}, c.Ty
	case CTuple:
		items, tys := w.atoms(c.Items)
		c.Ty = types.TTuple(tys)
		return CTuple{Items: items, Ty: c.Ty}, c.Ty
	case CBlock:
		body, ty := w.expr(c.Body)
		return CBlock{body}, ty
	case CStringInterp:
		return c, types.TString
	case CUnaryMinus:
		return c, c.Ty
	case CAssert:
		return c, types.TUnit
	case CPosition:
		c.Value, _ = w.atom(c.Value)
		return c, types.TInt
	case CSameCtor:
		c.Left, _ = w.atom(c.Left)
		c.Right, _ = w.atom(c.Right)
		return c, types.TBool
	}
	panic(fmt.Sprintf("unknown expression %T", expr))
}

// pattern returns a pattern with the type of the values that it is for, and gives its variables theirs.
func (w *waiter) pattern(pat Pattern, ty types.Type) Pattern {
	con, _ := ty.(types.TCon)
	switch p := pat.(type) {
	case POr:
		return POr{Alts: each(p.Alts, func(alt Pattern) Pattern { return w.pattern(alt, ty) })}
	case PVar:
		p.Ty = ty
		w.values[p.Sym] = types.Scheme{Ty: ty}
		return p
	case PNil:
		return PNil{Ty: ty}
	case PCons:
		return PCons{Head: w.pattern(p.Head, con.Args[0]), Tail: w.pattern(p.Tail, ty), Ty: ty}
	case PTuple:
		i := -1
		return PTuple{Ty: ty, Pats: each(p.Pats, func(item Pattern) Pattern {
			i++
			return w.pattern(item, con.Args[i])
		})}
	case PCtor:
		of := w.types[con.Sym]
		ctor := of.Ctors[slices.IndexFunc(of.Ctors, func(c *core.Ctor) bool { return c.Sym == p.Sym })]
		i := -1
		return PCtor{Sym: p.Sym, Ty: ty, Args: each(p.Args, func(arg Pattern) Pattern {
			i++
			return w.pattern(arg, types.Substitute(ctor.Args[i], of.Params, con.Args))
		})}
	case PRecord:
		return PRecord{Type: p.Type, Ty: ty, Fields: each(p.Fields, func(f PRecordField) PRecordField {
			return PRecordField{Name: f.Name, Pat: w.pattern(f.Pat, w.types[p.Type].Field(f.Name, con.Args))}
		})}
	}
	return pat
}
