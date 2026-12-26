package formatter

import (
	"reflect"
	"slices"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/lexer"
)

// This file has the rules of docs/formatter-spec.md. Everything writes the tokens of a part of the syntax tree, from left to
// right. What can stand in one line and fits does. If not, the outermost part is broken first.

// part is an expression in the source, with the parentheses around it.
type part struct {
	expr     ast.Expr
	from, to int // its tokens
	parens   int
}

// partAt returns the part for an expression that starts at a token, which can be a parenthesis around it.
func (p *printer) partAt(e ast.Expr, from int) part {
	at := reflect.ValueOf(e).FieldByName("At").Interface().(diag.Span)
	start := from
	if isLet(e) { // its place can be that of its line
		for p.tokens[start].Kind == lexer.TokLParen {
			start++
		}
	} else {
		start = p.startOf(at)
	}
	parens := start - from
	end := p.endOf(at) + parens
	for i := range parens {
		if p.tokens[from+i].Kind != lexer.TokLParen || p.tokens[end-1-i].Kind != lexer.TokRParen {
			panic(noLayout("there is something before a part"))
		}
	}
	return part{e, from, end, parens}
}

// inside returns what is in the outermost parentheses.
func (x part) inside() part { return part{x.expr, x.from + 1, x.to - 1, x.parens - 1} }

func isLet(e ast.Expr) bool {
	switch e.(type) {
	case ast.Let, ast.LetPat, ast.LetRec, ast.Bind, ast.Do:
		return true
	}
	return false
}

func (p *printer) isFlat(x part) bool { return p.isOneLine(x.from, x.to) }

// expr writes an expression. isLast says that nothing comes after it that would belong to a lambda at its end. after is how
// much comes after it in the same line.
func (p *printer) expr(x part, isLast bool, after int) {
	if p.isFlat(x) && p.fits(x.from, x.to, after) {
		p.flat(x.from, x.to)
		return
	}
	if x.parens > 0 {
		p.parens(x, after)
		return
	}
	switch e := x.expr.(type) {
	case ast.ListLit, ast.TupleLit, ast.RecordCreate, ast.RecordUpdate:
		p.brackets(x)
	case ast.App:
		if e.Pipe {
			p.operators(x, isLast, after)
		} else {
			p.call(x, isLast, after)
		}
	case ast.Binop:
		p.operators(x, isLast, after)
	case ast.If:
		p.ifElse(x)
	case ast.Match:
		p.match(x)
	case ast.Let, ast.LetPat, ast.LetRec, ast.Bind, ast.Do:
		p.let(x)
	case ast.Fun:
		p.lambda(x)
	case ast.Assert:
		p.assert(x)
	case ast.UnaryMinus:
		p.put(x.from)
		p.expr(p.partAt(e.Expr, x.from+1), isLast, after)
	case ast.FieldAccess:
		record := p.partAt(e.Record, x.from)
		p.expr(record, false, after+p.widthOf(record.to, x.to, p.indent))
		p.flat(record.to, x.to)
	case ast.Import:
		p.imports(x.from, x.to)
	default:
		p.flat(x.from, x.to)
	}
}

// ---------------------------------------------------------------------------
// Brackets
// ---------------------------------------------------------------------------

// isBrackets reports whether an expression is a list, a tuple or a record that is not empty.
func (p *printer) isBrackets(x part) bool {
	switch x.expr.(type) {
	case ast.ListLit, ast.TupleLit, ast.RecordCreate, ast.RecordUpdate:
		return x.parens == 0 && p.tokens[x.to-2].Kind != lexer.TokLBrack && p.tokens[x.to-2].Kind != lexer.TokLBrace
	}
	return false
}

// brackets writes a list, a tuple or a record with a line for each element.
func (p *printer) brackets(x part) {
	var starts []int
	var parts []func()
	items := func(items []ast.Expr) {
		p.put(x.from)
		next := x.from + 1
		for _, item := range items {
			element := p.partAt(item, next)
			starts = append(starts, next)
			parts = append(parts, func() { p.expr(element, true, 1) })
			next = element.to + 1
		}
	}
	field := func(at diag.Span, value ast.Expr) {
		start := p.startOf(at)
		sign := p.endOf(at)
		starts = append(starts, start)
		parts = append(parts, func() { p.definition(start, sign, p.partAt(value, sign+1), p.indent+step, len(",")) })
	}
	switch e := x.expr.(type) {
	case ast.ListLit:
		items(e.Items)
	case ast.TupleLit:
		items(e.Items)
	case ast.RecordCreate:
		p.flat(x.from, p.find(lexer.TokLBrace, x.from, x.to)+1)
		for _, f := range e.Fields {
			field(f.At, f.Value)
		}
	case ast.RecordUpdate:
		p.flat(x.from, p.partAt(e.Record, x.from+1).to+1)
		for _, u := range e.Updates {
			field(u.At, u.Value)
		}
	}
	if len(parts) == 0 {
		p.flat(x.to-1, x.to)
		return
	}
	p.block(starts, x.to-1, func(i int) { parts[i]() })
}

// parens writes an expression in parentheses. Those around a call that ends with brackets, around brackets and around a lambda
// stay with it, and others have lines of their own.
func (p *printer) parens(x part, after int) {
	inner := x.inside()
	base := p.indent
	p.put(x.from)
	if p.staysInParens(x) {
		p.expr(inner, true, after+1)
		if _, isLambda := inner.expr.(ast.Fun); isLambda && inner.parens == 0 {
			p.newLine(base, x.to-1)
		} else if n := p.trailingLambda(inner); n {
			p.newLine(base, x.to-1)
		}
	} else {
		p.newLine(base+step, inner.from)
		p.expr(inner, true, 0)
		p.newLine(base, x.to-1)
	}
	p.put(x.to - 1)
}

func (p *printer) staysInParens(x part) bool {
	inner := x.inside()
	if inner.parens > 0 || len(p.comments[inner.from]) > 0 || p.isFlat(inner) && !p.isFlat(x) && p.fitsAlone(inner) {
		return false
	}
	switch e := inner.expr.(type) {
	case ast.Fun:
		return true
	case ast.App:
		return !e.Pipe && p.breaksLast(inner)
	}
	return p.isBrackets(inner)
}

// trailingLambda reports whether a call ends with a lambda without parentheses, or with one that loses them.
func (p *printer) trailingLambda(x part) bool {
	e, isCall := x.expr.(ast.App)
	if !isCall || e.Pipe || x.parens > 0 {
		return false
	}
	parts := p.partsOfCall(x)
	last := parts[len(parts)-1]
	_, isLambda := last.expr.(ast.Fun)
	return isLambda && last.parens <= 1
}

// ---------------------------------------------------------------------------
// Calls and operators
// ---------------------------------------------------------------------------

// partsOfCall returns a function and its arguments.
func (p *printer) partsOfCall(x part) []part {
	var args []ast.Expr
	f := x.expr
	for {
		call, ok := f.(ast.App)
		if !ok || call.Pipe || len(args) > 0 && p.startOf(call.At) != x.from {
			break
		}
		args = append(args, call.Arg)
		f = call.Func
	}
	// (f x) y has a call in parentheses, whose place starts after them
	parts := []part{p.partAt(f, x.from)}
	for _, arg := range slices.Backward(args) {
		parts = append(parts, p.partAt(arg, parts[len(parts)-1].to))
	}
	return parts
}

// breaksLast reports whether it is enough to break the last argument of a call.
func (p *printer) breaksLast(x part) bool {
	parts := p.partsOfCall(x)
	for i, part := range parts[:len(parts)-1] {
		if !p.isFlat(part) || i > 0 && p.isBreak(part.from) {
			return false
		}
	}
	last := parts[len(parts)-1]
	if !p.canOpen(last) || len(p.comments[last.from]) > 0 {
		return false
	}
	return !p.isBreak(last.from) || !p.isFlat(last) || !p.fitsAlone(last)
}

// fitsAlone reports whether a part fits on a line of its own, one step to the right.
func (p *printer) fitsAlone(x part) bool {
	return p.indent+step+p.widthOf(x.from, x.to, p.indent) <= mostWidth
}

// canOpen reports whether something can start at the end of a line and go on in the next ones.
func (p *printer) canOpen(x part) bool {
	if x.parens == 0 {
		_, isLambda := x.expr.(ast.Fun)
		return isLambda || p.isBrackets(x)
	}
	if x.parens > 1 {
		return false
	}
	switch e := x.expr.(type) {
	case ast.Binop, ast.If, ast.Match, ast.Let, ast.LetPat, ast.LetRec, ast.Bind, ast.Do:
		return true
	case ast.App:
		return e.Pipe || p.staysInParens(x)
	}
	return p.staysInParens(x)
}

// opening returns the token after what has to stand in the line in which something opens.
func (p *printer) opening(x part) int {
	if x.parens > 0 {
		if !p.staysInParens(x) {
			return x.from + 1
		}
		return p.opening(x.inside())
	}
	switch e := x.expr.(type) {
	case ast.Fun:
		return p.find(lexer.TokArrow, x.from, x.to) + 1
	case ast.RecordCreate:
		return p.find(lexer.TokLBrace, x.from, x.to) + 1
	case ast.RecordUpdate:
		return p.partAt(e.Record, x.from+1).to + 1
	case ast.App:
		parts := p.partsOfCall(x)
		return p.opening(parts[len(parts)-1])
	}
	return x.from + 1
}

func (p *printer) call(x part, isLast bool, after int) {
	base := p.indent
	parts := p.partsOfCall(x)
	last := parts[len(parts)-1]
	if p.breaksLast(x) && p.fits(x.from, p.opening(last), 0) {
		p.flat(x.from, last.from)
		p.write(" ")
		if _, isLambda := last.expr.(ast.Fun); isLambda && last.parens == 1 && isLast && len(p.comments[last.to-1]) == 0 {
			p.skip(last.from)
			p.lambda(last.inside())
			p.skip(last.to - 1)
			return
		}
		p.expr(last, isLast, after)
		return
	}
	p.expr(parts[0], false, 0)
	for i, arg := range parts[1:] {
		p.newLine(base+step, arg.from)
		p.expr(arg, isLast && i == len(parts)-2, after)
	}
}

// lambda writes a function with its body in the next line.
func (p *printer) lambda(x part) {
	base := p.indent
	arrow := p.find(lexer.TokArrow, x.from, x.to)
	body := p.partAt(p.bodyOf(x.expr, arrow), arrow+1)
	p.flat(x.from, arrow+1)
	p.newLine(base+step, body.from)
	p.expr(body, true, 0)
}

// bodyOf returns a body without the functions for the parameters, which stand before a token.
func (p *printer) bodyOf(e ast.Expr, before int) ast.Expr {
	for {
		f, ok := e.(ast.Fun)
		if !ok || p.startOf(f.At) >= before {
			return e
		}
		e = f.Body
	}
}

// levels has the operators that stand next to each other without parentheses.
var levels = map[string]int{
	"Or": 1, "And": 2, "Eq": 3, "Neq": 3, "Lt": 3, "Gt": 3, "Leq": 3, "Geq": 3, "Cons": 5, "Add": 6, "Sub": 6, "Concat": 6, "Mul": 7, "Div": 7, "Mod": 7,
}

// levelOf returns the level of an operator and its sides, from left to right, or 0.
func levelOf(e ast.Expr) (level int, left, right ast.Expr) {
	switch e := e.(type) {
	case ast.Binop:
		return levels[e.Op], e.Left, e.Right
	case ast.App:
		if e.Pipe {
			return 4, e.Arg, e.Func
		}
	}
	return 0, nil, nil
}

// operands returns what stands between the operators of one level. There is one token between two of them.
func (p *printer) operands(x part) []part {
	level, left, right := levelOf(x.expr)
	first := p.partAt(left, x.from)
	second := p.partAt(right, first.to+1)
	sides := func(x part) []part {
		if l, _, _ := levelOf(x.expr); l == level && x.parens == 0 {
			return p.operands(x)
		}
		return []part{x}
	}
	return append(sides(first), sides(second)...)
}

func (p *printer) operators(x part, isLast bool, after int) {
	indent := p.indent
	if !p.isAtStart() {
		indent += step
	}
	parts := p.operands(x)
	last := parts[len(parts)-1]
	inFront := !p.isFlat(last) && p.opens(last)
	for i, part := range parts {
		if i > 0 && (p.isBreak(part.from-1) || p.isBreak(part.from)) || i < len(parts)-1 && !p.isFlat(part) {
			inFront = false
		}
	}
	if inFront && p.fits(x.from, p.opening(last), 0) {
		p.flat(x.from, last.from)
		p.write(" ")
		p.expr(last, isLast, after)
		return
	}
	p.expr(parts[0], false, 0)
	for i, part := range parts[1:] {
		p.newLine(indent, part.from-1)
		p.put(part.from - 1)
		p.write(" ")
		p.expr(part, isLast && i == len(parts)-2, after)
	}
}

// opens is canOpen for what can also be a call.
func (p *printer) opens(x part) bool {
	if e, isCall := x.expr.(ast.App); isCall && !e.Pipe && x.parens == 0 {
		return p.breaksLast(x)
	}
	return p.canOpen(x)
}

// ---------------------------------------------------------------------------
// If and match
// ---------------------------------------------------------------------------

func (p *printer) ifElse(x part) {
	e := x.expr.(ast.If)
	base := p.indent
	condition := p.partAt(e.Cond, x.from+1)
	then := p.partAt(e.ThenExpr, condition.to+1)
	other := p.partAt(e.ElseExpr, then.to+1)
	p.put(x.from)
	if p.isFlat(condition) && !p.isBreak(condition.from) && len(p.comments[condition.to]) == 0 && p.fits(condition.from, condition.to, len(" ")+len(" then")) {
		p.write(" ")
		p.flat(condition.from, condition.to)
		p.write(" ")
	} else {
		p.newLine(base+step, condition.from)
		p.expr(condition, true, 0)
		p.newLine(base, condition.to)
	}
	p.put(condition.to)
	p.newLine(base+step, then.from)
	p.expr(then, true, 0)
	p.newLine(base, then.to)
	p.put(then.to)
	if _, isIf := other.expr.(ast.If); isIf && other.parens == 0 && len(p.comments[other.from]) == 0 {
		p.write(" ")
		p.ifElse(other)
		return
	}
	p.newLine(base+step, other.from)
	p.expr(other, true, 0)
}

func (p *printer) match(x part) {
	e := x.expr.(ast.Match)
	base := p.indent
	value := p.partAt(e.Scrutinee, x.from+1)
	p.put(x.from)
	if !p.isBreak(value.from) && p.isFlat(value) && p.fits(value.from, value.to, 1) {
		p.write(" ")
		p.flat(value.from, value.to)
	} else {
		p.newLine(base+step, value.from)
		p.expr(value, true, 0)
	}
	for _, arm := range e.Arms {
		when := p.startOf(diag.Span{Line: int32(arm.Line), Col: int32(arm.Col) + 1})
		body := p.partAt(arm.Body, p.startOf(diag.Span{Line: int32(arm.BodyLine), Col: int32(arm.BodyCol) + 1}))
		p.newLine(base+step, when)
		p.put(when)
		p.write(" ")
		p.pattern(when+1, body.from-1)
		p.write(" ")
		p.put(body.from - 1)
		p.newLine(base+2*step, body.from)
		p.expr(body, true, 0)
	}
}

// pattern writes the pattern of an arm. Alternatives can have a line each.
func (p *printer) pattern(from, to int) {
	bars := []int{}
	broken := !p.fits(from, to, len(" ->"))
	depth := 0
	for i := from; i < to; i++ {
		switch p.tokens[i].Kind {
		case lexer.TokLParen, lexer.TokLBrack, lexer.TokLBrace:
			depth++
		case lexer.TokRParen, lexer.TokRBrack, lexer.TokRBrace:
			depth--
		case lexer.TokPipe:
			if depth == 0 {
				bars = append(bars, i)
				broken = broken || p.isBreak(i) || p.isBreak(i+1)
			}
		}
	}
	if !broken {
		p.flat(from, to)
		return
	}
	base := p.indent
	for _, bar := range bars {
		p.flat(from, bar)
		p.newLine(base+step, bar)
		from = bar
	}
	p.flat(from, to)
}

// ---------------------------------------------------------------------------
// Definitions and let
// ---------------------------------------------------------------------------

// definition writes name = body, or something like it: sign is the last token of what is before the body. If the body does not
// fit into the line, it starts in the next one, at an indentation. Only a list or a record opens in the same line. after is how
// much comes after it.
func (p *printer) definition(from, sign int, body part, indent, after int) {
	p.flat(from, sign+1)
	fits := p.isFlat(body) && p.fits(body.from, body.to, len(" ")+after)
	opens := p.isBrackets(body) && len(p.comments[body.from]) == 0
	if fits && !p.isBreak(body.from) || !fits && opens {
		p.write(" ")
		p.expr(body, true, after)
		return
	}
	p.newLine(indent, body.from)
	p.expr(body, true, after)
}

// line is a line of a let.
type line struct {
	start     int
	signature int // the end of the signature, if there is one, or 0
	sign      int // the last token before the body, if it is a definition, or 0
	body      part
}

func (p *printer) lineOf(start int, signature *ast.TypeAnnotation, name diag.Span, body ast.Expr) line {
	l := line{start: start}
	from := start
	if signature != nil {
		l.signature = p.startOf(name)
		from = l.signature
	}
	l.sign = p.find(lexer.TokEq, from, len(p.tokens))
	l.body = p.partAt(p.bodyOf(body, l.sign), l.sign+1)
	return l
}

// letLine returns the line of a let that starts at a token, and what comes after it.
func (p *printer) letLine(e ast.Expr, start int) (line, ast.Expr) {
	switch e := e.(type) {
	case ast.Let:
		return p.lineOf(start, e.Signature, e.NameAt, e.Body), e.InExpr
	case ast.LetPat:
		return p.lineOf(start, nil, diag.Span{}, e.Body), e.InExpr
	case ast.Bind:
		arrow := p.startOf(e.ArrowAt)
		return line{start: start, sign: arrow + 1, body: p.partAt(e.Body, arrow+2)}, e.InExpr
	case ast.Do:
		return line{start: start, body: p.partAt(e.Body, start)}, e.InExpr
	}
	panic(noLayout("this is no line of a let"))
}

// putLine writes a line of a let, where the current line starts.
func (p *printer) putLine(l line) {
	start, base := l.start, p.indent
	if l.signature > 0 {
		colon := p.find(lexer.TokColon, start, l.signature)
		p.flat(start, colon+1)
		p.typeSyntax(colon+1, l.signature, 0)
		p.newLine(base, l.signature)
		start = l.signature
	}
	if l.sign == 0 {
		p.expr(l.body, true, 0)
		return
	}
	p.definition(start, l.sign, l.body, base+step, 0)
}

// isShort reports whether a line can stand next to its let.
func (p *printer) isShort(l line, before string) bool {
	return l.signature == 0 && !p.isBreak(l.start) && p.isOneLine(l.start, l.body.to) && p.fits(l.start, l.body.to, len(before))
}

func (p *printer) let(x part) {
	base := p.indent
	let, isLet := x.expr.(ast.Let)
	_, several := x.expr.(ast.LetRec)
	if several || isLet && let.Recursive && p.tokens[x.from+1].Kind == lexer.TokRec {
		p.letRec(x)
		return
	}
	var lines []line
	e, start := x.expr, x.from+1
	var rest *part
	in := x.to
	for {
		l, next := p.letLine(e, start)
		lines = append(lines, l)
		if next == nil {
			break
		}
		e, start = next, l.body.to
		if p.tokens[start].Kind != lexer.TokIn {
			continue // the next line of the block
		}
		in = start
		after := p.partAt(next, in+1)
		if !isLetWithoutRec(next) || after.parens > 0 {
			rest = &after
			break
		}
		// let a = 1 in let b = 2 in is one block. What stands above the in and the let is above the next line now
		start = in + 2
		p.comments[start] = slices.Concat(p.comments[in], p.comments[in+1], p.comments[start])
		p.comments[in], p.comments[in+1] = nil, nil
	}
	p.put(x.from)
	switch {
	case rest == nil:
		p.write(" ")
		p.definition(lines[0].start, lines[0].sign, lines[0].body, base+2*step, 0)
		return
	case len(lines) == 1 && p.isShort(lines[0], " "):
		p.write(" ")
		p.flat(lines[0].start, lines[0].body.to)
	default:
		for _, l := range lines {
			p.newLine(base+step, l.start)
			p.putLine(l)
		}
	}
	p.in(in, *rest, base)
}

func isLetWithoutRec(e ast.Expr) bool {
	let, ok := e.(ast.Let)
	_, several := e.(ast.LetRec)
	return isLet(e) && !several && !(ok && let.Recursive)
}

// in writes what comes after a let.
func (p *printer) in(in int, rest part, base int) {
	// An in at the end of a line comes to the start of the next one
	stays := !p.isBreak(rest.from) || !p.isBreak(in) && len(p.comments[rest.from]) == 0
	p.newLine(base, in)
	p.put(in)
	if p.isFlat(rest) && stays && p.fits(rest.from, rest.to, 1) {
		p.write(" ")
		p.flat(rest.from, rest.to)
		return
	}
	p.newLine(base, rest.from)
	p.expr(rest, true, 0)
}

func (p *printer) letRec(x part) {
	base := p.indent
	var lines []line
	var rest ast.Expr
	start := x.from + 2
	switch e := x.expr.(type) {
	case ast.Let:
		lines, rest = append(lines, p.lineOf(start, e.Signature, e.NameAt, e.Body)), e.InExpr
	case ast.LetRec:
		rest = e.InExpr
		for _, b := range e.Bindings {
			l := p.lineOf(start, b.Signature, b.NameAt, b.Body)
			lines = append(lines, l)
			start = l.body.to + 1
		}
	}
	p.put(x.from)
	p.write(" ")
	p.put(x.from + 1)
	first := lines[0]
	switch {
	case len(lines) == 1 && p.isShort(first, " "):
		p.write(" ")
		p.flat(first.start, first.body.to)
	case len(lines) == 1 && rest == nil && first.signature == 0:
		p.write(" ")
		p.definition(first.start, first.sign, first.body, base+2*step, 0)
	default:
		for i, l := range lines {
			if i > 0 {
				p.newLine(base, l.start-1)
				p.put(l.start - 1)
			}
			p.newLine(base+step, l.start)
			p.putLine(l)
		}
	}
	if rest != nil {
		in := lines[len(lines)-1].body.to
		p.in(in, p.partAt(rest, in+1), base)
	}
}

func (p *printer) assert(x part) {
	base := p.indent
	value := p.partAt(x.expr.(ast.Assert).Expr, x.from+1)
	p.put(x.from)
	if value.parens == 1 && !p.isBreak(value.from) {
		p.write(" ")
		p.expr(value, true, 0)
		return
	}
	p.newLine(base+step, value.from)
	p.expr(value, true, 0)
}

// ---------------------------------------------------------------------------
// Declarations
// ---------------------------------------------------------------------------

// typeSyntax writes a type after a : or =, where the arrows outside of parentheses can start lines.
func (p *printer) typeSyntax(from, to, after int) {
	if !p.isBreak(from) && p.isOneLine(from, to) && p.fits(from, to, after+1) {
		p.write(" ")
		p.flat(from, to)
		return
	}
	base := p.indent
	depth := 0
	start := from
	for i := from; i < to; i++ {
		switch p.tokens[i].Kind {
		case lexer.TokLParen, lexer.TokLBrack, lexer.TokLBrace:
			depth++
		case lexer.TokRParen, lexer.TokRBrack, lexer.TokRBrace:
			depth--
		case lexer.TokArrow, lexer.TokFatArrow:
			end := i
			if p.tokens[i].Kind == lexer.TokFatArrow {
				end++
			}
			if depth == 0 {
				p.newLine(base+step, start)
				p.flat(start, end)
				start = end
			}
		}
	}
	p.newLine(base+step, start)
	p.flat(start, to)
}

// signature writes name : Type, with something of a width after it.
func (p *printer) signature(from, to, after int) {
	colon := p.find(lexer.TokColon, from, to)
	p.flat(from, colon+1)
	p.typeSyntax(colon+1, to, after)
}

// declaration writes the tokens of a declaration, which can start with an export in a line of its own.
func (p *printer) declaration(exprs []ast.Expr, from, to int) {
	if p.tokens[from].Kind == lexer.TokExport && !isExportOfNames(exprs) {
		p.put(from)
		from++
		if p.isBreak(from) {
			p.newLine(0, from)
		} else {
			p.write(" ")
		}
	}
	switch e := exprs[0].(type) {
	case ast.Export:
		p.flat(from, to)
	case ast.Import:
		p.imports(from, to)
	case ast.TypeAnnotation, ast.PlatformDecl, ast.ExternalDecl:
		p.signature(from, to, 0)
	case ast.TypeDecl:
		p.typeDecl(e, from, to)
	case ast.TraitDecl:
		where := p.find(lexer.TokWhere, from, to)
		p.flat(from, where+1)
		for i, m := range e.Methods {
			end := to
			if i+1 < len(e.Methods) {
				end = p.startOf(e.Methods[i+1].NameAt)
			}
			p.newLine(step, p.startOf(m.NameAt))
			p.signature(p.startOf(m.NameAt), end, 0)
		}
	case ast.ImplDecl:
		p.flat(from, p.find(lexer.TokWhere, from, to)+1)
		for _, m := range e.Methods {
			start := p.startOf(m.NameAt)
			sign := p.find(lexer.TokEq, start, to)
			p.newLine(step, start)
			p.definition(start, sign, p.partAt(p.bodyOf(m.Body, sign), sign+1), 2*step, 0)
		}
	case ast.TestDecl:
		p.test(e, from, to)
	case ast.LetRec:
		p.letRec(part{e, from, to, 0})
	case ast.Let:
		if p.tokens[from].Kind == lexer.TokLet && p.tokens[from+1].Kind == lexer.TokRec {
			p.letRec(part{e, from, to, 0})
			return
		}
		sign := p.find(lexer.TokEq, from, to)
		indent, body := step, p.bodyOf(e.Body, sign)
		if p.tokens[from].Kind == lexer.TokLet {
			indent = 2 * step
			// _ = (\_value -> match _value when () -> ()) e is what the parser makes of let () = e
			if call, ok := body.(ast.App); ok && e.Name == "_" {
				if f, ok := call.Func.(ast.Fun); ok && f.Param == ast.PatternValue {
					body = call.Arg
				}
			}
		}
		p.definition(from, sign, p.partAt(body, sign+1), indent, 0)
	default:
		panic(noLayout("this is no declaration"))
	}
}

func isExportOfNames(exprs []ast.Expr) bool {
	_, ok := exprs[0].(ast.Export)
	return ok
}

func (p *printer) test(e ast.TestDecl, from, to int) {
	sign := p.find(lexer.TokEq, from, to)
	p.flat(from, sign+1)
	start := sign + 1
	for i, body := range e.Body {
		x := part{body, start, to, 0}
		if _, isImport := body.(ast.Import); isImport {
			x.to = p.find(lexer.TokImport, start, to) + 1
			for x.to < to && (p.tokens[x.to].Line == p.tokens[x.to-1].Line || p.tokens[x.to].Col > p.tokens[start].Col || p.tokens[x.to].Kind == lexer.TokRParen) {
				x.to++
			}
		} else {
			x = p.partAt(body, start)
		}
		if len(e.Body) == 1 && !p.isBreak(start) && p.isFlat(x) && p.fits(x.from, x.to, 1) {
			p.write(" ")
		} else {
			p.newLine(step, start)
		}
		if i+1 < len(e.Body) && p.tokens[x.to].Line != e.Lines[i+1] {
			panic(noLayout("a line of a test ends early"))
		}
		p.expr(x, true, 0)
		start = x.to
	}
}

func (p *printer) typeDecl(e ast.TypeDecl, from, to int) {
	if e.External {
		p.flat(from, to)
		return
	}
	sign := p.find(lexer.TokEq, from, to)
	switch {
	case e.AliasType != nil:
		p.flat(from, sign+1)
		p.typeSyntax(sign+1, to, 0)
		return
	case p.tokens[sign+1].Kind == lexer.TokLBrace:
		p.flat(from, sign+1)
		p.write(" ")
		if len(e.RecordFields) == 0 || p.isOneLine(sign+1, to) && p.fits(sign+1, to, 0) {
			p.flat(sign+1, to)
			return
		}
		p.put(sign + 1)
		var starts []int
		for _, f := range e.RecordFields {
			starts = append(starts, p.startOf(f.At))
		}
		p.block(starts, to-1, func(i int) {
			end := to - 1
			if i+1 < len(starts) {
				end = starts[i+1]
			}
			if p.tokens[end-1].Kind == lexer.TokComma {
				end--
			}
			p.signature(starts[i], end, len(","))
		})
		return
	}
	// The first constructor can have a | too
	first := sign + 1
	if p.tokens[first].Kind == lexer.TokPipe {
		first++
	}
	if !p.isBreak(sign) && !p.isBreak(sign+1) && !p.isBreak(first) && p.isOneLine(first, to) && p.fits(from, sign+1, len(" ")+p.widthOf(first, to, 0)) {
		p.flat(from, sign+1)
		p.write(" ")
		p.skip(sign + 1)
		p.flat(first, to)
		return
	}
	p.flat(from, sign)
	p.newLine(step, sign)
	p.put(sign)
	p.write(" ")
	p.skip(sign + 1)
	for i, c := range e.Ctors {
		start, end := p.startOf(c.NameAt), to
		if i+1 < len(e.Ctors) {
			end = p.startOf(e.Ctors[i+1].NameAt) - 1
		}
		p.flat(start, end)
		if i+1 < len(e.Ctors) {
			p.newLine(step, end)
			p.put(end)
			p.write(" ")
		}
	}
}

// imports writes an import. Its names fill the lines.
func (p *printer) imports(from, to int) {
	if !p.has(lexer.TokLParen, from, to) || p.isOneLine(from, to) && p.fits(from, to, 0) {
		p.flat(from, to)
		return
	}
	base := p.indent
	open := p.find(lexer.TokLParen, from, to)
	p.flat(from, open+1)
	for i := open + 1; i < to-1; i += 2 {
		if i == open+1 || len(p.comments[i]) > 0 || p.col+len(" ")+p.widthOf(i, i+1, base)+len(",") > mostWidth {
			p.newLine(base+step, i)
		} else {
			p.write(" ")
		}
		p.put(i)
		p.write(",")
		if p.tokens[i+1].Kind == lexer.TokComma {
			p.skip(i + 1)
		}
	}
	p.newLine(base, to-1)
	p.put(to - 1)
}
