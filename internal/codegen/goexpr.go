package codegen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
)

// This file translates functions and expressions to Go. Every value has the type any, except
// for dictionaries, which have the interface of their trait. A function of Rex that is used
// as a value is a func(any) any that returns the next one, until all arguments are there.

// goDest says what happens with the value of an expression: it is returned, or a variable
// gets it, or nothing. Then the expression only runs because of what it does.
type goDest struct {
	isReturn bool
	variable string
}

var toReturn = goDest{isReturn: true}

func assignTo(variable string) goDest { return goDest{variable: variable} }

// result emits a value.
func (g *goGen) result(value string, to goDest) {
	switch {
	case to.isReturn:
		g.w("return %s", value)
	case to.variable != "":
		g.w("%s = %s", to.variable, value)
	case value != "nil":
		g.w("var _ any = %s", value) // Go rejects most values that nothing uses
	}
}

// ---------------------------------------------------------------------------
// Functions
// ---------------------------------------------------------------------------

// goSlot is a parameter of the function that runs a loop.
type goSlot struct{ name, goType string }

// goLoop is a loop that the code being emitted is in. Each turn runs one of its functions,
// with the arguments that the variables in slots have.
type goLoop struct {
	funcs []*ir.Func
	which string // the variable that says which function is next, if there are several
	slots []goSlot
	// The numbers of the slots for what each function gets: dictionaries, then arguments. It
	// is -1 for what never changes
	slotsOf [][]int
}

// goParam is a dictionary or argument that a function gets.
type goParam struct {
	sym    *symbol.Symbol
	goType string
	fixed  bool
}

func (g *goGen) paramsOf(f *ir.Func) []goParam {
	var params []goParam
	for _, d := range f.Dicts {
		params = append(params, goParam{d.Sym, g.dictType(d.Trait), d.Fixed})
	}
	for _, p := range f.Params {
		params = append(params, goParam{p.Sym, "any", p.Fixed})
	}
	return params
}

// emitFuncs emits functions at top level.
func (g *goGen) emitFuncs(group *ir.FuncGroup) {
	if len(group.Funcs) > 1 {
		name := g.unique("loop_" + strings.TrimPrefix(g.names[group.Funcs[0].Sym], "rex_"))
		g.startFunction()
		loop, params := g.sharedLoop(group)
		g.w("func %s(%s) any {", name, params)
		g.emitLoop(loop)
		g.w("}\n")
		for i, f := range group.Funcs {
			g.startFunction()
			params, call := g.enterLoop(loop, i, name)
			g.w("func %s(%s) any { return %s }\n", g.names[f.Sym], params, call)
		}
		return
	}
	f := group.Funcs[0]
	g.startFunction()
	g.w("func %s%s", g.names[f.Sym], g.signature(f, group.Loop))
	g.emitBody(f, group.Loop)
	g.w("}\n")
}

// emitLocalFuncs does the same for functions in an expression, which become variables.
func (g *goGen) emitLocalFuncs(groups []*ir.FuncGroup) {
	for _, group := range groups {
		for _, f := range group.Funcs {
			g.funcs[f.Sym] = f
			g.w("var %s func(%s) any", g.local(f.Sym), g.typesOf(g.paramsOf(f)))
		}
	}
	for _, group := range groups {
		if len(group.Funcs) == 1 {
			f := group.Funcs[0]
			g.w("%s = func%s", g.local(f.Sym), g.signature(f, group.Loop))
			g.emitBody(f, group.Loop)
			g.w("}")
			continue
		}
		name := g.local(symbol.NewLocal("loop", group.Funcs[0].Sym.At))
		loop, params := g.sharedLoop(group)
		g.w("%s := func(%s) any {", name, params)
		g.emitLoop(loop)
		g.w("}")
		for i, f := range group.Funcs {
			params, call := g.enterLoop(loop, i, name)
			g.w("%s = func(%s) any { return %s }", g.local(f.Sym), params, call)
			g.w("_ = %s", g.local(f.Sym)) // the others may only jump to it
		}
	}
}

func (g *goGen) typesOf(params []goParam) string {
	list := make([]string, len(params))
	for i, p := range params {
		list[i] = p.goType
	}
	return strings.Join(list, ", ")
}

// signature returns the parameters of a function and what follows until its body. In a
// loop, those that change have another name than in the body: the body sees a copy for each
// round, so that a closure keeps the values of its own.
func (g *goGen) signature(f *ir.Func, loop bool) string {
	params := g.paramsOf(f)
	list := make([]string, len(params))
	for i, p := range params {
		name := g.local(p.sym)
		if loop && !p.fixed {
			name = g.nextName(p.sym, i)
		}
		list[i] = name + " " + p.goType
	}
	return "(" + strings.Join(list, ", ") + ") any {"
}

// nextName returns the variable that has the value of a parameter for the next round.
func (g *goGen) nextName(s *symbol.Symbol, i int) string {
	if s.Name == "_" {
		return fmt.Sprintf("_%d_next", i)
	}
	return g.local(s) + "_next"
}

// emitBody emits the body of a function that is alone in its group.
func (g *goGen) emitBody(f *ir.Func, loop bool) {
	g.indent++
	for _, d := range f.Entry {
		g.emitNewDict(d)
	}
	if !loop {
		g.loops = append(g.loops, goLoop{})
		g.emitExpr(f.Body, toReturn)
		g.loops = g.loops[:len(g.loops)-1]
		g.indent--
		return
	}
	l := goLoop{funcs: []*ir.Func{f}, slotsOf: [][]int{nil}}
	for i, p := range g.paramsOf(f) {
		slot := -1
		if !p.fixed {
			slot = len(l.slots)
			l.slots = append(l.slots, goSlot{g.nextName(p.sym, i), p.goType})
		}
		l.slotsOf[0] = append(l.slotsOf[0], slot)
	}
	g.indent--
	g.emitLoop(l)
}

// emitLoop emits a loop that runs until one of its functions returns.
func (g *goGen) emitLoop(l goLoop) {
	g.loops = append(g.loops, l)
	g.indent++
	g.w("for {")
	g.indent++
	if l.which != "" {
		g.w("switch %s {", l.which)
	}
	for i, f := range l.funcs {
		if i == len(l.funcs)-1 && l.which != "" {
			g.w("default:")
		} else if l.which != "" {
			g.w("case %d:", i)
		}
		for j, p := range g.paramsOf(f) {
			if slot := l.slotsOf[i][j]; slot >= 0 && p.sym.Name != "_" {
				g.w("%s := %s", g.local(p.sym), l.slots[slot].name)
				g.w("_ = %s", g.local(p.sym))
			}
		}
		g.emitExpr(f.Body, toReturn)
	}
	if l.which != "" {
		g.w("}")
	}
	g.indent--
	g.w("}")
	g.indent--
	g.loops = g.loops[:len(g.loops)-1]
}

// sharedLoop returns the loop for functions that jump to each other, and the parameters of
// the function that runs it. The functions share those that have the same type.
func (g *goGen) sharedLoop(group *ir.FuncGroup) (goLoop, string) {
	l := goLoop{funcs: group.Funcs, which: "which", slotsOf: make([][]int, len(group.Funcs))}
	list := []string{"which int"}
	for i, f := range group.Funcs {
		taken := map[int]bool{}
		for _, p := range g.paramsOf(f) {
			slot := -1
			for j, s := range l.slots {
				if s.goType == p.goType && !taken[j] {
					slot = j
					break
				}
			}
			if slot < 0 {
				slot = len(l.slots)
				l.slots = append(l.slots, goSlot{fmt.Sprintf("next%d", slot), p.goType})
				list = append(list, fmt.Sprintf("next%d %s", slot, p.goType))
			}
			taken[slot] = true
			l.slotsOf[i] = append(l.slotsOf[i], slot)
		}
	}
	return l, strings.Join(list, ", ")
}

// enterLoop returns the parameters of one of the functions in a loop, and a call that
// starts the loop with it.
func (g *goGen) enterLoop(l goLoop, i int, loopName string) (params, call string) {
	args := make([]string, 1+len(l.slots))
	args[0] = fmt.Sprint(i)
	for j := range l.slots {
		args[j+1] = "nil"
	}
	var list []string
	for j, p := range g.paramsOf(l.funcs[i]) {
		name := fmt.Sprintf("a%d", j)
		list = append(list, name+" "+p.goType)
		args[l.slotsOf[i][j]+1] = name
	}
	return strings.Join(list, ", "), fmt.Sprintf("%s(%s)", loopName, strings.Join(args, ", "))
}

// emitJump starts the next round of a loop.
func (g *goGen) emitJump(e ir.EJump) {
	l := g.loops[len(g.loops)-1]
	i := slices.IndexFunc(l.funcs, func(f *ir.Func) bool { return f.Sym == e.Sym })
	var to, values []string
	if l.which != "" {
		to, values = append(to, l.which), append(values, fmt.Sprint(i))
	}
	args := slices.Concat(g.dictNames(e.Dicts), g.atoms(e.Args))
	for j, slot := range l.slotsOf[i] {
		if slot >= 0 {
			to, values = append(to, l.slots[slot].name), append(values, args[j])
		}
	}
	if len(to) > 0 {
		g.w("%s = %s", strings.Join(to, ", "), strings.Join(values, ", "))
	}
	g.w("continue")
}

func (g *goGen) emitNewDict(d ir.DictDef) {
	g.w("var %s %s = %s", g.local(d.Sym), g.dictType(d.Trait), g.newDict(d))
}

func (g *goGen) dictNames(dicts []*symbol.Symbol) []string {
	names := make([]string, len(dicts))
	for i, d := range dicts {
		names[i] = g.dict(d)
	}
	return names
}

// ---------------------------------------------------------------------------
// Expressions
// ---------------------------------------------------------------------------

// emitExpr emits an expression as statements.
func (g *goGen) emitExpr(expr ir.Expr, to goDest) {
	switch e := expr.(type) {
	case ir.EAtom:
		g.result(g.atom(e.A), to)
	case ir.EComplex:
		g.emitCExpr(e.C, to)
	case ir.ELet:
		g.emitLet(e)
		g.emitExpr(e.Body, to)
	case ir.EFuncs:
		g.emitLocalFuncs(e.Groups)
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

func (g *goGen) emitLet(e ir.ELet) {
	if e.Sym.Name == "_" {
		g.emitCExpr(e.Bind, goDest{})
		return
	}
	name := g.local(e.Sym)
	if takesStatements(e.Bind) {
		g.w("var %s any", name)
		g.emitCExpr(e.Bind, assignTo(name))
	} else {
		g.w("var %s any = %s", name, g.cexpr(e.Bind))
	}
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
		g.w("if %s {", g.asBool(c.Cond))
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
		g.w("if !%s { panic(%q) }", g.asBool(c.Expr), "assert failed at "+c.At)
		g.result("nil", to)
	default:
		g.result(g.cexpr(c), to)
	}
}

// cexpr returns a complex expression that takes no statements.
func (g *goGen) cexpr(c ir.CExpr) string {
	switch c := c.(type) {
	case ir.CAtom:
		return g.atom(c.A)
	case ir.CCall:
		return g.callStr(c.Callee, g.atoms(c.Args))
	case ir.CPartial:
		return g.partial(c.Callee, g.atoms(c.Args))
	case ir.CApp:
		return fmt.Sprintf("rex__apply(%s, %s)", g.atom(c.Func), g.atom(c.Arg))
	case ir.CBinop:
		return g.binop(c)
	case ir.CUnaryMinus:
		if c.Num != nil {
			return fmt.Sprintf("%s.neg(%s)", g.dict(c.Num), g.atom(c.Expr))
		}
		return fmt.Sprintf("(-%s)", g.as(c.Expr, goTypeForExternalParam(c.Ty)))
	case ir.CLambda:
		return g.lambda(c)
	case ir.CRecord:
		fields := make([]string, len(c.Fields))
		for i, f := range c.Fields {
			fields[i] = fmt.Sprintf("%s: %s", goFieldName(f.Name), g.atom(f.Value))
		}
		return fmt.Sprintf("%s{%s}", g.records[c.Type].goName, strings.Join(fields, ", "))
	case ir.CFieldAccess:
		return fmt.Sprintf("%s.%s", g.as(c.Record, g.records[c.Type].goName), goFieldName(c.Field))
	case ir.CRecordUpdate:
		return g.inBraces(func() { g.emitRecordUpdate(c) })
	case ir.CList:
		list := "(*RexList)(nil)"
		for _, item := range slices.Backward(c.Items) {
			list = fmt.Sprintf("&RexList{Head: %s, Tail: %s}", g.atom(item), list)
		}
		return list
	case ir.CTuple:
		g.tuples[len(c.Items)] = true
		return fmt.Sprintf("Tuple%d{%s}", len(c.Items), strings.Join(g.atoms(c.Items), ", "))
	case ir.CStringInterp:
		return g.interp(c)
	}
	panic(fmt.Sprintf("unknown expression %T", c))
}

// inBraces returns a function call that runs some statements.
func (g *goGen) inBraces(emit func()) string {
	return "func() any {\n" + g.indented(emit) + "}()"
}

// indented returns what emit writes, followed by the space that the next line starts with.
func (g *goGen) indented(emit func()) string {
	outer := g.buf
	g.buf = &strings.Builder{}
	g.indent++
	emit()
	g.indent--
	text := g.buf.String() + strings.Repeat("\t", g.indent)
	g.buf = outer
	return text
}

func (g *goGen) lambda(c ir.CLambda) string {
	g.loops = append(g.loops, goLoop{})
	text := ""
	for i, p := range c.Params {
		if i > 0 {
			text += "return "
		}
		text += fmt.Sprintf("func(%s any) any { ", g.local(p.Sym))
	}
	text = strings.TrimSuffix(text, " ") + "\n" + g.indented(func() { g.emitExpr(c.Body, toReturn) }) + "}" + strings.Repeat(" }", len(c.Params)-1)
	g.loops = g.loops[:len(g.loops)-1]
	return text
}

// ---------------------------------------------------------------------------
// Calls
// ---------------------------------------------------------------------------

// goBuiltins are the functions of the runtime for what exists without an import.
var goBuiltins = map[*symbol.Symbol]string{
	symbol.ShowInt:   "rex_showInt",
	symbol.ShowFloat: "rex_showFloat",
	symbol.Not:       "rex_not",
	symbol.Error:     "rex_error",
	symbol.Todo:      "rex_todo",
}

// callStr returns the call of a known function with all its arguments.
func (g *goGen) callStr(c ir.Callee, args []string) string {
	if c.Sym.Kind == symbol.Constructor {
		if r := g.records[c.Sym.Owner]; r != nil {
			fields := make([]string, len(args))
			for i, arg := range args {
				fields[i] = fmt.Sprintf("%s: %s", goFieldName(r.fields[i]), arg)
			}
			return fmt.Sprintf("%s{%s}", r.goName, strings.Join(fields, ", "))
		}
		fields := make([]string, len(args))
		for i, arg := range args {
			fields[i] = fmt.Sprintf("F%d: %s", i, arg)
		}
		return fmt.Sprintf("%s{%s}", g.ctors[c.Sym].goName, strings.Join(fields, ", "))
	}
	return fmt.Sprintf("%s(%s)", g.function(c), strings.Join(slices.Concat(g.dictNames(c.Dicts), args), ", "))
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
		return g.local(c.Sym)
	}
	return g.names[c.Sym]
}

// partial returns a known function with some of its arguments as a function value.
func (g *goGen) partial(c ir.Callee, args []string) string {
	if c.Params == 1 && len(c.Dicts) == 0 && c.Sym.Kind != symbol.Constructor {
		return g.function(c) // it already is one
	}
	missing := make([]string, c.Params-len(args))
	for i := range missing {
		missing[i] = fmt.Sprintf("a%d", i)
	}
	return goLambda(missing, g.callStr(c, slices.Concat(args, missing)))
}

// goPartial returns the call of a Go function with some arguments, or if others are missing,
// a function value that takes them.
func goPartial(function string, args []string, missing int) string {
	more := make([]string, missing)
	for i := range more {
		more[i] = fmt.Sprintf("more%d", i)
	}
	return goLambda(more, fmt.Sprintf("%s(%s)", function, strings.Join(slices.Concat(args, more), ", ")))
}

// goLambda returns a function value that takes parameters one by one.
func goLambda(params []string, result string) string {
	for _, p := range slices.Backward(params) {
		result = fmt.Sprintf("func(%s any) any { return %s }", p, result)
	}
	return result
}

// ---------------------------------------------------------------------------
// Operators
// ---------------------------------------------------------------------------

func (g *goGen) binop(c ir.CBinop) string {
	ty := goTypeForExternalParam(ir.TypeOf(c.Left))
	typed := func(op string) string { return fmt.Sprintf("(%s %s %s)", g.as(c.Left, ty), op, g.as(c.Right, ty)) }
	isDirect := ty == "int64" || ty == "float64" || ty == "string" // Go's operator does what Rex does
	arithmetic := func(op, method string) string {
		if c.Num != nil {
			return fmt.Sprintf("%s.%s(%s, %s)", g.dict(c.Num), method, g.atom(c.Left), g.atom(c.Right))
		}
		return typed(op)
	}
	equal := func(op, not string) string {
		if isDirect || ty == "bool" {
			return typed(op)
		}
		return fmt.Sprintf("%srex_eq(%s, %s)", not, g.atom(c.Left), g.atom(c.Right))
	}
	compared := func(op string) string {
		if isDirect {
			return typed(op)
		}
		return fmt.Sprintf("(rex_compare(%s, %s) %s 0)", g.atom(c.Left), g.atom(c.Right), op)
	}
	zero, literal := c.Right.(ir.AInt)
	switch c.Op {
	case "Add":
		return arithmetic("+", "add")
	case "Sub":
		return arithmetic("-", "sub")
	case "Mul":
		return arithmetic("*", "mul")
	case "Div":
		if literal && zero.Value == 0 { // Go would reject it
			return fmt.Sprintf("func() int64 { d := int64(0); return %s / d }()", g.as(c.Left, ty))
		}
		return arithmetic("/", "div")
	case "Mod":
		if literal && zero.Value == 0 {
			return `func() int64 { panic("runtime error: modulo by zero") }()`
		}
		return typed("%")
	case "Eq":
		return equal("==", "")
	case "Neq":
		return equal("!=", "!")
	case "Lt":
		return compared("<")
	case "Gt":
		return compared(">")
	case "Leq":
		return compared("<=")
	case "Geq":
		return compared(">=")
	case "Concat":
		return typed("+")
	case "Cons":
		return fmt.Sprintf("&RexList{Head: %s, Tail: rexList(%s)}", g.atom(c.Left), g.atom(c.Right))
	}
	panic("unknown operator " + c.Op)
}

func (g *goGen) interp(c ir.CStringInterp) string {
	if len(c.Parts) == 0 {
		return `""`
	}
	parts := make([]string, len(c.Parts))
	for i, p := range c.Parts {
		if isType(ir.TypeOf(p), symbol.String) {
			parts[i] = g.as(p, "string")
		} else {
			parts[i] = fmt.Sprintf("rex_display(%s)", g.atom(p))
		}
	}
	return "(" + strings.Join(parts, " + ") + ")"
}

// emitRecordUpdate emits the statements that copy a record and change the copy.
func (g *goGen) emitRecordUpdate(c ir.CRecordUpdate) {
	g.w("copy := %s", g.as(c.Record, g.records[c.Updates[0].Types[0]].goName))
	for _, u := range c.Updates {
		// The records on the path to the field are copied too
		at, last := "copy", len(u.Path)-1
		outer, inner := make([]string, last), make([]string, last)
		for i, field := range u.Path[:last] {
			outer[i], inner[i] = at, g.fresh()
			g.w("%s := %s.%s.(%s)", inner[i], at, goFieldName(field), g.records[u.Types[i+1]].goName)
			at = inner[i]
		}
		g.w("%s.%s = %s", at, goFieldName(u.Path[last]), g.atom(u.Value))
		for i := last - 1; i >= 0; i-- {
			g.w("%s.%s = %s", outer[i], goFieldName(u.Path[i]), inner[i])
		}
	}
	g.w("return copy")
}

// ---------------------------------------------------------------------------
// Pattern matching
// ---------------------------------------------------------------------------

func (g *goGen) emitMatch(c ir.CMatch, to goDest) {
	scrutinee := g.atom(c.Scrutinee)
	if v, ok := c.Scrutinee.(ir.AVar); !ok || v.Sym.Kind == symbol.Constructor {
		scrutinee = "any(" + scrutinee + ")" // a struct or a literal
	}
	for i, arm := range c.Arms {
		conditions, bindings := g.pattern(scrutinee, arm.Pat, nil, nil)
		switch {
		case len(conditions) == 0 && i == 0:
			// It always matches
		case len(conditions) == 0:
			g.w("} else {")
		case i == 0:
			g.w("if %s {", strings.Join(conditions, " && "))
		default:
			g.w("} else if %s {", strings.Join(conditions, " && "))
		}
		if len(conditions) > 0 || i > 0 {
			g.indent++
		}
		for _, b := range bindings {
			g.w("var %s any = %s", g.local(b.sym), b.expr)
			g.w("_ = %s", g.local(b.sym))
		}
		g.emitExpr(arm.Body, to)
		if len(conditions) > 0 || i > 0 {
			g.indent--
		}
		if len(conditions) == 0 {
			if i > 0 {
				g.w("}")
			}
			return
		}
	}
	g.w("} else {")
	g.w(`	panic("non-exhaustive match")`)
	g.w("}")
}

// patBinding is a variable of a pattern and the part of the value that it stands for.
type patBinding struct {
	sym  *symbol.Symbol
	expr string
}

// pattern adds what has to be true for a value to match a pattern, and its variables.
func (g *goGen) pattern(value string, pat ir.Pattern, conditions []string, bindings []patBinding) ([]string, []patBinding) {
	is := func(format string, args ...any) { conditions = append(conditions, fmt.Sprintf(format, args...)) }
	inside := func(value string, pat ir.Pattern) { conditions, bindings = g.pattern(value, pat, conditions, bindings) }
	switch p := pat.(type) {
	case ir.PVar:
		bindings = append(bindings, patBinding{p.Sym, value})
	case ir.PInt:
		is("%s.(int64) == %d", value, p.Value)
	case ir.PFloat:
		is("%s.(float64) == %g", value, p.Value)
	case ir.PString:
		is("%s.(string) == %q", value, p.Value)
	case ir.PBool:
		is("%s.(bool) == %t", value, p.Value)
	case ir.PNil:
		is("%s.(*RexList) == nil", value)
	case ir.PCons:
		is("%s.(*RexList) != nil", value)
		inside(value+".(*RexList).Head", p.Head)
		inside("any("+value+".(*RexList).Tail)", p.Tail)
	case ir.PTuple:
		g.tuples[len(p.Pats)] = true
		for i, item := range p.Pats {
			inside(fmt.Sprintf("%s.(Tuple%d).F%d", value, len(p.Pats), i), item)
		}
	case ir.PCtor:
		cast := fmt.Sprintf("%s.(%s)", value, g.ctors[p.Sym].goName)
		is("func() bool { _, ok := %s; return ok }()", cast)
		for i, arg := range p.Args {
			inside(fmt.Sprintf("%s.F%d", cast, i), arg)
		}
	case ir.PRecord:
		for _, f := range p.Fields {
			inside(fmt.Sprintf("%s.(%s).%s", value, g.records[p.Type].goName, goFieldName(f.Name)), f.Pat)
		}
	}
	return conditions, bindings
}

// ---------------------------------------------------------------------------
// Atoms
// ---------------------------------------------------------------------------

func (g *goGen) atoms(atoms []ir.Atom) []string {
	list := make([]string, len(atoms))
	for i, a := range atoms {
		list[i] = g.atom(a)
	}
	return list
}

func (g *goGen) atom(a ir.Atom) string {
	switch a := a.(type) {
	case ir.AInt:
		return fmt.Sprintf("int64(%d)", a.Value)
	case ir.AFloat:
		return fmt.Sprintf("float64(%g)", a.Value)
	case ir.AString:
		return fmt.Sprintf("%q", a.Value)
	case ir.ABool:
		return fmt.Sprint(a.Value)
	case ir.AUnit:
		return "nil"
	case ir.AFunc:
		return g.partial(a.Callee, nil)
	case ir.AVar:
		switch a.Sym.Kind {
		case symbol.Local:
			return g.local(a.Sym)
		case symbol.Constructor:
			return g.ctors[a.Sym].goName + "{}"
		}
		return g.names[a.Sym]
	}
	panic(fmt.Sprintf("unknown atom %T", a))
}

// as returns an atom as a value of a certain Go type.
func (g *goGen) as(a ir.Atom, goType string) string {
	switch a.(type) {
	case ir.AInt, ir.AFloat, ir.AString, ir.ABool:
		return g.atom(a)
	}
	if v, ok := a.(ir.AVar); ok && v.Sym.Kind == symbol.Constructor {
		return g.atom(a)
	}
	return fmt.Sprintf("%s.(%s)", g.atom(a), goType)
}

func (g *goGen) asBool(a ir.Atom) string { return g.as(a, "bool") }
