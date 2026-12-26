package codegen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file translates functions, dictionaries and expressions to JavaScript. A function of
// Rex that is used as a value takes one argument and returns the next one, until all
// arguments are there.
//
// What may wait for a message is a generator (ir.Waiting). If a function value may wait for its last argument, $fn makes it of
// the generator.

// jsDest says what happens with the value of an expression: it is returned, or a variable
// gets it, or nothing. Then the expression only runs because of what it does.
type jsDest struct {
	isReturn bool
	variable string
}

// result emits a value.
func (g *jsGen) result(value string, to jsDest) {
	switch {
	case to.isReturn:
		g.w("return %s;", value)
	case to.variable != "":
		g.w("%s = %s;", to.variable, value)
	case value != "undefined":
		g.w("void %s;", value)
	}
}

// ---------------------------------------------------------------------------
// Dictionaries
// ---------------------------------------------------------------------------

// jsMethodName returns what a method of a trait is called in a dictionary.
func jsMethodName(method *symbol.Symbol) string { return "m_" + identifier(method.Name) }

// jsParams returns names for what a method of a dictionary gets.
func jsParams(m ir.MethodSlot) []string {
	var names []string
	for i := range m.Scheme.Constraints[1:] {
		names = append(names, fmt.Sprintf("d%d", i))
	}
	for i := range m.Params {
		names = append(names, fmt.Sprintf("a%d", i))
	}
	return names
}

// emitNever emits the dictionary of a trait for a type without values.
func (g *jsGen) emitNever(t ir.DTrait) {
	g.w("const %s = {", g.never[t.Sym])
	for _, m := range t.Methods {
		stop := fmt.Sprintf("{ $error(%s); }", jsString(noValueMessage(m.Sym)))
		if m.Params == 0 { // mentioning it is no call yet
			stop = "() => " + stop
		}
		g.w("  %s: () => %s,", jsMethodName(m.Sym), stop)
	}
	g.w("};\n")
}

// emitImpl emits the class of the dictionaries of an impl. They hold what the impl needs.
func (g *jsGen) emitImpl(impl *ir.Impl) {
	needs, fields, sets := []string{}, []string{}, ""
	for i := range impl.Decl.Scheme.Constraints {
		needs = append(needs, fmt.Sprintf("n%d", i))
		fields = append(fields, "this."+needs[i])
		sets += fmt.Sprintf(" %s = %s;", fields[i], needs[i])
	}
	g.w("class %s {", g.impls[impl])
	if len(needs) > 0 {
		g.w("  constructor(%s) {%s }", strings.Join(needs, ", "), sets)
	}
	for i, m := range g.traits[impl.Decl.Trait].Methods {
		params, f := jsParams(m), g.funcs[impl.Methods[i]]
		more := make([]string, len(f.Params)-m.Params)
		for j := range more {
			more[j] = fmt.Sprintf("more%d", j)
		}
		star := "" // if the method may wait, it is a generator in all impls
		if waits := f.Waits && len(more) == 0; m.Waits && !waits {
			star = "*"
		}
		if star == "" && len(needs)+len(more) == 0 { // a call takes less stack without one in between
			g.w("  %s = %s;", jsMethodName(m.Sym), g.names[f.Sym])
			continue
		}
		g.w("  %s%s(%s) { return %s; }", star, jsMethodName(m.Sym), strings.Join(params, ", "),
			jsLambda(more, fmt.Sprintf("%s(%s)", g.names[f.Sym], strings.Join(slices.Concat(fields, params, more), ", ")), f.Waits))
	}
	g.w("}\n")
}

// newDict returns an expression that makes a dictionary.
func (g *jsGen) newDict(d ir.DictDef) string {
	if d.Impl == nil {
		switch d.Type {
		case symbol.Int:
			return "$intNum"
		case symbol.Float:
			return "$floatNum"
		}
		return g.never[d.Trait]
	}
	return fmt.Sprintf("new %s(%s)", g.impls[d.Impl], strings.Join(g.dictNames(d.Needs), ", "))
}

// dict returns the name of a dictionary.
func (g *jsGen) dict(d *symbol.Symbol) string {
	if name := g.names[d]; name != "" {
		return name
	}
	return g.local(d)
}

func (g *jsGen) dictNames(dicts []*symbol.Symbol) []string {
	names := make([]string, len(dicts))
	for i, d := range dicts {
		names[i] = g.dict(d)
	}
	return names
}

// ---------------------------------------------------------------------------
// Functions
// ---------------------------------------------------------------------------

// param returns the name of a parameter. Two cannot have the same.
func (g *jsGen) param(s *symbol.Symbol, i int) string {
	if s.Name == "_" {
		return fmt.Sprintf("_%d", i)
	}
	return g.local(s)
}

// inFunction emits the statements of a function. No loop around it is one for them. waits says that the function is a
// generator.
func (g *jsGen) inFunction(waits bool, emit func()) {
	outer, outerWaits := g.loops, g.waits
	g.loops, g.waits = nil, waits
	g.indent++
	emit()
	g.indent--
	g.loops, g.waits = outer, outerWaits
}

// functionWord starts a function, or a generator if it may wait for a message. What calls a generator yields it, see
// jsActors.
func functionWord(waits bool) string {
	if waits {
		return "function*"
	}
	return "function"
}

// emitFuncs emits functions that can jump to each other, at top level or in a function.
func (g *jsGen) emitFuncs(group *ir.FuncGroup) {
	top := group.Funcs[0].Sym.Kind != symbol.Local
	if top {
		g.startFunction()
	}
	names := make([]string, len(group.Funcs))
	for i, f := range group.Funcs {
		if names[i] = g.names[f.Sym]; !top {
			names[i] = g.local(f.Sym)
		}
	}
	if len(group.Funcs) == 1 {
		g.emitFunction(names[0], group.Funcs[0], group.Loop)
	} else {
		l := &loop{funcs: group.Funcs, which: "which", label: g.label("loop")}
		shared := []string{l.which}
		for _, f := range group.Funcs {
			params := len(f.Dicts) + len(f.Params)
			for len(shared) <= params {
				shared = append(shared, fmt.Sprintf("next%d", len(shared)-1))
			}
			l.next = append(l.next, shared[1:params+1:params+1])
		}
		name := g.unique("$loop_" + strings.TrimPrefix(names[0], "$"))
		waits := group.Funcs[0].Waits // all of them, since each can go on with the others
		g.w("%s %s(%s) {", functionWord(waits), name, strings.Join(shared, ", "))
		g.inFunction(waits, func() { g.emitLoop(l, true) })
		g.w("}")
		for i := range group.Funcs {
			params := strings.Join(l.next[i], ", ")
			g.w("function %s(%s) { return %s(%s); }", names[i], params, name, strings.Join(slices.Concat([]string{fmt.Sprint(i)}, l.next[i]), ", "))
		}
	}
	if top {
		g.w("")
	}
}

func (g *jsGen) emitFunction(name string, f *ir.Func, isLoop bool) {
	l := &loop{funcs: []*ir.Func{f}, next: [][]string{nil}}
	var list []string
	for i, p := range paramsOf(f) {
		name, next := g.param(p.sym, i), ""
		if isLoop && !p.fixed && p.sym.Name != "_" {
			name += "_next"
			next = name
		}
		list = append(list, name)
		l.next[0] = append(l.next[0], next)
	}
	g.w("%s %s(%s) {", functionWord(f.Waits), name, strings.Join(list, ", "))
	g.inFunction(f.Waits, func() {
		for _, d := range f.Entry {
			g.emitNewDict(d)
		}
		if isLoop {
			l.label = g.label("loop")
			g.emitLoop(l, true)
		} else {
			g.emitExpr(f.Body, jsDest{isReturn: true})
		}
	})
	g.w("}")
}

// label returns a name for a label. Labels cannot clash with anything else.
func (g *jsGen) label(what string) string {
	g.labels++
	return fmt.Sprintf("%s%d", what, g.labels)
}

// emitJoined emits code that ends by going on with one of some functions, and after that
// the functions.
func (g *jsGen) emitJoined(body ir.Expr, group *ir.FuncGroup) {
	l := &loop{funcs: group.Funcs, label: g.label("loop"), enter: g.label("enter"), isBlock: !isOnePath(body, group.Funcs)}
	var variables []string
	if len(group.Funcs) > 1 {
		l.which = g.local(symbol.NewLocal("which", group.Funcs[0].Sym.At))
		variables = append(variables, l.which)
	}
	for _, f := range group.Funcs {
		var next []string
		for _, p := range paramsOf(f) {
			name := ""
			if p.sym.Name != "_" {
				name = g.local(p.sym) + "_next"
				variables = append(variables, name)
			}
			next = append(next, name)
		}
		l.next = append(l.next, next)
	}
	if len(variables) > 0 {
		g.w("let %s;", strings.Join(variables, ", "))
	}
	g.loops = append(g.loops, l)
	if l.isBlock {
		g.w("%s: {", l.enter)
		g.indent++
	}
	g.emitExpr(body, jsDest{isReturn: true})
	if l.isBlock {
		g.indent--
		g.w("}")
	}
	g.loops = g.loops[:len(g.loops)-1]
	l.enter = ""
	for i, f := range group.Funcs {
		g.emitParams(l, i, true)
		for _, d := range f.Entry {
			g.emitNewDict(d)
		}
	}
	g.emitLoop(l, group.Loop)
}

// emitParams gives the parameters of a function in a loop their values for this turn. Those
// that stay the same get them before the first one.
func (g *jsGen) emitParams(l *loop, i int, fixed bool) {
	for j, p := range paramsOf(l.funcs[i]) {
		if next := l.next[i][j]; next != "" && p.sym.Name != "_" && p.fixed == fixed {
			g.w("const %s = %s;", g.local(p.sym), next)
			if fixed {
				l.next[i][j] = ""
			}
		}
	}
}

// emitLoop emits the functions of a loop. If they do not jump to each other, only one of
// them runs, and once.
func (g *jsGen) emitLoop(l *loop, repeats bool) {
	emit := func() {
		if l.which != "" {
			g.w("switch (%s) {", l.which)
		}
		for i, f := range l.funcs {
			if i == len(l.funcs)-1 && l.which != "" {
				g.w("default: {")
			} else if l.which != "" {
				g.w("case %d: {", i)
			}
			g.emitParams(l, i, false)
			g.emitExpr(f.Body, jsDest{isReturn: true})
			if l.which != "" {
				g.w("}")
			}
		}
		if l.which != "" {
			g.w("}")
		}
	}
	if !repeats {
		g.w("{")
		g.indent++
		emit()
		g.indent--
		g.w("}")
		return
	}
	outer := g.buf
	g.buf = &strings.Builder{}
	g.loops = append(g.loops, l)
	g.indent++
	emit()
	g.indent--
	g.loops = g.loops[:len(g.loops)-1]
	turn := g.buf.String()
	g.buf = outer
	label := ""
	if l.labeled {
		label = l.label + ": "
	}
	g.w("%sfor (;;) {", label)
	g.buf.WriteString(turn)
	g.w("}")
}

// emitJump starts the next turn of a loop.
func (g *jsGen) emitJump(e ir.EJump) {
	args := slices.Concat(g.dictNames(e.Dicts), g.atoms(e.Args))
	variables, values, then, ok := jumpTo(g.loops, e.Sym, func(i int) string { return args[i] })
	if !ok {
		panic("a jump to " + e.Sym.Name + ", which is in no loop")
	}
	for i, v := range variables {
		g.w("%s = %s;", v, values[i])
	}
	if then != "" {
		g.w("%s;", then)
	}
}

func (g *jsGen) emitNewDict(d ir.DictDef) {
	g.w("const %s = %s;", g.local(d.Sym), g.newDict(d))
}

func (g *jsGen) emitConst(d ir.DConst) {
	g.startFunction()
	if d.Waits || len(g.late) > 0 { // see emitLateConstants
		g.late = append(g.late, d)
		if d.Sym.Name != "_" {
			g.w("let %s;\n", g.names[d.Sym])
		}
		return
	}
	start := ""
	if d.Sym.Name != "_" {
		start = fmt.Sprintf("const %s = ", g.names[d.Sym])
	}
	if value, simple := g.simpleConst(d.Body); simple {
		if start != "" { // otherwise it does nothing
			g.w("%s%s;\n", start, value)
		}
		return
	}
	g.w("%s$constant(() => {", start)
	g.indent++
	g.emitExpr(d.Body, jsDest{isReturn: true})
	g.indent--
	g.w("});\n")
}

// emitLateConstants emits the function that works out the constants from the first one on that may wait for a message. No
// module can wait while it is loaded, so this happens before main or the tests, in the same task.
func (g *jsGen) emitLateConstants() {
	if len(g.late) == 0 {
		return
	}
	g.w("function* $constants() {")
	g.inFunction(true, func() {
		for _, d := range g.late {
			g.startFunction()
			to := jsDest{}
			if d.Sym.Name != "_" {
				to.variable = g.names[d.Sym]
			}
			if value, simple := g.simpleConst(d.Body); simple {
				if to.variable != "" {
					g.result(value, to)
				}
				continue
			}
			if d.Waits {
				g.w("{")
				g.indent++
				g.emitExpr(d.Body, to)
				g.indent--
				g.w("}")
				continue
			}
			start := "" // a plain function, which is faster
			if to.variable != "" {
				start = to.variable + " = "
			}
			g.w("%s(() => {", start)
			g.inFunction(false, func() { g.emitExpr(d.Body, jsDest{isReturn: true}) })
			g.w("})();")
		}
	})
	g.w("}\n")
}

// simpleConst returns the value of a constant if it is one expression that cannot fail.
func (g *jsGen) simpleConst(body ir.Expr) (string, bool) {
	switch e := body.(type) {
	case ir.EAtom:
		return g.atom(e.A), true
	case ir.EComplex:
		switch c := e.C.(type) {
		case ir.CPartial, ir.CLambda, ir.CRecord, ir.CList, ir.CTuple:
			return g.cexpr(c), true
		case ir.CCall:
			if c.Sym.Kind == symbol.Constructor {
				return g.cexpr(c), true
			}
		}
	}
	return "", false
}

// ---------------------------------------------------------------------------
// Expressions
// ---------------------------------------------------------------------------

// emitExpr emits an expression as statements.
func (g *jsGen) emitExpr(expr ir.Expr, to jsDest) {
	switch e := expr.(type) {
	case ir.EAtom:
		g.result(g.atom(e.A), to)
	case ir.EComplex:
		g.emitCExpr(e.C, to)
	case ir.ELet:
		g.emitLet(e, to)
	case ir.EFuncs:
		for _, group := range e.Groups {
			if group.Joined {
				g.emitJoined(e.Body, group)
				return
			}
			g.emitFuncs(group)
		}
		g.emitExpr(e.Body, to)
	case ir.ELetDict:
		g.emitNewDict(e.DictDef)
		g.emitExpr(e.Body, to)
	case ir.EJump:
		g.emitJump(e)
	default:
		panic(fmt.Sprintf("unknown expression %T", expr))
	}
}

func (g *jsGen) emitLet(e ir.ELet, to jsDest) {
	name := g.local(e.Sym)
	switch {
	case e.Sym.Name == "_":
		g.emitCExpr(e.Bind, jsDest{})
	case takesStatements(e.Bind):
		g.w("let %s;", name)
		g.emitCExpr(e.Bind, jsDest{variable: name})
	default:
		g.w("const %s = %s;", name, g.cexpr(e.Bind))
	}
	g.emitExpr(e.Body, to)
}

// emitCExpr emits a complex expression as statements.
func (g *jsGen) emitCExpr(c ir.CExpr, to jsDest) {
	switch c := c.(type) {
	case ir.CIf:
		g.w("if (%s) {", g.atom(c.Cond))
		g.indent++
		g.emitExpr(c.Then, to)
		g.indent--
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
			text := g.atom(value)
			if c.AreTexts {
				text = "$quoted(" + text + ")"
			}
			values += ", " + text
		}
		g.w("$assert(%s, %s%s);", g.atom(c.Expr), jsString(c.At), values)
		g.result("undefined", to)
	default:
		if to.isReturn {
			if f, generator, plain := g.waitsFor(c); f != "" {
				g.w("return %s.$gen ? $tail(%s) : %s;", f, generator, plain)
				return
			} else if generator != "" {
				g.w("return $tail(%s);", generator) // it takes the place of this function
				return
			}
		}
		g.result(g.cexpr(c), to)
	}
}

// waitsFor returns the generator for something that may wait for a message, or "". If that is a function value f, it may
// have none. plain is the call for that case.
func (g *jsGen) waitsFor(c ir.CExpr) (f, generator, plain string) {
	switch c := c.(type) {
	case ir.CCall:
		if c.Waits && !c.Sym.IsStd("Process", "receive") {
			generator = g.callStr(c.Callee, g.atoms(c.Args))
		}
	case ir.CApp:
		if ir.Waits(ir.TypeOf(c.Func), 1) {
			arg := g.atom(c.Arg)
			f = g.atom(c.Func)
			generator, plain = fmt.Sprintf("%s.$gen(%s)", f, arg), fmt.Sprintf("%s(%s)", f, arg)
		}
	}
	if generator != "" && !g.waits {
		panic("something waits for a message in a function that does not")
	}
	return f, generator, plain
}

// cexpr returns a complex expression that takes no statements.
func (g *jsGen) cexpr(c ir.CExpr) string {
	if f, generator, plain := g.waitsFor(c); f != "" {
		return fmt.Sprintf("(%s.$gen ? yield %s : %s)", f, generator, plain)
	} else if generator != "" {
		return "(yield " + generator + ")"
	}
	switch c := c.(type) {
	case ir.CAtom:
		return g.atom(c.A)
	case ir.CCall:
		if c.Waits { // a receive, which only has to stop if there is no message
			me := g.atom(c.Args[0])
			return fmt.Sprintf("($has(%s) ? $take(%s) : yield)", me, me)
		}
		return g.callStr(c.Callee, g.atoms(c.Args))
	case ir.CPartial:
		return g.partial(c.Callee, g.atoms(c.Args))
	case ir.CApp:
		return fmt.Sprintf("%s(%s)", g.atom(c.Func), g.atom(c.Arg))
	case ir.CBinop:
		return g.binop(c)
	case ir.CUnaryMinus:
		if c.Num != nil {
			return fmt.Sprintf("%s.neg(%s)", g.dict(c.Num), g.atom(c.Expr))
		}
		return fmt.Sprintf("(-%s)", g.atom(c.Expr))
	case ir.CLambda:
		return g.lambda(c)
	case ir.CRecord:
		fields := make([]string, len(c.Fields))
		for i, f := range c.Fields {
			fields[i] = fmt.Sprintf("%s: %s", jsField(f.Name), g.atom(f.Value))
		}
		return "{" + strings.Join(fields, ", ") + "}"
	case ir.CFieldAccess:
		return fmt.Sprintf("%s.%s", g.atom(c.Record), c.Field)
	case ir.CRecordUpdate:
		return g.recordUpdate(c)
	case ir.CList:
		if len(c.Items) > mostNested {
			return "$listOf([" + strings.Join(g.atoms(c.Items), ", ") + "])"
		}
		list := "null"
		for _, item := range slices.Backward(c.Items) {
			list = fmt.Sprintf(`{$tag: "Cons", head: %s, tail: %s}`, g.atom(item), list)
		}
		return list
	case ir.CTuple:
		return "[" + strings.Join(g.atoms(c.Items), ", ") + "]"
	case ir.CStringInterp:
		if len(c.Parts) == 0 {
			return `""`
		}
		return "(" + strings.Join(g.atoms(c.Parts), " + ") + ")"
	case ir.CPosition:
		return fmt.Sprintf("%s[%s.$tag]", g.positionsOf(ir.TypeOf(c.Value)), g.operand(c.Value))
	case ir.CSameCtor:
		return fmt.Sprintf("(%s.$tag === %s.$tag)", g.operand(c.Left), g.operand(c.Right))
	}
	panic(fmt.Sprintf("unknown expression %T", c))
}

func (g *jsGen) lambda(c ir.CLambda) string {
	params := make([]string, len(c.Params))
	for i, p := range c.Params {
		params[i] = "(" + g.param(p.Sym, i) + ") => "
	}
	waits := ir.Waits(c.Ty, len(c.Params))
	outer := g.buf
	g.buf = &strings.Builder{}
	g.inFunction(waits, func() { g.emitExpr(c.Body, jsDest{isReturn: true}) })
	body := fmt.Sprintf("{\n%s%s}", g.buf.String(), strings.Repeat("  ", g.indent))
	g.buf = outer
	if last := len(params) - 1; waits {
		params[last] = fmt.Sprintf("$fn(function* (%s) ", g.param(c.Params[last].Sym, last))
		body += ")"
	}
	return "(" + strings.Join(params, "") + body + ")"
}

// jsField returns a field of a record as a literal of an object has it. {__proto__: x} would not make a field.
func jsField(name string) string {
	if name == "__proto__" {
		return `["__proto__"]`
	}
	return name
}

func (g *jsGen) recordUpdate(c ir.CRecordUpdate) string {
	if !slices.ContainsFunc(c.Updates, func(u ir.FieldUpdate) bool { return len(u.Path) > 1 }) {
		text := "{..." + g.atom(c.Record)
		for _, u := range c.Updates {
			text += fmt.Sprintf(", %s: %s", jsField(u.Path[0]), g.atom(u.Value))
		}
		return text + "}"
	}
	// The records on the path to a field are copied too
	text := "(() => { const copy = {..." + g.atom(c.Record) + "};"
	for _, u := range c.Updates {
		at := "copy"
		for _, field := range u.Path[:len(u.Path)-1] {
			at += "." + field
			text += fmt.Sprintf(" %s = {...%s};", at, at)
		}
		text += fmt.Sprintf(" %s.%s = %s;", at, u.Path[len(u.Path)-1], g.atom(u.Value))
	}
	return text + " return copy; })()"
}

// ---------------------------------------------------------------------------
// Calls
// ---------------------------------------------------------------------------

// callStr returns the call of a known function with all its arguments.
func (g *jsGen) callStr(c ir.Callee, args []string) string {
	if ctor := g.ctors[c.Sym]; ctor != nil {
		return ctor.value(args) // it has some
	}
	name := g.function(c)
	if name == "" {
		return args[0]
	}
	if c.At != "" {
		args = append(args, jsString(c.At))
	}
	call := fmt.Sprintf("%s(%s)", name, strings.Join(slices.Concat(g.dictNames(c.Dicts), args), ", "))
	if g.returnsUnit[c.Sym] {
		return "(void " + call + ")"
	}
	return call
}

// function returns the JavaScript function for a known function that is no constructor. It
// is "" for one that returns its argument.
func (g *jsGen) function(c ir.Callee) string {
	if c.Of != nil && g.traits[c.Sym.Owner].Sym == nil { // of Num
		return g.dict(c.Of) + "." + identifier(c.Sym.Name)
	} else if c.Of != nil {
		return g.dict(c.Of) + "." + jsMethodName(c.Sym)
	}
	if name, ok := jsFunctionFor(c.Sym); ok {
		if name == "$try" && c.Waits {
			return "$tryWaiting"
		}
		return name
	}
	if c.Sym.Kind == symbol.Local {
		return g.local(c.Sym)
	}
	return g.names[c.Sym]
}

// partial returns a known function with some of its arguments as a function value.
func (g *jsGen) partial(c ir.Callee, args []string) string {
	if c.Params == 1 && len(c.Dicts) == 0 && c.Of == nil && c.At == "" && g.ctors[c.Sym] == nil && !g.returnsUnit[c.Sym] {
		if name := g.function(c); c.Waits {
			return "$fn(" + name + ")"
		} else if name != "" {
			return name // it already is one
		}
	}
	missing := make([]string, c.Params-len(args))
	for i := range missing {
		missing[i] = fmt.Sprintf("a%d", i)
	}
	return jsLambda(missing, g.callStr(c, slices.Concat(args, missing)), c.Waits)
}

// mostNestedFunctions is how many functions jsLambda writes inside each other. An engine reads such code with a
// function that calls itself, and it can do so when there is little stack left: when a decoder of a
// type with many fields runs for the first time, for example.
const mostNestedFunctions = 32

// jsLambda returns a function value that takes parameters one by one. If it waits, the result is a generator.
func jsLambda(params []string, result string, waits bool) string {
	if len(params) > 0 && strings.HasPrefix(result, "{") {
		result = "(" + result + ")"
	}
	if len(params) > mostNestedFunctions && !waits {
		return fmt.Sprintf("$oneByOne(%d, (%s) => %s)", len(params), strings.Join(params, ", "), result)
	}
	for i, p := range slices.Backward(params) {
		result = fmt.Sprintf("((%s) => %s)", p, result)
		if waits && i == len(params)-1 {
			result = "$fn" + result
		}
	}
	return result
}

// sharedValue returns the value of a constructor without arguments. The program makes one object
// for it, because some are needed very often, such as LT and Nothing. Nothing compares objects by
// identity, so it makes no difference that companion files make their own.
func (g *jsGen) sharedValue(s *symbol.Symbol) string {
	if g.names[s] == "" {
		g.global(s, jsDefinitionName(s))
		g.shared = append(g.shared, s)
	}
	return g.names[s]
}

// positionsOf returns an object that has the number of each constructor of a type. The program makes
// one for a type that needs it.
func (g *jsGen) positionsOf(ty types.Type) string {
	of := ty.(types.TCon).Sym
	if g.positions[of] == "" {
		g.positions[of] = g.unique("$positions_" + jsDefinitionName(of))
		g.counted = append(g.counted, of)
	}
	return g.positions[of]
}

// value returns the value that a constructor makes.
func (c *jsCtorInfo) value(args []string) string {
	fields := make([]string, 0, len(args)+1)
	if c.fields == nil {
		fields = append(fields, "$tag: "+jsString(c.name))
	}
	for i, arg := range args {
		if c.fields != nil {
			fields = append(fields, fmt.Sprintf("%s: %s", jsField(c.fields[i]), arg))
		} else {
			fields = append(fields, fmt.Sprintf("_%d: %s", i, arg))
		}
	}
	return "{" + strings.Join(fields, ", ") + "}"
}

// ---------------------------------------------------------------------------
// Operators
// ---------------------------------------------------------------------------

func (g *jsGen) binop(c ir.CBinop) string {
	left, right, ty := g.atom(c.Left), g.atom(c.Right), ir.TypeOf(c.Left)
	plain := func(op string) string { return fmt.Sprintf("(%s %s %s)", left, op, right) }
	isFloat := isType(ty, symbol.Float)
	if isType(ty, symbol.String) && core.Orders(c.Op) && !(isBelowSurrogates(c.Left) || isBelowSurrogates(c.Right)) {
		switch c.Op {
		case "Lt":
			return fmt.Sprintf("$less(%s, %s)", left, right)
		case "Gt":
			return fmt.Sprintf("$less(%s, %s)", right, left)
		case "Leq":
			return fmt.Sprintf("(!$less(%s, %s))", right, left)
		default:
			return fmt.Sprintf("(!$less(%s, %s))", left, right)
		}
	}
	arithmetic := func(op, method string) string {
		if c.Num != nil {
			operands := []string{left, right}
			if c.Op == "Div" {
				operands = append(operands, jsString(c.At))
			}
			return fmt.Sprintf("%s.%s(%s)", g.dict(c.Num), method, strings.Join(operands, ", "))
		}
		return plain(op)
	}
	switch c.Op {
	case "Add":
		return arithmetic("+", "add")
	case "Sub":
		return arithmetic("-", "sub")
	case "Mul":
		return arithmetic("*", "mul")
	case "Div":
		switch {
		case c.Num != nil || isFloat:
			return arithmetic("/", "div")
		case isNotZero(c.Right):
			return fmt.Sprintf("Math.trunc(%s / %s)", left, right)
		}
		return fmt.Sprintf("$div(%s, %s, %s)", left, right, jsString(c.At))
	case "Mod":
		if isNotZero(c.Right) {
			return plain("%")
		}
		return fmt.Sprintf("$mod(%s, %s, %s)", left, right, jsString(c.At))
	case "Eq":
		return plain("===")
	case "Neq":
		return plain("!==")
	case "Lt":
		return plain("<")
	case "Gt":
		return plain(">")
	case "Leq":
		return plain("<=")
	case "Geq":
		return plain(">=")
	case "Concat":
		return plain("+")
	case "Cons":
		return fmt.Sprintf(`{$tag: "Cons", head: %s, tail: %s}`, left, right)
	}
	panic("unknown operator " + c.Op)
}

// isBelowSurrogates reports whether an atom is a text that JavaScript compares with others as Rex does, see $less.
func isBelowSurrogates(a ir.Atom) bool {
	s, ok := a.(ir.AString)
	return ok && !strings.ContainsFunc(s.Value, func(r rune) bool { return r >= 0xD800 })
}

// ---------------------------------------------------------------------------
// Pattern matching
// ---------------------------------------------------------------------------

func (g *jsGen) emitMatch(c ir.CMatch, to jsDest) {
	scrutinee := g.operand(c.Scrutinee)
	for i, arm := range c.Arms {
		conditions, bindings := g.pattern(scrutinee, arm.Pat, nil, nil)
		if i == len(c.Arms)-1 { // it fits if no other one does
			conditions = nil
		}
		switch {
		case len(conditions) == 0 && i == 0:
			g.w("{") // it always matches
		case len(conditions) == 0:
			g.w("} else {")
		case i == 0:
			g.w("if (%s) {", strings.Join(conditions, " && "))
		default:
			g.w("} else if (%s) {", strings.Join(conditions, " && "))
		}
		g.indent++
		for _, b := range bindings {
			g.w("const %s = %s;", g.local(b.sym), b.expr)
		}
		g.emitExpr(arm.Body, to)
		g.indent--
		if len(conditions) == 0 {
			g.w("}")
			return
		}
	}
}

// patBinding is a variable of a pattern and the part of the value that it stands for.
type patBinding struct {
	sym  *symbol.Symbol
	expr string
}

// pattern adds what has to be true for a value to match a pattern, and its variables.
func (g *jsGen) pattern(value string, pat ir.Pattern, conditions []string, bindings []patBinding) ([]string, []patBinding) {
	is := func(format string, args ...any) { conditions = append(conditions, fmt.Sprintf(format, args...)) }
	inside := func(value string, pat ir.Pattern) { conditions, bindings = g.pattern(value, pat, conditions, bindings) }
	switch p := pat.(type) {
	case ir.PVar:
		bindings = append(bindings, patBinding{p.Sym, value})
	case ir.PInt:
		is("%s === %d", value, p.Value)
	case ir.PFloat:
		is("%s === %g", value, p.Value)
	case ir.PString:
		is("%s === %s", value, jsString(p.Value))
	case ir.PBool:
		is("%s === %t", value, p.Value)
	case ir.PNil:
		is("%s === null", value)
	case ir.PCons:
		is("%s !== null", value)
		inside(value+".head", p.Head)
		inside(value+".tail", p.Tail)
	case ir.PTuple:
		for i, item := range p.Pats {
			inside(fmt.Sprintf("%s[%d]", value, i), item)
		}
	case ir.PCtor:
		is("%s.$tag === %s", value, jsString(p.Sym.Name))
		for i, arg := range p.Args {
			inside(fmt.Sprintf("%s._%d", value, i), arg)
		}
	case ir.PRecord:
		for _, f := range p.Fields {
			inside(value+"."+f.Name, f.Pat)
		}
	case ir.POr:
		var any []string
		for _, alt := range p.Alts {
			of, _ := g.pattern(value, alt, nil, nil) // there are no variables in it
			if len(of) == 0 {
				return conditions, bindings
			}
			any = append(any, strings.Join(of, " && "))
		}
		is("(%s)", strings.Join(any, " || "))
	}
	return conditions, bindings
}

// ---------------------------------------------------------------------------
// Atoms
// ---------------------------------------------------------------------------

func (g *jsGen) atoms(atoms []ir.Atom) []string {
	list := make([]string, len(atoms))
	for i, a := range atoms {
		list[i] = g.atom(a)
	}
	return list
}

// operand returns an atom that something can follow, such as the name of a field.
func (g *jsGen) operand(a ir.Atom) string {
	if v, ok := a.(ir.AVar); ok && v.Sym.Kind != symbol.Constructor {
		return g.atom(a)
	}
	return "(" + g.atom(a) + ")"
}

func (g *jsGen) atom(a ir.Atom) string {
	switch a := a.(type) {
	case ir.AInt:
		return fmt.Sprint(a.Value)
	case ir.AFloat:
		return fmt.Sprintf("%g", a.Value)
	case ir.AString:
		return jsString(a.Value)
	case ir.ABool:
		return fmt.Sprint(a.Value)
	case ir.AUnit:
		return "undefined"
	case ir.AFunc:
		return g.partial(a.Callee, nil)
	case ir.AVar:
		if ctor := g.ctors[a.Sym]; ctor != nil {
			return g.sharedValue(a.Sym)
		}
		if name, ok := jsFunctionFor(a.Sym); ok {
			return name
		}
		if a.Sym.Kind == symbol.Local {
			return g.local(a.Sym)
		}
		return g.names[a.Sym]
	}
	panic(fmt.Sprintf("unknown atom %T", a))
}
