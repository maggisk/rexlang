package ir

import (
	"errors"
	"fmt"
	"slices"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// Verify checks that a program makes sense, according to what the package comment
// promises: types fit together, names are defined where they are used, every definition
// has the type that it has in the typed tree, functions get the dictionaries that their
// constraints ask for, in that order, every dictionary is made once and has the methods of
// the right impl, jumps stay in their loop and tail calls do not go in circles, constants
// come after what they need, no definition mentions something that it does not mention in
// the typed tree, and if Waiting has looked at the program, whatever may wait for a message says so. It does for the
// IR what core.Verify does for the typed tree, and finds what went wrong between the two. It
// returns the first problem of each definition.
//
// It does not compare what definitions do. The conformance suite finds it if they do
// something else, or in another order.
func Verify(p *Program) error {
	v := &verifier{
		Scope:     core.NewScope(p.Tree),
		program:   p,
		funcs:     map[*symbol.Symbol]*Func{},
		constants: map[*symbol.Symbol]int{},
		joined:    map[*symbol.Symbol]bool{},
		declared:  map[*symbol.Symbol]bool{},
		slots:     map[*symbol.Symbol]MethodSlot{},
		dicts:     map[*symbol.Symbol]*dictInfo{},
		impls:     map[*Impl]bool{},
		implOf:    map[*core.Impl]*Impl{},
		bindings:  map[*symbol.Symbol]*core.Binding{},
		bound:     map[*symbol.Symbol]bool{},
		proved:    map[proof]bool{},
		copied:    map[*types.Param]*types.Param{},
		tailCalls: map[*symbol.Symbol][]*symbol.Symbol{},
		around:    map[*symbol.Symbol]*symbol.Symbol{},
		types:     map[*symbol.Symbol]*core.Type{},
	}
	v.Module = len(p.Tree.Modules) // the modules are one program now
	for _, m := range p.Tree.Modules {
		local := func(e core.Expr) bool {
			if let, ok := e.(*core.Let); ok {
				v.binds(let.Group)
			}
			return true
		}
		for _, step := range m.Steps {
			if step.Group != nil {
				v.binds(step.Group)
			}
		}
		m.Each(func(body core.Expr) { core.Walk(body, local) })
	}
	v.declare()
	for _, d := range p.Decls { // what functions refer to
		switch d := d.(type) {
		case DTrait:
			v.check("trait "+d.Sym.Name, func() { v.trait(d) })
		case DImpl:
			v.check(d.Impl.name(), func() { v.impl(d.Impl) })
		case DDict:
			v.check(d.Sym.Name, func() {
				if v.made(d.DictDef).open {
					fail("it depends on something, and is made as if it did not")
				}
			})
		}
	}
	for _, d := range p.Decls {
		switch d := d.(type) {
		case DFuncs:
			v.check(d.Funcs[0].Sym.Qualified(), func() { v.group(&d.FuncGroup, nil) })
			for _, f := range d.Funcs {
				v.check(f.Sym.Qualified(), func() {
					b := v.binding(f.Sym)
					if f.Impl != nil {
						b = f.Impl.Decl.Methods[slices.Index(f.Impl.Methods, f.Sym)]
					}
					v.mentions(b.Body, func(r refs) { r.group(&FuncGroup{Funcs: []*Func{f}}) })
				})
			}
		case DConst:
			v.check(d.Sym.Qualified(), func() {
				v.like(v.bindings[d.Sym], d.Sym, d.Scheme, 0)
				if len(d.Scheme.Constraints) > 0 {
					fail("its value depends on the use")
				}
				v.waiting(d.Waits, func() { v.general(d.Scheme, func() types.Type { return v.expr(d.Body) }) })
				v.mentions(v.bindings[d.Sym].Body, func(r refs) { r.expr(d.Body) })
			})
		case DTest:
			v.check("test "+d.Name, func() {
				if d.Skip != "" && d.Body != (EAtom{AUnit{}}) {
					fail("it does not run, but has a body")
				}
				v.waiting(d.Waits, func() { v.expr(d.Body) })
			})
		}
	}
	v.order()
	v.circles()
	if p.Marked {
		v.fromHost()
	}
	if p.Start != nil || p.Tree.Start != nil && !p.Tests {
		v.check("start", func() {
			if p.Start == nil || p.Tree.Start == nil || p.Start.Sym != p.Tree.Start.Sym {
				fail("the program starts with something else than the main of the typed tree")
			}
			v.same("main", types.TFun(types.TList(types.TString), types.TInt), plain(v.callee(*p.Start)))
			if p.Start.Params != 1 {
				fail("main takes %d arguments", p.Start.Params)
			}
		})
	}
	return errors.Join(v.problems...)
}

func (impl *Impl) name() string {
	return fmt.Sprintf("impl %s %s", impl.Decl.Trait.Name, impl.Decl.Target)
}

// verifier stops at the first mistake in a definition, with a panic.
type verifier struct {
	*core.Scope
	program   *Program
	funcs     map[*symbol.Symbol]*Func // all that were seen, also local ones
	constants map[*symbol.Symbol]int   // by the number of the declaration
	joined    map[*symbol.Symbol]bool  // the functions that are parts of others
	declared  map[*symbol.Symbol]bool  // externals, types and constructors of the program
	slots     map[*symbol.Symbol]MethodSlot
	dicts     map[*symbol.Symbol]*dictInfo // that exist here
	impls     map[*Impl]bool
	implOf    map[*core.Impl]*Impl             // those that have a function in the program
	bindings  map[*symbol.Symbol]*core.Binding // all that the typed tree has, also local ones
	bound     map[*symbol.Symbol]bool          // local variables that had a value already
	inScope   []*symbol.Symbol                 // local variables that have one here
	dictsHere []*symbol.Symbol                 // the same for dictionaries
	proved    map[proof]bool
	copied    map[*types.Param]*types.Param // what stands for those of the typed tree in a copy
	in        *Func                         // the innermost function. It is nil in a lambda
	loop      *loopInfo                     // that this is at the end of, or nil
	// The functions that are called at the end of each function, and not by a jump
	tailCalls map[*symbol.Symbol][]*symbol.Symbol
	callers   []*symbol.Symbol                  // the keys of this, in order
	around    map[*symbol.Symbol]*symbol.Symbol // the function at the end of which a local one is defined
	types     map[*symbol.Symbol]*core.Type     // the declared types of the program
	mayWait   bool                              // the code that is being checked may wait for a message
	waits     bool                              // and something in it does
	instances []instance
	problems  []error
}

// instance is a use of a definition: what stands for its type parameters there.
type instance struct {
	of     string
	params []*types.Param
	args   []types.Type
}

// dictInfo is what is known about a dictionary: what it was made of, or the constraint that
// it was passed for.
type dictInfo struct {
	def   *DictDef
	given types.Constraint
	open  bool  // it depends on one that was passed
	of    *Func // the function that makes it or gets it, or nil
	fixed bool  // it is the same in all rounds of that function
}

// loopInfo is what is known about the group of functions that is being checked. One without
// functions stands for a function that nothing can jump to.
type loopInfo struct {
	*FuncGroup
	of    *symbol.Symbol // the function that is being checked, or the one that it is joined to
	outer *loopInfo      // of the function that this one is joined to
	// from is the function of the group that is being checked. It is nil for the code that
	// comes before them: the body of the EFuncs that they are in
	from    *symbol.Symbol
	jumps   map[*symbol.Symbol][]*symbol.Symbol // where each of them jumps to, and that code
	changed map[*symbol.Symbol]bool             // parameters for which some of them jumps with another value
}

// unreached returns a function that the code before the group does not lead to, if there is
// one.
func (l *loopInfo) unreached() *Func {
	reached := map[*symbol.Symbol]bool{}
	for queue := l.jumps[nil]; len(queue) > 0; {
		s := queue[0]
		if queue = queue[1:]; !reached[s] {
			reached[s] = true
			queue = append(queue, l.jumps[s]...)
		}
	}
	for _, f := range l.Funcs {
		if !reached[f.Sym] {
			return f
		}
	}
	return nil
}

// find returns the function that a jump goes to, and the loop that has it.
func (l *loopInfo) find(s *symbol.Symbol) (*loopInfo, *Func) {
	for ; l != nil; l = l.outer {
		for _, f := range l.Funcs {
			if f.Sym == s {
				return l, f
			}
		}
	}
	return nil, nil
}

// proof says that a dictionary was found to fit a type. Types are told apart by where their
// arguments are in memory.
type proof struct {
	dict, of *symbol.Symbol
	args     *types.Type
}

func (v *verifier) binds(g *core.Group) {
	for _, b := range g.Bindings {
		v.bindings[b.Sym] = b
	}
}

// binding returns what the typed tree has for a definition, also for a copy of one.
func (v *verifier) binding(s *symbol.Symbol) *core.Binding { return v.bindings[s.Original()] }

type mistake struct{ error }

func fail(format string, args ...any) { panic(mistake{fmt.Errorf(format, args...)}) }

func (v *verifier) must(err error) {
	if err != nil {
		panic(mistake{err})
	}
}

// check looks at one declaration.
func (v *verifier) check(name string, what func()) {
	v.in, v.loop, v.mayWait, v.waits = nil, nil, false, false // a mistake in another one left them as they were
	defer func() {
		if r := recover(); r != nil {
			problem, ok := r.(mistake)
			if !ok {
				problem = mistake{fmt.Errorf("%v", r)}
			}
			v.problems = append(v.problems, fmt.Errorf("IR of %s: %w", name, problem.error))
		}
	}()
	what()
}

func (v *verifier) same(what string, want, got types.Type) { v.compare(what, want, got, core.Equal) }

// fits requires that a value of one type can go where another one is asked for: they are the same, but a
// function that never waits also is one that may wait.
func (v *verifier) fits(what string, want, got types.Type) { v.compare(what, want, got, fits) }

func (v *verifier) compare(what string, want, got types.Type, isRight func(want, got types.Type) bool) {
	if got == nil {
		fail("%s has no type", what)
	}
	if !isRight(want, got) {
		s := types.Printer{}.Types(want, got)
		fail("%s should be %s, but is %s", what, s[0], s[1])
	}
}

func fits(want, got types.Type) bool {
	a, ok := want.(types.TCon)
	b, isCon := got.(types.TCon)
	switch {
	case !ok || !isCon || len(a.Args) != len(b.Args):
	case isFunction(a.Sym) && isFunction(b.Sym):
		return (a.Sym == b.Sym || a.Sym == symbol.WaitingFun) && fits(b.Args[0], a.Args[0]) && fits(a.Args[1], b.Args[1])
	case a.Sym == b.Sym && (a.Sym == symbol.List || a.Sym == symbol.Tuple):
		return slices.EqualFunc(a.Args, b.Args, fits)
	}
	return core.Equal(want, got)
}

func isFunction(s *symbol.Symbol) bool { return s == symbol.Fun || s == symbol.WaitingFun }

// plain returns a type as the typed tree has it, which does not say what may wait.
func plain(ty types.Type) types.Type {
	con, ok := ty.(types.TCon)
	if !ok {
		return ty
	}
	if con.Sym == symbol.WaitingFun {
		con.Sym = symbol.Fun
	}
	return types.TCon{Sym: con.Sym, Args: each(con.Args, plain)}
}

func plainScheme(s types.Scheme) types.Scheme {
	s.Ty = plain(s.Ty)
	return s
}

// waiting checks code of its own, such as the body of a function. may says whether it may wait for a message. If
// so, something in it has to.
func (v *verifier) waiting(may bool, what func()) {
	outerMay, outerWaits := v.mayWait, v.waits
	v.mayWait, v.waits = may, false
	what()
	if may && !v.waits {
		fail("it is said to wait for a message, but never does")
	}
	v.mayWait, v.waits = outerMay, outerWaits
}

// runs notes that the code runs something, and whether that may wait.
func (v *verifier) runs(what string, waits bool) {
	if waits && !v.mayWait {
		fail("%s may wait for a message, but not what it is in", what)
	}
	v.waits = v.waits || waits
}

// arrows requires that the arrows of a function that takes some arguments at once say the same as waits: only the
// last of them can wait.
func (v *verifier) arrows(name string, ty types.Type, args int, waits bool) {
	if waits && !v.program.Marked {
		fail("%s waits for a message, but nobody has looked for what does", name)
	}
	for i := range args {
		con, _ := ty.(types.TCon)
		_, result, ok := types.SplitFun(ty)
		if !ok {
			fail("%s takes %d arguments", name, args)
		}
		if ty = result; (con.Sym == symbol.WaitingFun) != (waits && i == args-1) {
			fail("arrow %d in the type of %s is wrong about whether it waits", i+1, name)
		}
	}
}

// typeOf returns a declared type, or nil.
func (v *verifier) typeOf(s *symbol.Symbol) *core.Type {
	if t := v.types[s]; t != nil {
		return t
	}
	return v.Type(s)
}

// constructor returns the type of a constructor as a function. It belongs to the program.
func (v *verifier) constructor(s *symbol.Symbol) types.Scheme {
	result, err := v.Lookup(s)
	v.must(err)
	ty := result.Ty
	for _, rest, ok := types.SplitFun(ty); ok; _, rest, ok = types.SplitFun(ty) {
		ty = rest
	}
	for _, c := range v.typeOf(ty.(types.TCon).Sym).Ctors {
		if c.Sym == s {
			for _, arg := range slices.Backward(c.Args) {
				ty = types.TFun(arg, ty)
			}
		}
	}
	return types.Scheme{Params: result.Params, Ty: ty}
}

// external returns the type of an external in a program in which it is known what waits. See the
// first comment of waiting.go.
func (v *verifier) external(s *symbol.Symbol, scheme types.Scheme, waits bool) types.Scheme {
	if !v.program.Marked || isTry(s) && !waits {
		return scheme
	}
	var any func(ty types.Type) types.Type // a function that the host gets or gives can be one that waits
	any = func(ty types.Type) types.Type {
		con, ok := ty.(types.TCon)
		if !ok {
			return ty
		}
		if con.Sym == symbol.Fun {
			con.Sym = symbol.WaitingFun
		}
		return types.TCon{Sym: con.Sym, Args: each(con.Args, any)}
	}
	var own func(ty types.Type) types.Type // the arrows between the arguments of the external
	own = func(ty types.Type) types.Type {
		param, result, ok := types.SplitFun(ty)
		if !ok {
			return any(ty)
		}
		arrow := symbol.Fun
		if arity(result) == 0 && waits {
			arrow = symbol.WaitingFun
		}
		return types.TCon{Sym: arrow, Args: []types.Type{any(param), own(result)}}
	}
	scheme.Ty = own(scheme.Ty)
	return scheme
}

// fromHost requires that what a companion file can have kept is taken for something that may wait, see the first comment of
// waiting.go: the functions in the types that such a file can give to the program, and those in what stands for a type
// parameter of one of its externals, also through other definitions.
func (v *verifier) fromHost() {
	kept, seen := map[*types.Param]bool{}, map[given]bool{}
	for _, d := range v.program.Decls {
		if d, ok := d.(DExternal); ok && isCompanion(d.Sym) {
			for _, p := range d.Scheme.Params {
				kept[p] = true
			}
			v.check(d.Sym.Qualified(), func() { v.gives(d.Scheme.Ty, true, seen) })
		}
	}
	for before := -1; before < len(kept); { // until nothing is added
		before = len(kept)
		for _, use := range v.instances {
			for i, p := range use.params {
				if kept[p] {
					for _, q := range paramsOf(use.args[i], nil) {
						kept[q] = true
					}
				}
			}
		}
	}
	for _, use := range v.instances {
		for i, p := range use.params {
			if kept[p] && !waitsWhere(use.args[i], true, true) {
				v.check(use.of, func() {
					fail("a companion file can have kept a function that waits, but this is taken for one that does not: %s", types.TypeToString(use.args[i]))
				})
			}
		}
	}
}

// gives looks at what a companion file gives to the program, and at what it gets if toProgram is false, because it can give something
// to a function in there.
func (v *verifier) gives(ty types.Type, toProgram bool, seen map[given]bool) {
	con, isKnown := ty.(types.TCon)
	switch {
	case !isKnown:
		return
	case isFunction(con.Sym):
		v.gives(con.Args[0], !toProgram, seen)
		v.gives(con.Args[1], toProgram, seen)
		return
	}
	for _, arg := range con.Args {
		v.gives(arg, toProgram, seen)
		if con.Sym != symbol.List && con.Sym != symbol.Tuple {
			v.gives(arg, !toProgram, seen)
		}
	}
	declared, key := v.types[con.Sym], given{con.Sym, toProgram}
	if declared == nil || seen[key] {
		return
	}
	seen[key] = true
	for _, c := range declared.Ctors {
		for _, field := range c.Args {
			if !waitsWhere(field, toProgram, !toProgram) {
				fail("a companion file can put a function that waits into %s, which says that it does not", c.Sym.Name)
			}
			v.gives(field, toProgram, seen)
		}
	}
}

// waitsWhere reports whether all functions in a type are ones that may wait: those that a value of it gives, those
// that it gets, or both.
func waitsWhere(ty types.Type, gives, gets bool) bool {
	con, ok := ty.(types.TCon)
	switch {
	case !ok:
		return true
	case isFunction(con.Sym):
		return (con.Sym == symbol.WaitingFun || !gives) && waitsWhere(con.Args[0], gets, gives) && waitsWhere(con.Args[1], gives, gets)
	case con.Sym != symbol.List && con.Sym != symbol.Tuple:
		gives, gets = true, true
	}
	return !slices.ContainsFunc(con.Args, func(arg types.Type) bool { return !waitsWhere(arg, gives, gets) })
}

// ---------------------------------------------------------------------------
// Declarations
// ---------------------------------------------------------------------------

// declare notes what the program has, and that it stands in the right order.
func (v *verifier) declare() {
	last := 0
	for i, d := range v.program.Decls {
		define := func(s *symbol.Symbol) {
			v.check(s.Qualified(), func() {
				_, isConstant := v.constants[s]
				if v.funcs[s] != nil || isConstant || v.declared[s] {
					fail("it is defined twice")
				}
			})
		}
		kind := 0
		switch d := d.(type) {
		case DType:
			define(d.Sym)
			v.declared[d.Sym] = true
			v.types[d.Sym] = d.Decl
			if !sameDeclaration(v.Type(d.Sym), d.Decl) {
				v.problems = append(v.problems, fmt.Errorf("IR of %s: the typed tree declares it in another way", d.Sym.Qualified()))
			}
			for _, c := range d.Decl.Ctors {
				define(c.Sym)
				v.declared[c.Sym] = true
			}
		case DExternal:
			define(d.Sym)
			v.declared[d.Sym] = true
		case DTrait:
			kind = 1
			for _, m := range d.Methods {
				v.slots[m.Sym] = m
			}
		case DImpl:
			kind = 2
			if v.impls[d.Impl] {
				v.check(d.Impl.name(), func() { fail("it is there twice") })
			}
			v.impls[d.Impl] = true
		case DFuncs:
			kind = 3
			for _, f := range d.Funcs {
				define(f.Sym)
				v.funcs[f.Sym] = f
				if f.Impl != nil {
					v.implOf[f.Impl.Decl] = f.Impl
				}
			}
		case DDict:
			kind = 4
		case DConst:
			kind = 5
			if d.Sym.Name != "_" {
				define(d.Sym)
				v.constants[d.Sym] = i
			}
		case DTest:
			kind = 6
		}
		if kind < last {
			v.problems = append(v.problems, fmt.Errorf("IR: a %T comes too late", d))
		}
		last = kind
	}
}

// sameDeclaration reports whether a type is declared as in the typed tree, but for what may wait.
func sameDeclaration(tree, t *core.Type) bool {
	return tree == t || tree != nil && tree.Sym == t.Sym && slices.Equal(tree.Params, t.Params) && tree.Record == t.Record &&
		slices.EqualFunc(tree.Ctors, t.Ctors, func(a, b *core.Ctor) bool {
			return a.Sym == b.Sym && slices.Equal(a.Fields, b.Fields) && slices.EqualFunc(a.Args, b.Args, func(a, b types.Type) bool { return core.Equal(a, plain(b)) })
		})
}

func (v *verifier) trait(d DTrait) {
	t, err := v.Trait(d.Sym)
	v.must(err)
	if len(d.Methods) != len(t.Methods) {
		fail("it has %d methods instead of %d", len(d.Methods), len(t.Methods))
	}
	for i, m := range d.Methods {
		if want := t.Methods[i]; m.Sym != want.Sym || !sameScheme(plainScheme(m.Scheme), want.Scheme) {
			fail("%s stands where %s should be", m.Sym.Name, want.Sym.Name)
		}
		if m.Params < 0 || m.Params > arity(m.Scheme.Ty) {
			fail("%s takes %d arguments", m.Sym.Name, m.Params)
		}
		v.arrows(m.Sym.Name, m.Scheme.Ty, m.Params, m.Waits)
		if m.Waits && !slices.ContainsFunc(v.program.Decls, func(d Decl) bool {
			impl, ok := d.(DImpl)
			return ok && impl.Decl.Trait == t.Sym && len(impl.Methods) > i && v.funcs[impl.Methods[i]] != nil && v.funcs[impl.Methods[i]].Waits
		}) {
			fail("%s is said to wait for a message, but no impl does", m.Sym.Name)
		}
		for _, c := range m.Scheme.Constraints[1:] {
			if !v.hasTrait(c.Trait) {
				fail("%s takes a dictionary of %s, which the program does not have", m.Sym.Name, c.Trait.Name)
			}
		}
	}
}

func (v *verifier) hasTrait(trait *symbol.Symbol) bool {
	return trait == symbol.Num || slices.ContainsFunc(v.program.Decls, func(d Decl) bool { t, ok := d.(DTrait); return ok && t.Sym == trait })
}

// impl checks that the functions of an impl are those for the methods of its trait.
func (v *verifier) impl(impl *Impl) {
	if v.Impl(impl.Decl.Trait, impl.Decl.Target) != impl.Decl {
		fail("the typed tree has another one")
	}
	if len(impl.Methods) != len(impl.Decl.Methods) {
		fail("it has %d methods instead of %d", len(impl.Methods), len(impl.Decl.Methods))
	}
	for i, s := range impl.Methods {
		f, method := v.funcs[s], impl.Decl.Methods[i].Sym
		if f == nil || f.Impl != impl || f.Method != method {
			fail("%s is not its %s", s.Name, method.Name)
		}
		if slot := v.slots[method]; len(f.Params) < slot.Params {
			fail("%s takes %d arguments, and in dictionaries %d", method.Name, len(f.Params), slot.Params)
		}
		v.inDictionary(impl, f)
	}
}

// inDictionary requires that the function of an impl fits what its dictionary says about whether it waits.
func (v *verifier) inDictionary(impl *Impl, f *Func) {
	of, slot := impl.Decl.Scheme, v.slots[f.Method]
	args := []types.Type{of.Ty}
	for i, p := range f.Scheme.Params {
		if i >= len(of.Params) {
			args = append(args, p)
		}
	}
	if len(args) != len(slot.Scheme.Params) {
		fail("%s has %d type parameters of its own", f.Method.Name, len(args)-1)
	}
	for i, arg := range args {
		for _, p := range paramsOf(arg, nil) { // what the impl gives for it can be what the dictionary gives
			v.instances = append(v.instances, instance{impl.name(), []*types.Param{p}, []types.Type{slot.Scheme.Params[i]}})
		}
	}
	v.fits(f.Method.Name+" in a dictionary", types.Substitute(slot.Scheme.Ty, slot.Scheme.Params, args), f.Scheme.Ty)
	if f.Waits && len(f.Params) == 0 && !slot.Waits {
		fail("%s waits for a message, which its dictionary does not say", f.Method.Name)
	}
}

func sameScheme(a, b types.Scheme) bool {
	return slices.Equal(a.Params, b.Params) && slices.Equal(a.Constraints, b.Constraints) && core.Equal(a.Ty, b.Ty)
}

// like requires that a definition has the type of one in the typed tree, and as many
// parameters as it was written with. One that is evaluated for each use, and any method of an
// impl, also has those that its value lacks.
func (v *verifier) like(b *core.Binding, s *symbol.Symbol, scheme types.Scheme, params int) {
	if b == nil {
		fail("the typed tree has no %s", s.Name)
	}
	original := b.Scheme
	if s.CopyOf != nil {
		original = v.inCopy(original, scheme.Params)
	}
	if !sameScheme(plainScheme(scheme), original) {
		fail("the type of %s, or the order of its type parameters and constraints, is not that of the typed tree", s.Name)
	}
	want, body := 0, b.Body
	for lambda, ok := body.(*core.Lambda); ok; lambda, ok = body.(*core.Lambda) {
		want, body = want+1, lambda.Body
	}
	if b.PerUse || b.Sym.Kind == symbol.Method {
		want += min(v.lacks(body), arity(body.Type()))
	}
	if params != want {
		fail("%s has %d parameters, and should have %d", s.Name, params, want)
	}
}

// inCopy returns the type that a definition of the typed tree has in a copy. This has type
// parameters of its own, and so does everything in it.
func (v *verifier) inCopy(s types.Scheme, params []*types.Param) types.Scheme {
	if len(s.Params) != len(params) {
		fail("a copy has %d type parameters instead of %d", len(params), len(s.Params))
	}
	for i, p := range s.Params {
		v.copied[p] = params[i]
	}
	replace := func(leaf types.Type) types.Type {
		if p, ok := leaf.(*types.Param); ok && v.copied[p] != nil {
			return v.copied[p]
		}
		return leaf
	}
	constraints := slices.Clone(s.Constraints)
	for i, c := range constraints {
		constraints[i].Param = replace(c.Param).(*types.Param)
	}
	return types.Scheme{Params: params, Constraints: constraints, Ty: types.Map(s.Ty, replace)}
}

// lacks returns how many arguments an expression still needs before anything happens. It is
// more than 0 for a known function that has some of its arguments, or none. These have to be
// there already: literals, or names of which the value is known. A constant that is worked out
// for each use is not.
func (v *verifier) lacks(expr core.Expr) int {
	switch e := expr.(type) {
	case *core.App:
		switch arg := e.Arg.(type) {
		case *core.Int, *core.Float, *core.String, *core.Bool, *core.Unit:
		case *core.Var:
			if n, isFunction := v.takes(arg); isFunction && n == 0 {
				return 0
			}
		default:
			return 0
		}
		return max(0, v.lacks(e.Func)-1)
	case *core.Var:
		n, _ := v.takes(e)
		return n
	}
	return 0
}

// takes returns how many arguments something takes that the typed tree mentions, and whether
// it is a function of the program or a value.
func (v *verifier) takes(e *core.Var) (int, bool) {
	sym := e.Sym
	if sym.Kind == symbol.Method {
		by, ok := e.Evidence[0].(*core.ByImpl)
		if !ok {
			return v.slots[sym].Params, true
		}
		impl := v.implOf[by.Impl]
		if impl == nil {
			fail("the program has no impl for %s", sym.Name)
		}
		sym = impl.Methods[methodIndex(by.Impl, sym)]
	}
	if f := v.funcs[sym]; f != nil {
		return len(f.Params), true
	}
	switch {
	case isFromInt(sym):
		return 1, true
	case sym.Kind == symbol.Builtin, sym.Kind == symbol.External, sym.Kind == symbol.Constructor:
		scheme, err := v.Lookup(sym)
		v.must(err)
		n := arity(scheme.Ty)
		return n, n > 0
	}
	return 0, false
}

// mentions requires that a definition only uses what it uses in the typed tree: definitions,
// externals, constructors, and methods, whether it is known which impl they are from or not.
func (v *verifier) mentions(tree core.Expr, inIR func(refs)) {
	known := map[*symbol.Symbol]bool{}
	methods := func(evidence core.Evidence) { // an operator or a part of a string uses it
		if trait, _ := v.Trait(core.TraitOf(evidence)); trait != nil {
			known[trait.Methods[0].Sym] = true
		}
	}
	core.Walk(tree, func(e core.Expr) bool {
		switch e := e.(type) {
		case *core.Var:
			known[e.Sym] = true
		case *core.Interp:
			for _, show := range e.Shows {
				if show != nil {
					methods(show)
				}
			}
		case *core.Assert:
			if e.Show != nil {
				methods(e.Show)
			}
		case *core.Binary:
			if e.Evidence != nil && !core.ComparesDirectly(e.Op, e.Left.Type()) {
				methods(e.Evidence)
				known[symbol.Not] = known[symbol.Not] || e.Op == "Neq"
			}
		}
		return true
	})
	mentioned := func(s *symbol.Symbol) {
		if f := v.funcs[s]; f != nil && f.Impl != nil {
			s = f.Method
		}
		s = s.Original()
		if s.Kind != symbol.Local && s.Kind != symbol.Dictionary && !known[s] {
			fail("it mentions %s, which it does not in the typed tree", s.Name)
		}
	}
	inIR(refs{name: mentioned, call: mentioned, jump: mentioned, made: func(DictDef) {}})
}

// group checks functions that can jump to each other. outer is the loop of the function that
// they are joined to, or nil.
func (v *verifier) group(g *FuncGroup, outer *loopInfo) *loopInfo {
	if g.Joined != (outer != nil) {
		fail("%s is joined to something that is no function", g.Funcs[0].Sym.Name)
	}
	loop := &loopInfo{FuncGroup: g, outer: outer, jumps: map[*symbol.Symbol][]*symbol.Symbol{}, changed: map[*symbol.Symbol]bool{}}
	for _, f := range g.Funcs {
		if loop.of, loop.from = f.Sym, f.Sym; g.Joined {
			loop.of = outer.of
		}
		v.function(f, loop)
	}
	loop.from = nil
	if jump := len(loop.jumps) > 0; g.Loop != jump || len(g.Funcs) > 1 && !g.Loop && !g.Joined {
		fail("Loop is %v for %d functions, and that they jump to each other %v", g.Loop, len(g.Funcs), jump)
	}
	for _, f := range g.Funcs {
		if !g.Joined && f.Waits != g.Funcs[0].Waits {
			fail("%s waits for a message: %v, but not %s, which shares its loop", f.Sym.Name, f.Waits, g.Funcs[0].Sym.Name)
		}
		fixed := func(s *symbol.Symbol, is bool) {
			if is != (g.Loop && len(g.Funcs) == 1 && !loop.changed[s]) {
				fail("Fixed is %v for %s", is, s.Name)
			}
		}
		for _, d := range f.Dicts {
			fixed(d.Sym, d.Fixed)
		}
		for _, p := range f.Params {
			fixed(p.Sym, p.Fixed)
		}
	}
	return loop
}

func (v *verifier) function(f *Func, loop *loopInfo) {
	if f.Impl != nil {
		i := slices.Index(f.Impl.Methods, f.Sym)
		if i < 0 {
			fail("the impl does not have it")
		}
		of, b := f.Impl.Decl.Scheme, f.Impl.Decl.Methods[i]
		if len(f.Scheme.Params) != len(of.Params)+len(b.Scheme.Params) || len(f.Scheme.Constraints) != len(of.Constraints)+len(b.Scheme.Constraints) ||
			!slices.Equal(f.Scheme.Params[:len(of.Params)], of.Params) || !slices.Equal(f.Scheme.Constraints[:len(of.Constraints)], of.Constraints) {
			fail("it does not start with the type parameters and constraints of the impl")
		}
		own := types.Scheme{Params: f.Scheme.Params[len(of.Params):], Constraints: f.Scheme.Constraints[len(of.Constraints):], Ty: f.Scheme.Ty}
		v.like(b, f.Sym, own, len(f.Params))
		if i == 0 { // the methods share them
			v.must(v.Own(of.Params))
		}
		v.must(v.Own(b.Scheme.Params))
	} else {
		v.like(v.binding(f.Sym), f.Sym, f.Scheme, len(f.Params))
		v.must(v.Own(f.Scheme.Params))
	}
	if len(f.Dicts) != len(f.Scheme.Constraints) {
		fail("%s gets %d dictionaries for %d constraints", f.Sym.Name, len(f.Dicts), len(f.Scheme.Constraints))
	}
	defer v.Enter(f.Scheme.Params, f.Scheme.Constraints)()
	defer v.scope()()
	for i, d := range f.Dicts {
		if d.Constraint != f.Scheme.Constraints[i] {
			fail("%s gets its dictionaries in another order than its constraints", f.Sym.Name)
		}
		v.dict(d.Sym, &dictInfo{given: d.Constraint, open: true, of: f, fixed: d.Fixed})
	}
	v.must(v.Valid(plain(f.Scheme.Ty)))
	v.arrows(f.Sym.Name, f.Scheme.Ty, len(f.Params), f.Waits)
	if len(f.Entry) > 0 && (!loop.Loop || len(loop.Funcs) > 1) {
		fail("%s has no loop of its own, but makes dictionaries before it", f.Sym.Name)
	}
	outer, outerLoop := v.in, v.loop
	v.in, v.loop = f, loop
	for _, d := range f.Entry {
		v.made(d)
		if !v.dicts[d.Sym].fixed {
			fail("%s is made once, but depends on what a jump changes", d.Sym.Name)
		}
	}
	v.params(f.Params, f.Scheme.Ty, func(result types.Type) {
		v.waiting(f.Waits, func() { v.fits("the result of "+f.Sym.Name, result, v.expr(f.Body)) })
	})
	v.in, v.loop = outer, outerLoop
}

// params gives the parameters of a function their types. inside gets the type of the result.
func (v *verifier) params(params []Param, ty types.Type, inside func(result types.Type)) {
	for _, p := range params {
		param, result, ok := types.SplitFun(ty)
		if !ok {
			fail("a function of type %s has %d parameters", types.TypeToString(ty), len(params))
		}
		v.same("the parameter "+p.Sym.Name, param, p.Ty)
		v.bind(p.Sym, types.Scheme{Ty: param})
		ty = result
	}
	inside(ty)
}

// general checks a value with a type that can have parameters. body returns its type.
func (v *verifier) general(s types.Scheme, body func() types.Type) {
	v.must(v.Own(s.Params))
	defer v.Enter(s.Params, nil)()
	defer v.scope()()
	v.must(v.Valid(plain(s.Ty)))
	v.fits("the definition", s.Ty, v.notAtEnd(body))
}

// notAtEnd checks something that is not at the end of a function, so that it cannot jump.
func (v *verifier) notAtEnd(what func() types.Type) types.Type {
	defer func(outer *loopInfo) { v.loop = outer }(v.loop)
	v.loop = nil
	return what()
}

// ---------------------------------------------------------------------------
// Names and dictionaries
// ---------------------------------------------------------------------------

// bind gives a variable its type.
func (v *verifier) bind(s *symbol.Symbol, scheme types.Scheme) {
	if s.Kind != symbol.Local {
		fail("%s is no local name", s.Name)
	}
	if v.bound[s] && s.Name != "_" {
		fail("%s is bound twice", s.Name)
	}
	v.bound[s] = true
	v.Locals[s] = scheme
	v.inScope = append(v.inScope, s)
}

func (v *verifier) dict(s *symbol.Symbol, info *dictInfo) {
	if s.Kind != symbol.Dictionary {
		fail("%s is no dictionary", s.Name)
	}
	if v.dicts[s] != nil {
		fail("the dictionary %s is there twice", s.Name)
	}
	v.dicts[s] = info
	v.dictsHere = append(v.dictsHere, s)
}

// made checks how a dictionary is made, and where: if it depends on something, then in the
// function that gets this. From then on it exists.
func (v *verifier) made(d DictDef) *dictInfo {
	info := &dictInfo{def: &d, of: v.in, fixed: true}
	belongs := false
	switch {
	case d.Impl == nil:
		if len(d.Needs) > 0 || !(d.Trait == symbol.Num && (d.Type == symbol.Int || d.Type == symbol.Float) || d.Trait != symbol.Num && d.Type == symbol.Never) {
			fail("%s is made without an impl", d.Sym.Name)
		}
	case d.Impl.Decl.Trait != d.Trait:
		fail("%s is made of an impl of %s", d.Sym.Name, d.Impl.Decl.Trait.Name)
	case !v.impls[d.Impl]:
		fail("the program has no %s, which %s is made of", d.Impl.name(), d.Sym.Name)
	case len(d.Needs) != len(d.Impl.Decl.Scheme.Constraints):
		fail("%s gets %d dictionaries for %d constraints", d.Sym.Name, len(d.Needs), len(d.Impl.Decl.Scheme.Constraints))
	}
	if d.Trait != symbol.Num && !v.hasTrait(d.Trait) {
		fail("the program does not have the trait %s, which %s is for", d.Trait.Name, d.Sym.Name)
	}
	for i, need := range d.Needs {
		n := v.dicts[need]
		if n == nil {
			fail("%s needs %s, which does not exist there", d.Sym.Name, need.Name)
		}
		if c := d.Impl.Decl.Scheme.Constraints[i]; n.trait() != c.Trait {
			fail("%s needs a dictionary of %s, and gets %s", d.Sym.Name, c.Trait.Name, need.Name)
		}
		info.open = info.open || n.open
		belongs = belongs || n.open && n.of == v.in
		info.fixed = info.fixed && (n.fixed || n.of != v.in)
	}
	if info.open && !belongs {
		fail("%s is made in a function that gets nothing of what it depends on", d.Sym.Name)
	}
	for s, other := range v.dicts {
		if def := other.def; def != nil && def.Impl == d.Impl && def.Trait == d.Trait && def.Type == d.Type && slices.Equal(def.Needs, d.Needs) {
			fail("%s is the same as %s, which exists already", d.Sym.Name, s.Name)
		}
	}
	v.dict(d.Sym, info)
	return info
}

func (d *dictInfo) trait() *symbol.Symbol {
	if d.def != nil {
		return d.def.Trait
	}
	return d.given.Trait
}

// proves requires that a dictionary is the one of a trait for a type.
func (v *verifier) proves(dict, trait *symbol.Symbol, ty types.Type) {
	if v.program.Marked {
		ty = plain(ty)
	}
	d := v.dicts[dict]
	if d == nil {
		fail("the dictionary %s does not exist here", dict.Name)
	}
	claim := func(format string, args ...any) {
		fail("the dictionary for %s (%s): %s", trait.Name, types.TypeToString(ty), fmt.Sprintf(format, args...))
	}
	if d.trait() != trait {
		claim("%s is one of %s", dict.Name, d.trait().Name)
	}
	if d.def == nil {
		if ty != types.Type(d.given.Param) {
			claim("this is the one for a certain type parameter")
		}
		return
	}
	con, _ := ty.(types.TCon)
	if d.def.Impl == nil {
		if con.Sym != d.def.Type {
			claim("this is the one for %s", d.def.Type.Name)
		}
		if t, err := v.Trait(trait); trait != symbol.Num && (err != nil || !t.TakesValue()) {
			claim("a method of the trait can run without a value of the type")
		}
		return
	}
	impl := d.def.Impl.Decl
	if con.Target() != impl.Target {
		claim("this is the one for %s", impl.Target)
	}
	if len(con.Args) == 0 {
		return
	}
	known := proof{dict: dict, of: con.Sym, args: &con.Args[0]}
	if v.proved[known] {
		return
	}
	for i, c := range impl.Scheme.Constraints {
		v.proves(d.def.Needs[i], c.Trait, con.Args[slices.Index(impl.Scheme.Params, c.Param)])
	}
	v.proved[known] = true
}

// scope returns a function that ends the scope of what is bound until then.
func (v *verifier) scope() (leave func()) {
	mark, dicts := len(v.inScope), len(v.dictsHere)
	return func() {
		for _, s := range v.inScope[mark:] {
			delete(v.Locals, s)
		}
		v.inScope = v.inScope[:mark]
		if len(v.dictsHere) > dicts {
			clear(v.proved)
		}
		for _, s := range v.dictsHere[dicts:] {
			delete(v.dicts, s)
		}
		v.dictsHere = v.dictsHere[:dicts]
	}
}

// callee returns the type that a known function has at one use.
func (v *verifier) callee(c Callee) types.Type {
	var scheme types.Scheme
	params, waits := 0, false
	switch f := v.funcs[c.Sym]; {
	case c.Of != nil:
		slot, ok := v.slots[c.Sym]
		if isFromInt(c.Sym) {
			for _, m := range v.program.Tree.Modules {
				for _, e := range m.Externals {
					if e.Sym == c.Sym {
						slot, ok = MethodSlot{Sym: e.Sym, Scheme: e.Scheme, Params: 1}, true
					}
				}
			}
		}
		if !ok {
			fail("%s is no method of a trait of the program", c.Sym.Name)
		}
		scheme, params, waits = slot.Scheme, slot.Params, slot.Waits
		if len(c.Types) != len(scheme.Params) {
			fail("%d types for the %d type parameters of %s", len(c.Types), len(scheme.Params), c.Sym.Name)
		}
		v.proves(c.Of, scheme.Constraints[0].Trait, c.Types[0])
		scheme.Constraints = scheme.Constraints[1:]
	case f != nil:
		if c.Sym.Kind == symbol.Local {
			if _, err := v.Lookup(c.Sym); err != nil {
				v.must(err)
			}
		}
		scheme, params, waits = f.Scheme, len(f.Params), f.Waits
	default:
		var err error
		scheme, err = v.Lookup(c.Sym)
		v.must(err)
		switch c.Sym.Kind {
		case symbol.Builtin:
		case symbol.External, symbol.Constructor:
			if !v.declared[c.Sym] {
				fail("%s is not part of the program", c.Sym.Qualified())
			}
			switch {
			case c.Sym.Kind == symbol.Constructor:
				scheme = v.constructor(c.Sym)
			case isTry(c.Sym):
				waits = c.Waits && v.program.Marked // both are right, with other types
			default:
				waits = v.program.Marked && waitsItself(c.Sym)
			}
		case symbol.Method:
			fail("%s is called without a dictionary", c.Sym.Name)
		default:
			fail("%s is no function of the program", c.Sym.Qualified())
		}
		if params = arity(scheme.Ty); params == 0 {
			fail("%s is called, but is a value", c.Sym.Name)
		}
		if c.Sym.Kind == symbol.External { // host code gets no dictionaries
			scheme.Constraints = nil
			scheme = v.external(c.Sym, scheme, waits)
		}
	}
	if c.Waits != waits {
		fail("%s waits for a message: %v, but a use says %v", c.Sym.Name, waits, c.Waits)
	}
	if c.Params != params {
		fail("%s takes %d arguments, not %d", c.Sym.Name, params, c.Params)
	}
	if len(c.Types) != len(scheme.Params) {
		fail("%d types for the %d type parameters of %s", len(c.Types), len(scheme.Params), c.Sym.Name)
	}
	if len(c.Dicts) != len(scheme.Constraints) {
		fail("%d dictionaries for the %d constraints of %s", len(c.Dicts), len(scheme.Constraints), c.Sym.Name)
	}
	for _, ty := range c.Types {
		v.must(v.Valid(plain(ty)))
	}
	for i, constraint := range scheme.Constraints {
		v.proves(c.Dicts[i], constraint.Trait, c.Types[slices.Index(scheme.Params, constraint.Param)])
	}
	v.instances = append(v.instances, instance{c.Sym.Name, scheme.Params, c.Types})
	return types.Substitute(scheme.Ty, scheme.Params, c.Types)
}

// isFunction requires that something is not just a part of another function.
func (v *verifier) isFunction(c Callee) {
	if v.joined[c.Sym] {
		fail("%s is joined to the function around it, but is used as a function", c.Sym.Name)
	}
}

// call checks the arguments of a known function and returns what it results in.
func (v *verifier) call(c Callee, args []Atom) types.Type {
	ty := v.callee(c)
	for i, arg := range args {
		param, result, ok := types.SplitFun(ty)
		if !ok {
			fail("%s has too many arguments", c.Sym.Name)
		}
		given := v.atom(arg)
		v.fits(fmt.Sprintf("argument %d of %s", i+1, c.Sym.Name), param, given)
		if c.Waits && isTry(c.Sym) && !Waits(given, 1) {
			fail("try only waits if its argument does")
		}
		ty = result
	}
	return ty
}

func (v *verifier) atom(a Atom) types.Type {
	switch a := a.(type) {
	case AVar:
		if v.funcs[a.Sym] != nil {
			fail("%s is a function, and stands where a value should be", a.Sym.Name)
		}
		scheme, err := v.Lookup(a.Sym)
		v.must(err)
		at, isConstant := v.constants[a.Sym]
		if isConstant {
			scheme = v.program.Decls[at].(DConst).Scheme // it says what waits
		}
		if a.Sym.Kind != symbol.Local && !isConstant && !v.declared[a.Sym] {
			fail("%s is not part of the program", a.Sym.Qualified())
		}
		switch a.Sym.Kind {
		case symbol.External:
			scheme = v.external(a.Sym, scheme, false)
			scheme.Constraints = nil
		case symbol.Constructor:
			scheme = v.constructor(a.Sym)
		}
		if !isConstant && a.Sym.Kind != symbol.Local && arity(scheme.Ty) > 0 {
			fail("%s is a function, and stands where a value should be", a.Sym.Name)
		}
		if len(a.Types) != len(scheme.Params) || len(scheme.Constraints) > 0 {
			fail("%d types for the %d type parameters of %s, or nothing for its constraints", len(a.Types), len(scheme.Params), a.Sym.Name)
		}
		for _, ty := range a.Types {
			v.must(v.Valid(plain(ty)))
		}
		v.instances = append(v.instances, instance{a.Sym.Name, scheme.Params, a.Types})
		v.same(a.Sym.Name, types.Substitute(scheme.Ty, scheme.Params, a.Types), a.Ty)
	case AFunc:
		if a.Params == 0 {
			fail("%s is worked out for each use, and stands where a value should be", a.Sym.Name)
		}
		v.isFunction(a.Callee)
		v.same(a.Sym.Name, v.callee(a.Callee), a.Ty)
	case nil:
		fail("an atom is missing")
	}
	return TypeOf(a)
}

// num checks the dictionary for arithmetic. There is one if the type is a type parameter.
func (v *verifier) num(dict *symbol.Symbol, ty types.Type) {
	if dict != nil {
		if _, ok := ty.(*types.Param); !ok {
			fail("a dictionary for arithmetic with %s", types.TypeToString(ty))
		}
		v.proves(dict, symbol.Num, ty)
	} else if con, _ := ty.(types.TCon); con.Sym != symbol.Int && con.Sym != symbol.Float {
		fail("arithmetic with %s", types.TypeToString(ty))
	}
}

// ---------------------------------------------------------------------------
// Expressions
// ---------------------------------------------------------------------------

// expr returns the type of an expression.
func (v *verifier) expr(expr Expr) types.Type {
	defer v.scope()()
	switch e := expr.(type) {
	case EAtom:
		return v.atom(e.A)
	case EComplex:
		if call, ok := e.C.(CCall); ok {
			if _, f := v.loop.find(call.Sym); f != nil {
				fail("a tail call of %s is no jump", call.Sym.Name)
			}
			if v.loop != nil && v.loop.of != nil && call.Of == nil {
				from := v.loop.of
				if v.tailCalls[from] == nil {
					v.callers = append(v.callers, from)
				}
				v.tailCalls[from] = append(v.tailCalls[from], call.Sym)
			}
		}
		return v.cexpr(e.C, true)
	case ELet:
		if len(e.Scheme.Constraints) > 0 {
			fail("%s depends on the use, but is no function", e.Sym.Name)
		}
		if b := v.binding(e.Sym); b != nil {
			v.like(b, e.Sym, e.Scheme, 0)
		}
		v.general(e.Scheme, func() types.Type { return v.cexpr(e.Bind, false) })
		v.bind(e.Sym, e.Scheme)
		return v.expr(e.Body)
	case EFuncs:
		for _, g := range e.Groups {
			for _, f := range g.Funcs {
				if v.funcs[f.Sym] != nil {
					fail("%s is defined twice", f.Sym.Name)
				}
				v.funcs[f.Sym], v.joined[f.Sym] = f, g.Joined
				if v.bind(f.Sym, f.Scheme); v.loop != nil {
					v.around[f.Sym] = v.loop.of
				}
			}
		}
		around := v.loop
		defer func() { v.loop = around }()
		for i, g := range e.Groups {
			if !g.Joined {
				v.notAtEnd(func() types.Type { v.group(g, nil); return nil })
				continue
			}
			if i != len(e.Groups)-1 {
				fail("%s is joined, but not last", g.Funcs[0].Sym.Name)
			}
			for _, f := range g.Funcs {
				isCopied := func(original *Func) bool { return original.Sym == f.Sym.CopyOf }
				for _, other := range e.Groups {
					if i := slices.IndexFunc(other.Funcs, isCopied); i >= 0 && (other.Joined || len(other.Funcs[i].Params) != len(f.Params)) {
						fail("%s is a copy of something that it cannot stand for", f.Sym.Name)
					}
				}
			}
			v.loop = v.group(g, around)
		}
		ty := v.expr(e.Body)
		if v.loop != around {
			if f := v.loop.unreached(); f != nil {
				fail("%s is joined, but no jump leads to it", f.Sym.Name)
			}
		}
		return ty
	case ELetDict:
		d := v.made(e.DictDef)
		if !d.open {
			fail("%s depends on nothing, and would be made each time", e.Sym.Name)
		}
		if d.fixed {
			fail("%s is made in each round, but stays the same", e.Sym.Name)
		}
		return v.expr(e.Body)
	case EJump:
		loop, to := v.loop.find(e.Sym)
		if to == nil {
			fail("a jump to %s, which is not in this loop, or not from the end of a function", e.Sym.Name)
		}
		if len(e.Args) != e.Params {
			fail("a jump to %s with %d arguments", e.Sym.Name, len(e.Args))
		}
		v.same("the result of a jump", e.Ty, v.call(e.Callee, e.Args))
		v.runs("a jump to "+e.Sym.Name, e.Waits)
		loop.jumps[loop.from] = append(loop.jumps[loop.from], e.Sym)
		if loop.from == nil { // this is not one of its rounds
			return e.Ty
		}
		for i, p := range to.Params {
			if arg, ok := e.Args[i].(AVar); !ok || arg.Sym != p.Sym {
				loop.changed[p.Sym] = true
			}
		}
		for i, d := range to.Dicts {
			if e.Dicts[i] != d.Sym {
				loop.changed[d.Sym] = true
			}
		}
		return e.Ty
	}
	fail("unknown expression %T", expr)
	return nil
}

// cexpr returns the type of a complex expression. last says that its value is the result
// of a function.
func (v *verifier) cexpr(c CExpr, last bool) types.Type {
	if !last {
		defer func(outer *loopInfo) { v.loop = outer }(v.loop)
		v.loop = nil
	}
	switch c := c.(type) {
	case CAtom:
		return v.atom(c.A)
	case CBlock:
		return v.notAtEnd(func() types.Type { return v.expr(c.Body) })
	case CCall:
		if len(c.Args) != c.Params {
			fail("a call of %s with %d of %d arguments", c.Sym.Name, len(c.Args), c.Params)
		}
		v.isFunction(c.Callee)
		v.same("the result of "+c.Sym.Name, v.call(c.Callee, c.Args), c.Ty)
		v.runs(c.Sym.Name, c.Waits)
		return c.Ty
	case CPartial:
		if len(c.Args) == 0 || len(c.Args) >= c.Params {
			fail("%s lacks arguments, but has %d of %d", c.Sym.Name, len(c.Args), c.Params)
		}
		v.isFunction(c.Callee)
		v.same(c.Sym.Name, v.call(c.Callee, c.Args), c.Ty)
		return c.Ty
	case CApp:
		ty := v.atom(c.Func)
		param, result, ok := types.SplitFun(ty)
		if !ok {
			fail("something of type %s is applied", types.TypeToString(ty))
		}
		v.fits("an argument", param, v.atom(c.Arg))
		v.same("the result", result, c.Ty)
		v.runs("a function of type "+types.TypeToString(ty), ty.(types.TCon).Sym == symbol.WaitingFun)
		return c.Ty
	case CBinop:
		left, right := v.atom(c.Left), v.atom(c.Right)
		switch c.Op {
		case "Add", "Sub", "Mul", "Div":
			v.num(c.Num, left)
			v.same("the result of "+c.Op, left, c.Ty)
		case "Mod":
			v.same("the left side of %", types.TInt, left)
			v.same("the result of %", types.TInt, c.Ty)
		case "Concat":
			v.same("the left side of ++", types.TString, left)
			v.same("the result of ++", types.TString, c.Ty)
		case "Cons":
			v.fits("an element", c.Ty, types.TList(left))
			v.fits("the list", c.Ty, right)
			return c.Ty
		case "Eq", "Neq", "Lt", "Gt", "Leq", "Geq":
			v.same("the result of "+c.Op, types.TBool, c.Ty)
			if !core.ComparesDirectly(c.Op, left) {
				fail("%s compares values of type %s without their impl", c.Op, types.TypeToString(left))
			}
		default:
			fail("unknown operator %s", c.Op)
		}
		v.same("the right side of "+c.Op, left, right)
		return c.Ty
	case CUnaryMinus:
		v.num(c.Num, c.Ty)
		v.same("the operand of -", c.Ty, v.atom(c.Expr))
		return c.Ty
	case CIf:
		v.same("the condition", types.TBool, v.atom(c.Cond))
		v.fits("then", c.Ty, v.expr(c.Then))
		v.fits("else", c.Ty, v.expr(c.Else))
		return c.Ty
	case CMatch:
		scrutinee := v.atom(c.Scrutinee)
		if len(c.Arms) == 0 {
			fail("a match without arms")
		}
		for _, arm := range c.Arms {
			leave := v.scope()
			v.pattern(arm.Pat, scrutinee)
			v.fits("an arm", c.Ty, v.expr(arm.Body))
			leave()
		}
		rows := make([][]Pattern, len(c.Arms))
		for i, arm := range c.Arms {
			rows[i] = []Pattern{arm.Pat}
		}
		if !v.covers(rows, []types.Type{scrutinee}) {
			fail("a match of a value of type %s for which there may be no arm", types.TypeToString(scrutinee))
		}
		return c.Ty
	case CLambda:
		if len(c.Params) == 0 {
			fail("a function without parameters")
		}
		v.must(v.Valid(plain(c.Ty)))
		defer v.scope()()
		waits := Waits(c.Ty, len(c.Params))
		v.arrows("a lambda", c.Ty, len(c.Params), waits)
		if slices.ContainsFunc(c.Params, func(p Param) bool { return p.Fixed }) {
			fail("a lambda is no loop, so nothing in it is Fixed")
		}
		v.params(c.Params, c.Ty, func(result types.Type) {
			outer, outerLoop := v.in, v.loop
			v.in, v.loop = nil, &loopInfo{FuncGroup: &FuncGroup{}}
			v.waiting(waits, func() { v.fits("the result of a lambda", result, v.expr(c.Body)) })
			v.in, v.loop = outer, outerLoop
		})
		return c.Ty
	case CRecord:
		info, args := v.record(c.Ty, c.Type)
		if len(c.Fields) != len(info.Ctors[0].Fields) {
			fail("%d fields for %s", len(c.Fields), info.Sym.Name)
		}
		for i, f := range c.Fields {
			if slices.ContainsFunc(c.Fields[:i], func(other FieldInit) bool { return other.Name == f.Name }) {
				fail("field %s is there twice", f.Name)
			}
			v.fits("field "+f.Name, info.Field(f.Name, args), v.atom(f.Value))
		}
		return c.Ty
	case CFieldAccess:
		info, args := v.record(v.atom(c.Record), c.Type)
		v.same("field "+c.Field, info.Field(c.Field, args), c.Ty)
		return c.Ty
	case CRecordUpdate:
		v.same("the record", c.Ty, v.atom(c.Record))
		for _, u := range c.Updates {
			at := c.Ty
			for i, field := range u.Path {
				info, args := v.record(at, u.Types[i])
				at = info.Field(field, args)
			}
			v.fits("field "+u.Path[len(u.Path)-1], at, v.atom(u.Value))
		}
		return c.Ty
	case CList:
		for _, item := range c.Items {
			v.fits("the list", c.Ty, types.TList(v.atom(item)))
		}
		if con, ok := c.Ty.(types.TCon); !ok || con.Sym != symbol.List {
			fail("the type of a list is %s", types.TypeToString(c.Ty))
		}
		v.must(v.Valid(plain(c.Ty)))
		return c.Ty
	case CTuple:
		items := make([]types.Type, len(c.Items))
		for i, item := range c.Items {
			items[i] = v.atom(item)
		}
		v.same("the tuple", types.TTuple(items), c.Ty)
		return c.Ty
	case CStringInterp:
		for _, part := range c.Parts {
			v.same("a part of a string", types.TString, v.atom(part))
		}
		return types.TString
	case CAssert:
		v.same("the assertion", types.TBool, v.atom(c.Expr))
		if n := len(c.Values); n != 0 && n != 2 {
			v.must(fmt.Errorf("an assertion with %d values", n))
		}
		for _, value := range c.Values {
			v.same("a value of the assertion", types.TString, v.atom(value))
		}
		return types.TUnit
	case CPosition:
		v.must(v.HasCtors(v.atom(c.Value)))
		return types.TInt
	case CSameCtor:
		left := v.atom(c.Left)
		v.must(v.HasCtors(left))
		v.same("the right side", left, v.atom(c.Right))
		return types.TBool
	}
	fail("unknown expression %T", c)
	return nil
}

// record returns the record type that a type is, which has to be a certain one.
func (v *verifier) record(ty types.Type, want *symbol.Symbol) (*core.Type, []types.Type) {
	con, _ := ty.(types.TCon)
	info := v.typeOf(con.Sym)
	if info == nil || !info.Record || con.Sym != want || !v.declared[want] {
		fail("%s is not the record type %s of the program", types.TypeToString(ty), want.Name)
	}
	return info, con.Args
}

// pattern checks a pattern for values of a type, and gives its variables theirs.
func (v *verifier) pattern(pat Pattern, ty types.Type) {
	con, _ := ty.(types.TCon)
	is := func(want types.Type) { v.same(fmt.Sprintf("the value for %T", pat), want, ty) }
	switch p := pat.(type) {
	case PWild:
	case PVar:
		v.same(p.Sym.Name, ty, p.Ty)
		v.bind(p.Sym, types.Scheme{Ty: ty})
	case PInt:
		is(types.TInt)
	case PFloat:
		is(types.TFloat)
	case PString:
		is(types.TString)
	case PBool:
		is(types.TBool)
	case PUnit:
		is(types.TUnit)
	case PNil:
		is(p.Ty)
		if con.Sym != symbol.List {
			fail("a pattern for lists and a value of type %s", types.TypeToString(ty))
		}
	case PCons:
		is(p.Ty)
		if con.Sym != symbol.List {
			fail("a pattern for lists and a value of type %s", types.TypeToString(ty))
		}
		v.pattern(p.Head, con.Args[0])
		v.pattern(p.Tail, ty)
	case PTuple:
		is(p.Ty)
		if con.Sym != symbol.Tuple || len(con.Args) != len(p.Pats) {
			fail("a pattern for %d-tuples and a value of type %s", len(p.Pats), types.TypeToString(ty))
		}
		for i, item := range p.Pats {
			v.pattern(item, con.Args[i])
		}
	case PCtor:
		is(p.Ty)
		info := v.typeOf(con.Sym)
		if info == nil {
			fail("a pattern for a constructor and a value of type %s", types.TypeToString(ty))
		}
		i := slices.IndexFunc(info.Ctors, func(c *core.Ctor) bool { return c.Sym == p.Sym })
		if i < 0 || len(info.Ctors[i].Args) != len(p.Args) || !v.declared[info.Sym] {
			fail("%s is no constructor of %s", p.Sym.Name, info.Sym.Name)
		}
		for j, arg := range p.Args {
			v.pattern(arg, types.Substitute(info.Ctors[i].Args[j], info.Params, con.Args))
		}
	case PRecord:
		is(p.Ty)
		info, args := v.record(ty, p.Type)
		for i, f := range p.Fields {
			if slices.ContainsFunc(p.Fields[:i], func(other PRecordField) bool { return other.Name == f.Name }) {
				fail("field %s is there twice", f.Name)
			}
			v.pattern(f.Pat, info.Field(f.Name, args))
		}
	case POr:
		if len(p.Alts) < 2 {
			fail("%d alternatives", len(p.Alts))
		}
		before := len(v.inScope)
		for _, alt := range p.Alts {
			v.pattern(alt, ty)
		}
		if len(v.inScope) != before {
			fail("a variable in alternatives")
		}
	default:
		fail("unknown pattern %T", pat)
	}
}

// covers reports whether whatever some values are, there is a row that fits them. Each row has a
// pattern for each value. The patterns are known to be right for the types.
func (v *verifier) covers(rows [][]Pattern, tys []types.Type) bool {
	if len(rows) == 0 || len(tys) == 0 {
		return len(rows) > 0
	}
	// Each alternative is like a row of its own
	for i := 0; i < len(rows); {
		or, ok := rows[i][0].(POr)
		if !ok {
			i++
			continue
		}
		rows = slices.Concat(rows[:i], each(or.Alts, func(alt Pattern) []Pattern { return slices.Concat([]Pattern{alt}, rows[i][1:]) }), rows[i+1:])
	}
	// with returns the rows for the values that are made in some way from parts of certain types.
	// inside returns the patterns for these, or false if a pattern is for something else
	with := func(parts []types.Type, inside func(Pattern) ([]Pattern, bool)) bool {
		var fit [][]Pattern
		for _, row := range rows {
			switch row[0].(type) {
			case PWild, PVar:
				fit = append(fit, slices.Concat(slices.Repeat([]Pattern{PWild{}}, len(parts)), row[1:]))
			default:
				if pats, ok := inside(row[0]); ok {
					fit = append(fit, slices.Concat(pats, row[1:]))
				}
			}
		}
		return v.covers(fit, slices.Concat(parts, tys[1:]))
	}
	nothing := func(is func(Pattern) bool) func(Pattern) ([]Pattern, bool) {
		return func(p Pattern) ([]Pattern, bool) { return nil, is(p) }
	}
	asks := slices.ContainsFunc(rows, func(row []Pattern) bool {
		switch row[0].(type) {
		case PWild, PVar:
			return false
		}
		return true
	})
	con, _ := tys[0].(types.TCon)
	info := v.typeOf(con.Sym)
	switch {
	case !asks:
	case con.Sym == symbol.Bool:
		return with(nil, nothing(func(p Pattern) bool { return p == Pattern(PBool{true}) })) &&
			with(nil, nothing(func(p Pattern) bool { return p == Pattern(PBool{false}) }))
	case con.Sym == symbol.Unit:
		return with(nil, nothing(func(Pattern) bool { return true }))
	case con.Sym == symbol.List:
		return with(nil, nothing(func(p Pattern) bool { _, ok := p.(PNil); return ok })) &&
			with([]types.Type{con.Args[0], tys[0]}, func(p Pattern) ([]Pattern, bool) {
				cons, ok := p.(PCons)
				return []Pattern{cons.Head, cons.Tail}, ok
			})
	case con.Sym == symbol.Tuple:
		return with(con.Args, func(p Pattern) ([]Pattern, bool) { return p.(PTuple).Pats, true })
	case info != nil && info.Record:
		parts := make([]types.Type, len(info.Ctors[0].Fields))
		for i, field := range info.Ctors[0].Fields {
			parts[i] = info.Field(field, con.Args)
		}
		return with(parts, func(p Pattern) ([]Pattern, bool) {
			pats := slices.Repeat([]Pattern{PWild{}}, len(parts))
			for _, f := range p.(PRecord).Fields {
				pats[slices.Index(info.Ctors[0].Fields, f.Name)] = f.Pat
			}
			return pats, true
		})
	case info != nil:
		missing := false
		for _, c := range info.Ctors {
			is := func(p Pattern) ([]Pattern, bool) {
				ctor, _ := p.(PCtor)
				return ctor.Args, ctor.Sym == c.Sym
			}
			if !slices.ContainsFunc(rows, func(row []Pattern) bool { _, ok := is(row[0]); return ok }) {
				missing = true // all of these are the same
				continue
			}
			parts := make([]types.Type, len(c.Args))
			for i, arg := range c.Args {
				parts[i] = types.Substitute(arg, info.Params, con.Args)
			}
			if !with(parts, is) {
				return false
			}
		}
		if !missing {
			return true
		}
	}
	// Other numbers, texts or constructors than those in the patterns
	return with(nil, func(Pattern) ([]Pattern, bool) { return nil, false })
}

// circles requires that no tail calls lead from a function back to it, except for jumps. So
// a program that calls known functions at the end of others uses no more stack the longer it
// runs. There is one exception: the calls of a function that is defined in mostCopies copies, by
// the function around it (see loops.go).
func (v *verifier) circles() {
	const open, done = 1, 2
	state := map[*symbol.Symbol]int{}
	copies := func(s *symbol.Symbol) int {
		n := 0
		for ; s.CopyOf != nil; s = s.CopyOf {
			n++
		}
		return n
	}
	var visit func(s *symbol.Symbol)
	visit = func(s *symbol.Symbol) {
		state[s] = open
		for _, to := range v.tailCalls[s] {
			switch {
			case copies(to) >= mostCopies && v.around[to] == s, state[to] == done:
			case state[to] == open:
				fail("tail calls lead from %s back to it, but are no jumps", to.Name)
			default:
				visit(to)
			}
		}
		state[s] = done
	}
	for _, s := range v.callers {
		if state[s] == 0 {
			v.check(s.Qualified(), func() { visit(s) })
		}
	}
}

// ---------------------------------------------------------------------------
// The order of constants
// ---------------------------------------------------------------------------

// order requires that every constant comes after all that evaluating it can need. That is
// what it mentions, what those mention, and so on. A method of an impl counts if its
// function is mentioned, and also if two things come together: the dictionary of the impl is
// made, and the method is called of some dictionary.
func (v *verifier) order() {
	mentions := map[*symbol.Symbol]func(refs){}
	for _, d := range v.program.Decls {
		switch d := d.(type) {
		case DFuncs:
			for _, f := range d.Funcs {
				mentions[f.Sym] = func(r refs) { r.group(&FuncGroup{Funcs: []*Func{f}}) }
			}
		case DDict:
			mentions[d.Sym] = func(r refs) { r.dict(d.DictDef) }
		case DConst:
			if d.Sym.Name != "_" {
				mentions[d.Sym] = func(r refs) { r.expr(d.Body) }
			}
		}
	}
	for i, d := range v.program.Decls {
		constant, ok := d.(DConst)
		if !ok {
			continue
		}
		reached, impls, calls := map[*symbol.Symbol]bool{}, map[*Impl]bool{}, map[*symbol.Symbol]bool{}
		var queue []*symbol.Symbol
		reach := func(s *symbol.Symbol) {
			if !reached[s] {
				reached[s] = true
				queue = append(queue, s)
			}
		}
		method := func(impl *Impl, method *symbol.Symbol) {
			if i := methodIndex(impl.Decl, method); i >= 0 && impls[impl] && calls[method] {
				reach(impl.Methods[i])
			}
		}
		r := refs{name: reach, jump: reach, made: func(d DictDef) {
			if d.Impl != nil && !impls[d.Impl] {
				impls[d.Impl] = true
				for called := range calls {
					method(d.Impl, called)
				}
			}
		}, call: func(s *symbol.Symbol) {
			if !calls[s] {
				calls[s] = true
				for impl := range impls {
					method(impl, s)
				}
			}
		}}
		r.expr(constant.Body)
		for len(queue) > 0 {
			s := queue[0]
			queue = queue[1:]
			if at, isConstant := v.constants[s]; isConstant && at >= i {
				v.problems = append(v.problems, fmt.Errorf("IR of %s: it needs %s, which comes later", constant.Sym.Qualified(), s.Qualified()))
				break
			}
			if m := mentions[s]; m != nil {
				m(r)
			}
		}
	}
}
