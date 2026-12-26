package codegen

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file translates functions and expressions to Go. Which Go type a value has is decided in
// gotypes.go. A known function takes all its arguments at once, with the types that its definition
// says. If it is used as a value, it becomes a func(any) any for each argument.

// goDest says what happens with the value of an expression: it is returned, or a variable
// gets it, or nothing. Then the expression only runs because of what it does. The first two need a
// value of the type ty.
type goDest struct {
	isReturn bool
	variable string
	ty       string
}

func returnAs(ty string) goDest                  { return goDest{isReturn: true, ty: ty} }
func assignTo(variable string, ty string) goDest { return goDest{variable: variable, ty: ty} }

// result emits a value.
func (g *goGen) result(value goValue, to goDest) {
	switch {
	case to.isReturn:
		g.w("return %s", bare(value.as(to.ty)))
	case to.variable != "":
		g.w("%s = %s", to.variable, bare(value.as(to.ty)))
	case value.code != "nil":
		g.w("_ = %s", value.code)
	}
}

// bare returns an expression without parentheses around all of it.
func bare(code string) string {
	if code[0] != '(' || strings.ContainsAny(code, "\"`") {
		return code
	}
	open := 0
	for i, c := range code {
		switch c {
		case '(':
			open++
		case ')':
			open--
		}
		if open == 0 && i < len(code)-1 {
			return code
		}
	}
	return code[1 : len(code)-1]
}

// ---------------------------------------------------------------------------
// Variables
// ---------------------------------------------------------------------------

// Go rejects a variable that nothing reads. That can happen although the program mentions it: if it
// is passed on to a parameter that nothing reads. So there is a mark after each declaration, and once
// the code of a definition is complete, a statement that reads the variable takes the place of the
// marks that are needed.
//
// What comes out of an any can go into one again, for example from one list to another. For most
// types, Go allocates memory each time that a value goes into an any. So there is a variable for the any
// too, and what needs an any gets that. Which of the two exist is also decided at the end.

const mark = "\x00"

// goMark is a place in the code where something depends on which variables are read.
type goMark struct {
	indent int
	name   string
	// Only for a variable that is declared here, with a value that comes out of an any: the value, the type, what
	// comes before and after the name, and the variable for the any. That is the value itself if it
	// is a parameter, which exists already
	value             goValue
	ty, before, after string
	inAny             string
	or                string // another variable: it is enough if that one is read
}

func (g *goGen) mark(m goMark) {
	m.indent = g.indent
	g.marks = append(g.marks, m)
	fmt.Fprintf(g.buf, "%s%d\n", mark, len(g.marks)-1)
}

// declared marks the place after the declaration of a variable.
func (g *goGen) declared(name string) { g.mark(goMark{name: name}) }

// define declares a variable of a type, whose value can be in an any. The code has := or a type.
func (g *goGen) define(s *symbol.Symbol, value goValue, ty string, withType bool) {
	name := g.local(s)
	g.variables[s] = ty
	before, after := "", " := "
	if withType {
		before, after = "var ", " "+ty+" = "
	}
	inAny := name + "_any"
	if value.ty != goAny || ty == goAny || value.code != inAny && !g.isBoxed(ty) {
		g.w("%s%s%s%s", before, name, after, bare(value.as(ty)))
		g.declared(name)
		g.share(s)
		return
	}
	g.inAny[s], g.depthOf[s] = inAny, g.depth
	g.mark(goMark{name: name, value: value, ty: ty, before: before, after: after, inAny: inAny})
}

// share declares a variable for the any that some uses of a variable need together.
func (g *goGen) share(s *symbol.Symbol) {
	if g.flow.variables[s].isShared() && g.kinds[g.variables[s]] != goInterface {
		name := g.read(s)
		g.inAny[s], g.depthOf[s] = name+"_any", g.depth
		g.w("var %s_any any = %s", name, name)
		g.declared(name + "_any")
	}
}

// resolve returns code without the marks in it.
func (g *goGen) resolve(code string) string {
	var b strings.Builder
	for {
		before, after, found := strings.Cut(code, mark)
		b.WriteString(before)
		if !found {
			return b.String()
		}
		number, rest, _ := strings.Cut(after, "\n")
		code = rest
		i, _ := strconv.Atoi(number)
		m := g.marks[i]
		w := func(format string, args ...any) { fmt.Fprintf(&b, strings.Repeat("\t", m.indent)+format+"\n", args...) }
		value := goValue{g.resolve(m.value.code), goAny}
		switch {
		case m.inAny == "":
		case value.code == m.inAny:
			if g.isRead[m.name] {
				w("%s%s%s%s", m.before, m.name, m.after, value.as(m.ty))
			}
			continue
		case g.isRead[m.inAny]:
			w("%s := %s", m.inAny, value.code)
			if g.isRead[m.name] {
				w("%s%s%s%s", m.before, m.name, m.after, goValue{m.inAny, goAny}.as(m.ty))
			}
			continue
		default:
			w("%s%s%s%s", m.before, m.name, m.after, value.as(m.ty))
		}
		if !g.isRead[m.name] && !g.isRead[m.or] {
			w("_ = %s", m.name)
		}
	}
}

// read returns the name of a local variable for an expression that reads it.
func (g *goGen) read(s *symbol.Symbol) string {
	name := g.local(s)
	g.isRead[name] = true
	return name
}

// definition emits a definition with local names of its own.
func (g *goGen) definition(emit func()) {
	outer := g.buf
	g.buf = &strings.Builder{}
	g.startFunction()
	clear(g.isRead)
	g.marks = nil
	emit()
	text := g.resolve(g.buf.String())
	g.buf = outer
	g.buf.WriteString(text)
}

// ---------------------------------------------------------------------------
// Functions
// ---------------------------------------------------------------------------

// goSignature is the type of a known function.
type goSignature struct {
	dicts, params []string
	result        string
}

// signatureOf returns the Go type of a function with some constraints and a type, of which it
// takes a number of arguments at once.
func (g *goGen) signatureOf(constraints []types.Constraint, ty types.Type, params int) goSignature {
	var s goSignature
	for _, c := range constraints {
		s.dicts = append(s.dicts, g.dictType(c.Trait))
	}
	for range params {
		param, result, _ := types.SplitFun(ty)
		s.params, ty = append(s.params, g.goType(param)), result
	}
	s.result = g.goType(ty)
	return s
}

func (s goSignature) String() string {
	return fmt.Sprintf("func(%s) %s", strings.Join(slices.Concat(s.dicts, s.params), ", "), s.result)
}

// declare notes the type of a function of the program.
func (g *goGen) declare(f *ir.Func) {
	s := g.signatureOf(f.Scheme.Constraints, f.Scheme.Ty, len(f.Params))
	for i, p := range g.flow.params[f.Sym] {
		if p.staysAny() {
			s.params[i] = goAny
		}
	}
	if g.flow.results[f.Sym].staysAny() {
		s.result = goAny
	}
	g.signatures[f.Sym] = s
}

// goParam is what a function gets: a dictionary or an argument. ty is the type that it has as a
// parameter. If that is an any although the type is known (see goflow.go), real is the type of the variable for
// the body, and name is another one than that of the variable.
type goParam struct {
	funcParam
	name, ty, real string
}

func (g *goGen) paramsOf(f *ir.Func) []goParam {
	s := g.signatures[f.Sym]
	tys := slices.Concat(s.dicts, s.params)
	params := make([]goParam, len(tys))
	for i, p := range paramsOf(f) {
		params[i] = goParam{p, g.local(p.sym), tys[i], tys[i]}
		if j := i - len(s.dicts); j >= 0 && params[i].name != "_" {
			if params[i].real = g.goType(f.Params[j].Ty); params[i].real != tys[i] {
				params[i].name += "_any" // as define calls it
			}
		}
	}
	return params
}

// enter notes the types of the variables that a function gets, and returns its parameters.
func (g *goGen) enter(f *ir.Func) []goParam {
	params := g.paramsOf(f)
	for _, p := range params {
		g.variables[p.sym] = p.real
	}
	return params
}

// nextName returns the variable that has the value of a parameter for the next turn of a
// loop.
func (g *goGen) nextName(s *symbol.Symbol) string { return g.local(s) + "_next" }

// head returns the parameters and the result of a function. In a loop, the parameters that change
// have another name than in the body.
func (g *goGen) head(f *ir.Func, inLoop bool) string {
	var list []string
	for _, p := range g.enter(f) {
		if inLoop && !p.fixed && p.name != "_" {
			p.name = g.nextName(p.sym)
		}
		list = append(list, p.name+" "+p.ty)
	}
	return fmt.Sprintf("(%s) %s", strings.Join(list, ", "), g.signatures[f.Sym].result)
}

// emitFuncs emits functions at top level.
func (g *goGen) emitFuncs(group *ir.FuncGroup) {
	g.definition(func() {
		if len(group.Funcs) == 1 {
			f := group.Funcs[0]
			g.w("func %s%s {", g.names[f.Sym], g.head(f, group.Loop))
			g.emitBody(f, group.Loop)
			g.w("}\n")
			return
		}
		name := g.unique("rexLoop_" + strings.TrimPrefix(g.names[group.Funcs[0].Sym], "rex_"))
		l, shared := g.sharedLoop(group)
		g.w("func %s(%s) %s {", name, shared, l.result)
		g.inFunction(func() { g.emitLoop(&l.loop, true, returnAs(l.result)) })
		g.w("}\n")
		for i, f := range group.Funcs {
			g.w("func %s%s\n", g.names[f.Sym], g.startShared(l, i, name))
		}
	})
}

// emitLocalFuncs does the same for functions in an expression, which become variables.
func (g *goGen) emitLocalFuncs(groups []*ir.FuncGroup) {
	for _, group := range groups {
		for _, f := range group.Funcs {
			g.declare(f)
		}
	}
	// What is mentioned before its definition is complete has to be declared before that
	early, place := map[*symbol.Symbol]bool{}, map[*symbol.Symbol]int{}
	for i, group := range groups {
		for _, f := range group.Funcs {
			place[f.Sym] = i
		}
	}
	for i, group := range groups {
		group.Uses(func(s *symbol.Symbol) {
			if at, ok := place[s]; ok && at >= i {
				early[s] = true
			}
		})
	}
	define := func(f *ir.Func) string {
		if early[f.Sym] {
			return g.local(f.Sym) + " ="
		}
		return g.local(f.Sym) + " :="
	}
	for _, group := range groups {
		for _, f := range group.Funcs {
			if early[f.Sym] {
				g.w("var %s %s", g.local(f.Sym), g.signatures[f.Sym])
				g.declared(g.local(f.Sym))
			}
		}
	}
	for _, group := range groups {
		if len(group.Funcs) == 1 {
			f := group.Funcs[0]
			g.w("%s func%s {", define(f), g.head(f, group.Loop))
			g.emitBody(f, group.Loop)
			g.w("}")
			g.declared(g.local(f.Sym))
			continue
		}
		name := g.local(symbol.NewLocal("loop", group.Funcs[0].Sym.At))
		l, shared := g.sharedLoop(group)
		g.w("%s := func(%s) %s {", name, shared, l.result)
		g.inFunction(func() { g.emitLoop(&l.loop, true, returnAs(l.result)) })
		g.w("}")
		for i, f := range group.Funcs {
			g.w("%s func%s", define(f), g.startShared(l, i, name))
			g.declared(g.local(f.Sym)) // the others may only jump to it
		}
	}
}

// inFunction emits the statements of a function. Nothing in it can jump out of it.
func (g *goGen) inFunction(emit func()) {
	outer := g.loops
	g.loops = nil
	g.indent++
	g.depth++
	emit()
	g.depth--
	g.indent--
	g.loops = outer
}

// emitBody emits the body of a function that is alone in its group.
func (g *goGen) emitBody(f *ir.Func, isLoop bool) {
	to := returnAs(g.signatures[f.Sym].result)
	g.inFunction(func() {
		for _, d := range f.Entry {
			g.emitNewDict(d)
		}
		for _, p := range g.paramsOf(f) {
			switch {
			case isLoop && !p.fixed:
			case p.real != p.ty:
				g.define(p.sym, goValue{p.name, goAny}, p.real, false)
			case p.trait == nil:
				g.share(p.sym)
			}
		}
		if !isLoop {
			g.emitExpr(f.Body, to)
			return
		}
		l := &loop{funcs: []*ir.Func{f}, next: [][]string{nil}, label: g.label("loop")}
		for _, p := range paramsOf(f) {
			next := ""
			if !p.fixed && p.sym.Name != "_" {
				next = g.nextName(p.sym)
			}
			l.next[0] = append(l.next[0], next)
		}
		g.emitLoop(l, true, to)
	})
}

// label returns a name for a label. Labels cannot clash with anything else.
func (g *goGen) label(what string) string {
	g.labels++
	return fmt.Sprintf("%s%d", what, g.labels)
}

// emitJoined emits code that ends by going on with one of some functions, and after that
// the functions.
func (g *goGen) emitJoined(body ir.Expr, group *ir.FuncGroup, to goDest) {
	l := &loop{funcs: group.Funcs, label: g.label("loop"), enter: g.label("enter"), isBlock: !isOnePath(body, group.Funcs)}
	if len(group.Funcs) > 1 {
		l.which = g.local(symbol.NewLocal("which", group.Funcs[0].Sym.At))
		g.w("var %s int", l.which)
	}
	for _, f := range group.Funcs {
		g.declare(f)
		var next []string
		for _, p := range g.enter(f) {
			name := ""
			if p.sym.Name != "_" {
				name = g.nextName(p.sym)
				g.w("var %s %s", name, p.ty)
			}
			next = append(next, name)
		}
		l.next = append(l.next, next)
	}
	g.loops = append(g.loops, l)
	if l.isBlock {
		before := g.captured(func() {
			g.startBlock()
			g.emitExpr(body, to)
			g.endBlock()
		})
		if l.entered { // otherwise the jumps are all in arms of a match that never fit
			g.w("%s:", l.enter)
		}
		g.buf.WriteString(before)
	} else {
		g.emitExpr(body, to)
	}
	g.loops = g.loops[:len(g.loops)-1]
	l.enter = ""
	for i, f := range group.Funcs {
		g.emitParams(l, i, true)
		for _, d := range f.Entry {
			g.emitNewDict(d)
		}
	}
	g.emitLoop(l, group.Loop, to)
}

// startBlock starts a block that break can leave. Go has that only for some statements.
func (g *goGen) startBlock() {
	g.w("switch { // only a block that break can leave")
	g.w("default:")
	g.indent++
}

func (g *goGen) endBlock() {
	g.indent--
	g.w("}")
}

// emitParams gives the parameters of a function in a loop their values for this turn. Those
// that stay the same get them before the first one.
func (g *goGen) emitParams(l *loop, i int, fixed bool) {
	for j, p := range g.paramsOf(l.funcs[i]) {
		if next := l.next[i][j]; next != "" && p.sym.Name != "_" && p.fixed == fixed {
			g.define(p.sym, goValue{next, p.ty}, p.real, false)
			if fixed {
				l.next[i][j] = ""
			}
		}
	}
}

// emitLoop emits the functions of a loop. If they do not jump to each other, only one of
// them runs, and once.
func (g *goGen) emitLoop(l *loop, repeats bool, to goDest) {
	emit := func() {
		if l.which != "" {
			g.w("switch %s {", l.which)
		}
		for i, f := range l.funcs {
			if i == len(l.funcs)-1 && l.which != "" {
				g.w("default:")
			} else if l.which != "" {
				g.w("case %d:", i)
			}
			g.emitParams(l, i, false)
			g.emitExpr(f.Body, to)
		}
		if l.which != "" {
			g.w("}")
		}
	}
	if !repeats {
		emit()
		return
	}
	g.loops = append(g.loops, l)
	turn := g.indented(emit)
	g.loops = g.loops[:len(g.loops)-1]
	if l.labeled { // Go rejects a label that nothing uses
		g.w("%s:", l.label)
	}
	g.w("for {\n%s}", turn)
}

// sharedLoop is a loop for functions that jump to each other, which is a function itself.
type sharedLoop struct {
	loop
	params []string // the types of next0, next1 and so on
	result string
}

// sharedLoop returns the loop for functions that jump to each other, and the parameters of
// the function that runs it. The functions share those that have the same type. All of them have the
// same result, because it is the result of the others too.
func (g *goGen) sharedLoop(group *ir.FuncGroup) (*sharedLoop, string) {
	l := &sharedLoop{loop: loop{funcs: group.Funcs, which: "which", label: g.label("loop")}, result: g.signatures[group.Funcs[0].Sym].result}
	for _, f := range group.Funcs {
		if s := g.signatures[f.Sym]; s.result != l.result {
			panic(fmt.Sprintf("%s returns %s, and jumps to something that returns %s", f.Sym.Name, s.result, l.result))
		}
		var next []string
		taken := map[int]bool{}
		for _, p := range g.enter(f) {
			i := 0
			for i < len(l.params) && (taken[i] || l.params[i] != p.ty) {
				i++
			}
			if i == len(l.params) {
				l.params = append(l.params, p.ty)
			}
			taken[i] = true
			next = append(next, fmt.Sprintf("next%d", i))
		}
		l.next = append(l.next, next)
	}
	params := "which int"
	for i, ty := range l.params {
		params += fmt.Sprintf(", next%d %s", i, ty)
	}
	return l, params
}

// startShared returns one of the functions in a shared loop without its name: it starts the loop.
func (g *goGen) startShared(l *sharedLoop, i int, loopName string) string {
	f := l.funcs[i]
	var list []string
	for j, p := range g.paramsOf(f) {
		list = append(list, l.next[i][j]+" "+p.ty)
	}
	args := []string{fmt.Sprint(i)}
	for j, ty := range l.params {
		name := fmt.Sprintf("next%d", j)
		if !slices.Contains(l.next[i], name) {
			name = g.zero(ty) // the function has no use for it
		}
		args = append(args, name)
	}
	return fmt.Sprintf("(%s) %s { return %s(%s) }", strings.Join(list, ", "), l.result, loopName, strings.Join(args, ", "))
}

// emitJump starts the next turn of a loop.
func (g *goGen) emitJump(e ir.EJump) {
	s := g.signatures[e.Sym]
	variables, values, then, ok := jumpTo(g.loops, e.Sym, func(i int) string {
		if i < len(e.Dicts) {
			return g.dict(e.Dicts[i])
		}
		i -= len(e.Dicts)
		return g.as(e.Args[i], s.params[i])
	})
	if !ok {
		panic("a jump to " + e.Sym.Name + ", which is in no loop")
	}
	if len(variables) > 0 {
		g.w("%s = %s", strings.Join(variables, ", "), strings.Join(values, ", "))
	}
	if then != "" {
		g.w("%s", then)
	}
}

func (g *goGen) emitNewDict(d ir.DictDef) {
	g.w("var %s %s = %s", g.local(d.Sym), g.dictType(d.Trait), g.newDict(d))
	g.declared(g.local(d.Sym))
}

// ---------------------------------------------------------------------------
// Expressions
// ---------------------------------------------------------------------------

// emitExpr emits an expression as statements.
func (g *goGen) emitExpr(expr ir.Expr, to goDest) {
	switch e := expr.(type) {
	case ir.EAtom:
		if ty := cmp.Or(to.ty, goAny); to == (goDest{}) {
			g.result(g.value(e.A), to)
		} else {
			g.result(goValue{g.as(e.A, ty), ty}, to)
		}
	case ir.EComplex:
		g.emitCExpr(e.C, to)
	case ir.ELet:
		g.emitLet(e)
		g.emitExpr(e.Body, to)
	case ir.EFuncs:
		if last := len(e.Groups) - 1; e.Groups[last].Joined {
			g.emitLocalFuncs(e.Groups[:last])
			g.emitJoined(e.Body, e.Groups[last], to)
		} else {
			g.emitLocalFuncs(e.Groups)
			g.emitExpr(e.Body, to)
		}
	case ir.ELetDict:
		g.emitNewDict(e.DictDef)
		g.emitExpr(e.Body, to)
	case ir.EJump:
		g.emitJump(e)
	default:
		panic(fmt.Sprintf("unknown expression %T", expr))
	}
}

func (g *goGen) emitLet(e ir.ELet) {
	if e.Sym.Name == "_" {
		g.emitCExpr(e.Bind, goDest{})
		return
	}
	if is, isData := g.isInlined(e); is {
		outer := g.isRead
		g.isRead = map[string]bool{}
		value := inlined{goValue: g.cexpr(e.Bind), reads: g.isRead, isData: isData}
		g.isRead = outer
		if len(value.code) < longest {
			g.inlined[e.Sym] = value
			return
		}
	}
	name, ty := g.local(e.Sym), g.goType(e.Scheme.Ty)
	if takesStatements(e.Bind) && g.flow.variables[e.Sym].staysAny() {
		inAny := name + "_any"
		g.w("var %s any", inAny)
		g.mark(goMark{name: inAny, or: name})
		g.emitCExpr(e.Bind, assignTo(inAny, goAny))
		g.define(e.Sym, goValue{inAny, goAny}, ty, true)
		return
	}
	if takesStatements(e.Bind) {
		g.variables[e.Sym] = ty
		g.w("var %s %s", name, ty)
		g.declared(name)
		g.emitCExpr(e.Bind, assignTo(name, ty))
		g.share(e.Sym)
		return
	}
	g.define(e.Sym, g.cexpr(e.Bind), ty, true)
	if c, ok := e.Bind.(ir.CAtom); ok {
		g.sameAs(e.Sym, c.A)
	}
}

// sameAs notes that a variable has the value of an atom, which can be in an any already.
func (g *goGen) sameAs(s *symbol.Symbol, a ir.Atom) {
	if v, ok := a.(ir.AVar); ok && g.inAny[v.Sym] != "" && g.variables[s] == g.variables[v.Sym] {
		g.inAny[s], g.depthOf[s] = g.inAny[v.Sym], g.depthOf[v.Sym]
	}
}

// inlined is the value of a variable that the generated code does not have, and the variables that it
// reads. They count as read once the value is used. If isData is set, the value only consists of
// literals and constructors, so that Go can have it ready when the program starts.
type inlined struct {
	goValue
	reads  map[string]bool
	isData bool
}

// longest is how long the code of something is at most that is not put into a variable. Otherwise a
// sum of a thousand numbers would be one expression.
const longest = 500

// isInlined reports whether the value of a let stands where it is used, and not in a variable of its
// own. That is so for steps which have no name in the source. Nothing can happen while they are
// worked out, so it makes no difference when that is. isData is as above.
func (g *goGen) isInlined(e ir.ELet) (is, isData bool) {
	if g.mentions[e.Sym] != 1 || !strings.HasPrefix(e.Sym.Name, "_") || len(e.Scheme.Params) > 0 {
		return false, false
	}
	switch c := e.Bind.(type) {
	case ir.CBinop:
		return c.Num == nil && c.Op != "Div" && c.Op != "Mod" && c.Op != "Cons" && c.Op != "Concat", false
	case ir.CUnaryMinus:
		return c.Num == nil, isNegative(c)
	case ir.CFieldAccess, ir.CPosition, ir.CSameCtor:
		return true, false
	case ir.CCall:
		return c.Sym.Kind == symbol.Constructor, g.areData(c.Args)
	case ir.CTuple:
		return true, g.areData(c.Items)
	case ir.CList:
		return len(c.Items) <= mostNested, g.areData(c.Items)
	case ir.CRecord:
		values := make([]ir.Atom, len(c.Fields))
		for i, f := range c.Fields {
			values[i] = f.Value
		}
		return true, g.areData(values)
	}
	return false, false
}

// areData reports whether some values only consist of literals and constructors.
func (g *goGen) areData(atoms []ir.Atom) bool {
	return !slices.ContainsFunc(atoms, func(a ir.Atom) bool {
		switch a := a.(type) {
		case ir.AFunc:
			return true
		case ir.AVar:
			return a.Sym.Kind != symbol.Constructor && !g.inlined[a.Sym].isData
		}
		return false
	})
}

// isNegative reports whether something is a negative number in the source. A zero does not become
// one: Go would make 0.0 of -0.0.
func isNegative(c ir.CUnaryMinus) bool {
	return isLiteral(c.Expr) && c.Expr != ir.Atom(ir.AInt{}) && c.Expr != ir.Atom(ir.AFloat{})
}

// isVariable reports whether something is a variable of the generated code.
func (g *goGen) isVariable(s *symbol.Symbol) bool {
	_, isInlined := g.inlined[s]
	return !isInlined && s.Kind != symbol.Constructor
}

// takesStatements reports whether a complex expression becomes statements, in both
// languages, and is no expression.
func takesStatements(c ir.CExpr) bool {
	switch c.(type) {
	case ir.CIf, ir.CMatch, ir.CBlock, ir.CAssert:
		return true
	}
	return false
}

// emitCExpr emits a complex expression as statements.
func (g *goGen) emitCExpr(c ir.CExpr, to goDest) {
	switch c := c.(type) {
	case ir.CIf:
		g.w("if %s {", bare(g.as(c.Cond, "bool")))
		g.indent++
		g.emitExpr(c.Then, to)
		g.indent--
		if to.isReturn { // the other branch does not come after this one
			g.w("}")
			g.emitExpr(c.Else, to)
			return
		}
		g.w("} else {")
		g.indent++
		g.emitExpr(c.Else, to)
		g.indent--
		g.w("}")
	case ir.CMatch:
		g.emitMatch(c, to)
	case ir.CBlock:
		g.w("{")
		g.indent++
		g.emitExpr(c.Body, to)
		g.indent--
		g.w("}")
	case ir.CAssert:
		values := ""
		for _, value := range c.Values {
			text := g.as(value, "string")
			if c.AreTexts {
				text = "rexQuoted(" + text + ")"
			}
			values += ", " + text
		}
		g.w("rexAssert(%s, %q%s)", bare(g.as(c.Expr, "bool")), c.At, values)
		g.result(goUnit, to)
	default:
		g.result(g.cexpr(c), to)
	}
}

// cexpr returns a complex expression that takes no statements for its result. It can emit some for
// what is needed before.
func (g *goGen) cexpr(c ir.CExpr) goValue {
	switch c := c.(type) {
	case ir.CAtom:
		return g.value(c.A)
	case ir.CCall:
		s := g.signature(c.Callee)
		return g.call(c.Callee, g.arguments(c.Args, s), s)
	case ir.CPartial:
		return g.partial(c.Callee, c.Args)
	case ir.CApp:
		return goValue{fmt.Sprintf("%s(%s)", g.as(c.Func, goFunction), g.as(c.Arg, goAny)), goAny}
	case ir.CBinop:
		return g.binop(c)
	case ir.CUnaryMinus:
		if c.Num != nil {
			return goValue{fmt.Sprintf("%s.neg(%s)", g.dict(c.Num), g.as(c.Expr, goAny)), goAny}
		}
		ty := g.goType(c.Ty)
		switch n := c.Expr.(type) {
		case ir.AInt:
			return g.value(ir.AInt{Value: -n.Value})
		case ir.AFloat:
			if isNegative(c) {
				return g.value(ir.AFloat{Value: -n.Value})
			}
		}
		operand := g.as(c.Expr, ty)
		if g.isConstant(c.Expr) {
			operand = notConstant(operand)
		}
		return goValue{"(-" + operand + ")", ty}
	case ir.CLambda:
		return g.lambda(c)
	case ir.CRecord:
		record := g.of[c.Type]
		values := make([]string, len(c.Fields))
		for i, f := range c.Fields {
			field := record.ctors[0].field(f.Name)
			values[i] = fmt.Sprintf("%s: %s", field.name, g.as(f.Value, field.ty))
		}
		return record.ctors[0].make(values)
	case ir.CFieldAccess:
		record := g.of[c.Type]
		field := record.ctors[0].field(c.Field)
		return goValue{g.operand(c.Record, record.ctors[0].value) + "." + field.name, field.ty}
	case ir.CRecordUpdate:
		return g.recordUpdate(c)
	case ir.CList:
		if len(c.Items) > mostNested {
			items := make([]string, len(c.Items))
			for i, item := range c.Items {
				items[i] = g.as(item, goAny)
			}
			return goValue{"rexListOf(" + g.array(items, g.areData(c.Items)) + ")", goList}
		}
		list := "(*RexList)(nil)"
		for _, item := range slices.Backward(c.Items) {
			list = fmt.Sprintf("&RexList{Head: %s, Tail: %s}", g.as(item, goAny), list)
		}
		return goValue{list, goList}
	case ir.CTuple:
		g.tuples[len(c.Items)] = true
		items := make([]string, len(c.Items))
		for i, item := range c.Items {
			items[i] = g.as(item, goAny)
		}
		name := goTupleName(len(c.Items))
		return goValue{name + "{" + strings.Join(items, ", ") + "}", name}
	case ir.CStringInterp:
		if len(c.Parts) == 0 {
			return goValue{`""`, "string"}
		}
		parts := make([]string, len(c.Parts))
		for i, p := range c.Parts {
			parts[i] = g.as(p, "string")
		}
		return goValue{"(" + strings.Join(parts, " + ") + ")", "string"}
	case ir.CPosition:
		of := g.of[ir.TypeOf(c.Value).(types.TCon).Sym]
		return goValue{"int64(" + g.position(c.Value, of) + ")", "int64"}
	case ir.CSameCtor:
		of := g.of[ir.TypeOf(c.Left).(types.TCon).Sym]
		return goValue{fmt.Sprintf("(%s == %s)", g.position(c.Left, of), g.position(c.Right, of)), "bool"}
	}
	panic(fmt.Sprintf("unknown expression %T", c))
}

// array returns an array of many values. Go takes very long to compile a function that makes thousands
// of them. Data is no code, and other values are made in functions of which each makes some.
func (g *goGen) array(items []string, isData bool) string {
	const inOne = 100
	all := "[]any{" + strings.Join(items, ", ") + "}"
	if isData {
		g.data = append(g.data, all)
		return fmt.Sprintf("rexData%d", len(g.data))
	} else if made := slices.IndexFunc(items, func(item string) bool { return strings.HasSuffix(item, "}") }); made < 0 || len(items) <= inOne {
		return all
	}
	name := g.fresh()
	g.w("%s := make([]any, %d)", name, len(items))
	for i, item := range items {
		if i%inOne == 0 {
			g.w("func() {")
		}
		g.w("\t%s[%d] = %s", name, i, item)
		if i%inOne == inOne-1 || i == len(items)-1 {
			g.w("}()")
		}
	}
	return name
}

// position returns the number of a value's constructor, as some kind of integer.
func (g *goGen) position(a ir.Atom, of *goType) string {
	switch of.kind {
	case goNumber:
		return g.as(a, of.name)
	case goInterface:
		return fmt.Sprintf("%s.tag%s()", g.operand(a, of.name), of.name)
	}
	return "0" // there is only one
}

// captured returns what emit writes.
func (g *goGen) captured(emit func()) string {
	outer := g.buf
	g.buf = &strings.Builder{}
	emit()
	text := g.buf.String()
	g.buf = outer
	return text
}

// indented returns what emit writes, followed by the space that the next line starts with.
func (g *goGen) indented(emit func()) string {
	g.indent++
	text := g.captured(emit)
	g.indent--
	return text + strings.Repeat("\t", g.indent)
}

// lambda returns a function value.
func (g *goGen) lambda(c ir.CLambda) goValue {
	outer := g.loops
	g.loops = nil
	defer func() { g.loops = outer }()
	return goValue{g.lambdaFrom(c, 0), goFunction}
}

// lambdaFrom returns the function that takes the parameters from the i-th on, one by one. Each comes
// as an any, and the body sees it as what it is.
func (g *goGen) lambdaFrom(c ir.CLambda, i int) string {
	p := c.Params[i]
	name, ty := g.local(p.Sym), g.goType(p.Ty)
	g.variables[p.Sym] = ty
	param := name
	if ty != goAny && name != "_" {
		param = name + "_any" // as define calls it
	}
	g.depth++
	defer func() { g.depth-- }()
	return fmt.Sprintf("func(%s any) any {\n", param) + g.indented(func() {
		if param != name {
			g.define(p.Sym, goValue{param, goAny}, ty, false)
		}
		if i < len(c.Params)-1 {
			g.w("return %s", g.lambdaFrom(c, i+1))
		} else {
			g.emitExpr(c.Body, returnAs(goAny))
		}
	}) + "}"
}

// ---------------------------------------------------------------------------
// Calls
// ---------------------------------------------------------------------------

// goBuiltins are the functions of the runtime for what exists without an import.
var goBuiltins = map[*symbol.Symbol]string{
	symbol.ShowInt:   "rex_showInt",
	symbol.ShowFloat: "rex_showFloat",
	symbol.Error:     "rex_error",
	symbol.Todo:      "rex_todo",
}

// signature returns the type that a known function has in Go.
func (g *goGen) signature(c ir.Callee) goSignature {
	switch {
	case c.Sym.Kind == symbol.Constructor:
		ctor := g.ctors[c.Sym]
		s := goSignature{params: make([]string, len(ctor.fields)), result: ctor.of.ty()}
		for i, f := range ctor.fields {
			s.params[i] = f.ty
		}
		return s
	case c.Of != nil && g.traits[c.Sym.Owner] == nil: // fromInt, the only method of Num
		return goSignature{params: []string{"int64"}, result: goAny}
	case c.Sym.Kind == symbol.Builtin:
		return g.signatureOf(nil, core.Builtins[c.Sym].Ty, 1)
	}
	return g.signatures[c.Sym]
}

// arguments returns arguments for a known function, in the types that it wants.
func (g *goGen) arguments(args []ir.Atom, of goSignature) []string {
	list := make([]string, len(args))
	for i, arg := range args {
		list[i] = g.as(arg, of.params[i])
	}
	return list
}

// call returns the call of a known function with all its arguments, as arguments returns them.
func (g *goGen) call(c ir.Callee, args []string, of goSignature) goValue {
	if c.Sym == symbol.Not {
		return goValue{"(!" + args[0] + ")", of.result}
	}
	if c.Sym.Kind == symbol.Constructor {
		ctor := g.ctors[c.Sym]
		for i, arg := range args {
			args[i] = fmt.Sprintf("%s: %s", ctor.fields[i].name, arg)
		}
		return ctor.make(args)
	}
	dicts := make([]string, len(c.Dicts))
	for i, d := range c.Dicts {
		dicts[i] = g.dict(d)
	}
	if c.Sym == symbol.Error || c.Sym == symbol.Todo {
		args = append(args, strconv.Quote(c.At))
	}
	return goValue{fmt.Sprintf("%s(%s)", g.function(c), strings.Join(slices.Concat(dicts, args), ", ")), of.result}
}

// function returns the Go function for a known function that is no constructor.
func (g *goGen) function(c ir.Callee) string {
	switch {
	case c.Of != nil && g.traits[c.Sym.Owner] == nil: // of Num
		return g.dict(c.Of) + "." + identifier(c.Sym.Name)
	case c.Of != nil:
		return g.dict(c.Of) + "." + goMethodName(c.Sym)
	case goBuiltins[c.Sym] != "":
		return goBuiltins[c.Sym]
	case c.Sym.Kind == symbol.Local:
		return g.read(c.Sym)
	}
	return g.names[c.Sym]
}

// partial returns a known function with some of its arguments, or none yet, as a function value.
func (g *goGen) partial(c ir.Callee, args []ir.Atom) goValue {
	s := g.signature(c)
	if c.Params == 1 && len(c.Dicts) == 0 && c.Sym.Kind != symbol.Constructor && s.String() == goFunction {
		return goValue{g.function(c), goFunction} // it already is one
	}
	missing := make([]string, c.Params-len(args))
	for _, arg := range args { // what stands in the function would be worked out each time
		if v, ok := arg.(ir.AVar); ok && v.Sym.Kind == symbol.Local && !g.isVariable(v.Sym) {
			value := g.value(v)
			delete(g.inlined, v.Sym)
			g.variables[v.Sym] = value.ty
			g.w("var %s %s = %s", g.local(v.Sym), value.ty, value.code)
			g.declared(g.local(v.Sym))
		}
	}
	if len(missing) > 0 { // they stand in a function
		g.depth++
		defer func() { g.depth-- }()
	}
	list := g.arguments(args, s)
	for i := range missing {
		missing[i] = fmt.Sprintf("a%d", i)
		list = append(list, goValue{missing[i], goAny}.as(s.params[len(args)+i]))
	}
	return goLambda(missing, g.call(c, list, s))
}

// goLambda returns a function value that takes parameters one by one, or the result itself if there
// are none.
func goLambda(params []string, result goValue) goValue {
	for _, p := range slices.Backward(params) {
		result = goValue{fmt.Sprintf("func(%s any) any { return %s }", p, result.as(goAny)), goFunction}
	}
	return result
}

// ---------------------------------------------------------------------------
// Operators
// ---------------------------------------------------------------------------

func (g *goGen) binop(c ir.CBinop) goValue {
	if c.Op == "Cons" {
		return goValue{fmt.Sprintf("&RexList{Head: %s, Tail: %s}", g.as(c.Left, goAny), g.as(c.Right, goList)), goList}
	}
	ty := g.goType(ir.TypeOf(c.Left))
	left, right := g.as(c.Left, ty), g.as(c.Right, ty)
	// Go's operator does what the one of Rex does
	operator := func(op, result string) goValue { return goValue{fmt.Sprintf("(%s %s %s)", left, op, right), result} }
	arithmetic := func(op, method string) goValue {
		if c.Num != nil {
			operands := []string{left, right}
			if c.Op == "Div" {
				operands = append(operands, strconv.Quote(c.At))
			}
			return goValue{fmt.Sprintf("%s.%s(%s)", g.dict(c.Num), method, strings.Join(operands, ", ")), goAny}
		}
		isZero := c.Right == ir.Atom(ir.AInt{}) || c.Right == ir.Atom(ir.AFloat{})
		if g.isConstant(c.Right) && (g.isConstant(c.Left) || op == "/" && isZero) {
			right = notConstant(right)
		}
		return operator(op, ty)
	}
	switch c.Op {
	case "Add":
		return arithmetic("+", "add")
	case "Sub":
		return arithmetic("-", "sub")
	case "Mul":
		product := arithmetic("*", "mul")
		if ty == "float64" {
			// Otherwise Go may compute a * b + c in one step, without rounding the product. That gives
			// another result on some processors
			product.code = "float64" + product.code
		}
		return product
	case "Div":
		if ty == "int64" && !isNotZero(c.Right) {
			return goValue{fmt.Sprintf("rexDiv(%s, %s, %q)", left, right, c.At), ty}
		}
		return arithmetic("/", "div")
	case "Mod":
		if !isNotZero(c.Right) {
			return goValue{fmt.Sprintf("rexMod(%s, %s, %q)", left, right, c.At), ty}
		}
		return arithmetic("%", "")
	case "Eq":
		return operator("==", "bool")
	case "Neq":
		return operator("!=", "bool")
	case "Lt":
		return operator("<", "bool")
	case "Gt":
		return operator(">", "bool")
	case "Leq":
		return operator("<=", "bool")
	case "Geq":
		return operator(">=", "bool")
	case "Concat":
		return operator("+", ty)
	}
	panic("unknown operator " + c.Op)
}

// recordUpdate emits the statements that copy a record and change the copy, and returns that.
func (g *goGen) recordUpdate(c ir.CRecordUpdate) goValue {
	of := g.of[c.Updates[0].Types[0]]
	copied, result := g.copyRecord(g.value(c.Record), of)
	for _, u := range c.Updates {
		g.updateField(copied, u)
	}
	return result
}

// copyRecord emits a copy of a record. It returns the variable that has it, and the value that it is.
func (g *goGen) copyRecord(record goValue, of *goType) (string, goValue) {
	name := g.fresh()
	if of.kind == goStruct {
		g.w("%s := %s", name, record.as(of.ctors[0].value))
		return name, goValue{name, of.name}
	}
	g.w("%s := *%s", name, record.as(of.ctors[0].value))
	return name, goValue{"&" + name, of.ty()}
}

// updateField emits the change of a field of a record that is in a variable. The records on the path
// to the field are copied too.
func (g *goGen) updateField(record string, u ir.FieldUpdate) {
	field := g.of[u.Types[0]].ctors[0].field(u.Path[0])
	place := goValue{record + "." + field.name, field.ty}
	if len(u.Path) == 1 {
		g.w("%s = %s", place.code, g.as(u.Value, field.ty))
		return
	}
	inner, value := g.copyRecord(place, g.of[u.Types[1]])
	g.updateField(inner, ir.FieldUpdate{Path: u.Path[1:], Types: u.Types[1:], Value: u.Value})
	g.w("%s = %s", place.code, value.code)
}

// ---------------------------------------------------------------------------
// Atoms
// ---------------------------------------------------------------------------

var goUnit = goValue{"nil", goAny}

// as returns an atom as a value of a certain Go type. If it came out of an any, it goes into others as that.
func (g *goGen) as(a ir.Atom, ty string) string {
	if v, ok := a.(ir.AVar); ok && ty == goAny && g.inAny[v.Sym] != "" {
		g.isRead[g.inAny[v.Sym]] = true
		return g.inAny[v.Sym]
	}
	return g.value(a).as(ty)
}

// operand returns an atom as an expression that has exactly a certain Go type, and that a field or a
// method can follow. What as returns can also be something that Go would convert.
func (g *goGen) operand(a ir.Atom, ty string) string {
	code := g.as(a, ty)
	if v, ok := a.(ir.AVar); ok && !g.isVariable(v.Sym) && strings.HasSuffix(code, "}") {
		return fmt.Sprintf("(%s)(%s)", ty, code)
	}
	return code
}

// value returns an atom, with the type that it has where it comes from. If that is any, its Rex type
// can say more.
func (g *goGen) value(a ir.Atom) goValue {
	switch a := a.(type) {
	case ir.AInt:
		return goValue{fmt.Sprintf("int64(%d)", a.Value), "int64"}
	case ir.AFloat:
		return goValue{fmt.Sprintf("float64(%g)", a.Value), "float64"}
	case ir.AString:
		return goValue{fmt.Sprintf("%q", a.Value), "string"}
	case ir.ABool:
		return goValue{fmt.Sprint(a.Value), "bool"}
	case ir.AUnit:
		return goUnit
	case ir.AFunc:
		return g.partial(a.Callee, nil)
	case ir.AVar:
		switch a.Sym.Kind {
		case symbol.Local:
			if value, ok := g.inlined[a.Sym]; ok {
				maps.Copy(g.isRead, value.reads)
				return value.goValue
			}
			if ty := g.variables[a.Sym]; g.isKept(a.Sym) {
				g.isRead[g.inAny[a.Sym]] = true
				return goValue{goValue{g.inAny[a.Sym], goAny}.as(ty), ty}
			}
			return goValue{g.read(a.Sym), g.variables[a.Sym]}
		case symbol.Constructor:
			return g.ctors[a.Sym].make(nil)
		}
		return goValue{g.names[a.Sym], g.variables[a.Sym]}
	}
	panic(fmt.Sprintf("unknown atom %T", a))
}

// isKept reports whether a function value keeps a variable for later that is in an any too, and is a struct.
// Then it keeps the any, which is smaller.
func (g *goGen) isKept(s *symbol.Symbol) bool {
	return g.inAny[s] != "" && g.depth > g.depthOf[s] && g.isStruct(g.variables[s])
}

// isConstant reports whether Go knows the number that an atom becomes.
func (g *goGen) isConstant(a ir.Atom) bool {
	v, ok := a.(ir.AVar)
	return isLiteral(a) || ok && g.inlined[v.Sym].isData
}

func isLiteral(a ir.Atom) bool {
	switch a.(type) {
	case ir.AInt, ir.AFloat:
		return true
	}
	return false
}

// isNotZero reports whether something is an Int in the source that one can divide by.
func isNotZero(a ir.Atom) bool {
	n, ok := a.(ir.AInt)
	return ok && n.Value != 0
}

// notConstant returns a number that Go does not know when it compiles the program. What Go
// works out then is something else: it has no -0.0, and rejects division by zero and results
// that are too large.
func notConstant(literal string) string { return "rexNumber(" + literal + ")" }
