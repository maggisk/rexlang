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

// goType returns the type of what a function gets.
func (g *goGen) goType(p funcParam) string {
	if p.trait != nil {
		return g.dictType(p.trait)
	}
	return "any"
}

// nextName returns the variable that has the value of a parameter for the next turn of a
// loop.
func (g *goGen) nextName(s *symbol.Symbol) string { return g.local(s) + "_next" }

// signature returns the parameters of a function. In a loop, those that change have another
// name than in the body.
func (g *goGen) signature(f *ir.Func, inLoop bool) string {
	list := make([]string, 0, len(f.Dicts)+len(f.Params))
	for _, p := range paramsOf(f) {
		name := g.local(p.sym)
		if inLoop && !p.fixed && name != "_" {
			name = g.nextName(p.sym)
		}
		list = append(list, name+" "+g.goType(p))
	}
	return "(" + strings.Join(list, ", ") + ") any"
}

// emitFuncs emits functions at top level.
func (g *goGen) emitFuncs(group *ir.FuncGroup) {
	if len(group.Funcs) == 1 {
		f := group.Funcs[0]
		g.startFunction()
		g.w("func %s%s {", g.names[f.Sym], g.signature(f, group.Loop))
		g.emitBody(f, group.Loop)
		g.w("}\n")
		return
	}
	name := g.unique("loop_" + strings.TrimPrefix(g.names[group.Funcs[0].Sym], "rex_"))
	g.startFunction()
	l, shared := g.sharedLoop(group)
	g.w("func %s(%s) any {", name, strings.Join(shared, ", "))
	g.inFunction(func() { g.emitLoop(l, true) })
	g.w("}\n")
	for i, f := range group.Funcs {
		params, call := g.startShared(l, shared, i, name)
		g.w("func %s(%s) any { return %s }\n", g.names[f.Sym], params, call)
	}
}

// emitLocalFuncs does the same for functions in an expression, which become variables.
func (g *goGen) emitLocalFuncs(groups []*ir.FuncGroup) {
	for _, group := range groups {
		for _, f := range group.Funcs {
			types := make([]string, 0, len(f.Dicts)+len(f.Params))
			for _, p := range paramsOf(f) {
				types = append(types, g.goType(p))
			}
			g.w("var %s func(%s) any", g.local(f.Sym), strings.Join(types, ", "))
		}
	}
	for _, group := range groups {
		if len(group.Funcs) == 1 {
			f := group.Funcs[0]
			g.w("%s = func%s {", g.local(f.Sym), g.signature(f, group.Loop))
			g.emitBody(f, group.Loop)
			g.w("}")
			continue
		}
		name := g.local(symbol.NewLocal("loop", group.Funcs[0].Sym.At))
		l, shared := g.sharedLoop(group)
		g.w("%s := func(%s) any {", name, strings.Join(shared, ", "))
		g.inFunction(func() { g.emitLoop(l, true) })
		g.w("}")
		for i, f := range group.Funcs {
			params, call := g.startShared(l, shared, i, name)
			g.w("%s = func(%s) any { return %s }", g.local(f.Sym), params, call)
			g.w("_ = %s", g.local(f.Sym)) // the others may only jump to it
		}
	}
}

// inFunction emits the statements of a function. Nothing in it can jump out of it.
func (g *goGen) inFunction(emit func()) {
	outer := g.loops
	g.loops = nil
	g.indent++
	emit()
	g.indent--
	g.loops = outer
}

// emitBody emits the body of a function that is alone in its group.
func (g *goGen) emitBody(f *ir.Func, isLoop bool) {
	g.inFunction(func() {
		for _, d := range f.Entry {
			g.emitNewDict(d)
		}
		if !isLoop {
			g.emitExpr(f.Body, toReturn)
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
		g.emitLoop(l, true)
	})
}

// label returns a name for a label. Labels cannot clash with anything else.
func (g *goGen) label(what string) string {
	g.labels++
	return fmt.Sprintf("%s%d", what, g.labels)
}

// emitJoined emits code that ends by going on with one of some functions, and after that
// the functions.
func (g *goGen) emitJoined(body ir.Expr, group *ir.FuncGroup) {
	l := &loop{funcs: group.Funcs, label: g.label("loop"), enter: g.label("enter"), isBlock: !isOnePath(body, group.Funcs)}
	if len(group.Funcs) > 1 {
		l.which = g.local(symbol.NewLocal("which", group.Funcs[0].Sym.At))
		g.w("var %s int", l.which)
	}
	for _, f := range group.Funcs {
		var next []string
		for _, p := range paramsOf(f) {
			name := ""
			if p.sym.Name != "_" {
				name = g.nextName(p.sym)
				g.w("var %s %s", name, g.goType(p))
			}
			next = append(next, name)
		}
		l.next = append(l.next, next)
	}
	g.loops = append(g.loops, l)
	if l.isBlock {
		g.w("%s:", l.enter)
		g.w("switch { // only a block that break can leave")
		g.w("default:")
		g.indent++
	}
	g.emitExpr(body, toReturn)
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
func (g *goGen) emitParams(l *loop, i int, fixed bool) {
	for j, p := range paramsOf(l.funcs[i]) {
		if next := l.next[i][j]; next != "" && p.sym.Name != "_" && p.fixed == fixed {
			g.w("%s := %s", g.local(p.sym), next)
			g.w("_ = %s", g.local(p.sym))
			if fixed {
				l.next[i][j] = ""
			}
		}
	}
}

// emitLoop emits the functions of a loop. If they do not jump to each other, only one of
// them runs, and once.
func (g *goGen) emitLoop(l *loop, repeats bool) {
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
			g.emitExpr(f.Body, toReturn)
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

// sharedLoop returns the loop for functions that jump to each other, and the parameters of
// the function that runs it. The functions share those that have the same type.
func (g *goGen) sharedLoop(group *ir.FuncGroup) (*loop, []string) {
	l := &loop{funcs: group.Funcs, which: "which", label: g.label("loop")}
	var types []string
	for _, f := range group.Funcs {
		var next []string
		taken := map[int]bool{}
		for _, p := range paramsOf(f) {
			i := 0
			for i < len(types) && (taken[i] || types[i] != g.goType(p)) {
				i++
			}
			if i == len(types) {
				types = append(types, g.goType(p))
			}
			taken[i] = true
			next = append(next, fmt.Sprintf("next%d", i))
		}
		l.next = append(l.next, next)
	}
	params := []string{"which int"}
	for i, ty := range types {
		params = append(params, fmt.Sprintf("next%d %s", i, ty))
	}
	return l, params
}

// startShared returns the parameters of one of the functions in a shared loop, and a call
// that starts the loop with it. shared are the parameters of the loop.
func (g *goGen) startShared(l *loop, shared []string, i int, loopName string) (params, call string) {
	list := make([]string, 0, len(shared))
	for j, p := range paramsOf(l.funcs[i]) {
		list = append(list, l.next[i][j]+" "+g.goType(p))
	}
	args := []string{fmt.Sprint(i)}
	for j, param := range shared[1:] {
		if slices.Contains(list, param) {
			args = append(args, fmt.Sprintf("next%d", j))
		} else {
			args = append(args, "nil")
		}
	}
	return strings.Join(list, ", "), fmt.Sprintf("%s(%s)", loopName, strings.Join(args, ", "))
}

// emitJump starts the next turn of a loop.
func (g *goGen) emitJump(e ir.EJump) {
	variables, values, then, ok := jumpTo(g.loops, e.Sym, slices.Concat(g.dictNames(e.Dicts), g.atoms(e.Args)))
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
		if last := len(e.Groups) - 1; e.Groups[last].Joined {
			g.emitLocalFuncs(e.Groups[:last])
			g.emitJoined(e.Body, e.Groups[last])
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
		operand := g.as(c.Expr, unboxedType(c.Ty))
		if isLiteral(c.Expr) {
			operand = notConstant(operand)
		}
		return fmt.Sprintf("(-%s)", operand)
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
		if len(c.Items) > mostNested {
			return "rexListOf([]any{" + strings.Join(g.atoms(c.Items), ", ") + "})"
		}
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
	outer := g.loops
	g.loops = nil
	text := ""
	for i, p := range c.Params {
		if i > 0 {
			text += "return "
		}
		text += fmt.Sprintf("func(%s any) any { ", g.local(p.Sym))
	}
	text = strings.TrimSuffix(text, " ") + "\n" + g.indented(func() { g.emitExpr(c.Body, toReturn) }) + "}" + strings.Repeat(" }", len(c.Params)-1)
	g.loops = outer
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
	ty := unboxedType(ir.TypeOf(c.Left))
	typed := func(op string) string { return fmt.Sprintf("(%s %s %s)", g.as(c.Left, ty), op, g.as(c.Right, ty)) }
	isDirect := ty == "int64" || ty == "float64" || ty == "string" // Go's operator does what Rex does
	arithmetic := func(op, method string) string {
		if c.Num != nil {
			return fmt.Sprintf("%s.%s(%s, %s)", g.dict(c.Num), method, g.atom(c.Left), g.atom(c.Right))
		}
		left, right := g.as(c.Left, ty), g.as(c.Right, ty)
		if isLiteral(c.Right) && (isLiteral(c.Left) || op == "/") {
			right = notConstant(right)
		}
		return fmt.Sprintf("(%s %s %s)", left, op, right)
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
	switch c.Op {
	case "Add":
		return arithmetic("+", "add")
	case "Sub":
		return arithmetic("-", "sub")
	case "Mul":
		return arithmetic("*", "mul")
	case "Div":
		return arithmetic("/", "div")
	case "Mod":
		if c.Right == ir.Atom(ir.AInt{}) { // Go would reject it
			return `func() int64 { panic("runtime error: modulo by zero") }()`
		}
		return arithmetic("%", "")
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
		case len(conditions) == 0 && i == 0: // it always matches
			g.w("_ = %s", scrutinee) // the pattern may not look at it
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

func isLiteral(a ir.Atom) bool {
	switch a.(type) {
	case ir.AInt, ir.AFloat:
		return true
	}
	return false
}

// notConstant returns a number that Go does not know when it compiles the program. What Go
// works out then is something else: it has no -0.0, and rejects division by zero and results
// that are too large.
func notConstant(literal string) string { return "rexNumber(" + literal + ")" }

func (g *goGen) asBool(a ir.Atom) string { return g.as(a, "bool") }
