package parser

import (
	"fmt"
	"slices"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/lexer"
)

// A let has one line next to it, or several below it:
//
//	let x = 1 in x + 1
//
//	let
//	    println "Reading..."
//	    text <- readFile path
//	    size = length text
//	in Ok size
//
// Each line is a node of its own, with everything after it inside. docs/let-spec.md says what the lines
// mean.

// lineKind is what a line of a let is.
type lineKind int

const (
	effectLine     lineKind = iota // e
	definitionLine                 // name params = e, (pattern) = e, Task { ... } = e
	arrowLine                      // name <- e, (pattern) <- e, Task { ... } <- e
	signatureLine                  // name : Type, for the definition in the next line
)

// sign returns what stands between the two sides of a line.
func (k lineKind) sign() string {
	if k == arrowLine {
		return "<-"
	}
	return "="
}

// leftSide looks at the line of a let that starts here, without parsing it, and says of what kind it is. Names,
// literals and brackets can start all of them, and what comes after those decides. Lines start at col, so
// there the next one does.
//
// inner is the token that starts the last line of what is on the left side of = or <-, if that has several,
// apart from those in brackets. Otherwise it is the first token.
//
// The lexer knows nothing about <-, because x<-1 is a comparison everywhere else.
func (p *parser) leftSide(col int) (kind lineKind, inner lexer.Token) {
	first := p.peek()
	inner = first
	depth := 0
	for i := p.pos; i < len(p.tokens); i++ {
		tok := p.tokens[i]
		if depth == 0 && i > p.pos && tok.Line > first.Line && tok.Col <= col {
			return effectLine, first
		}
		start := inner
		if depth == 0 && i > p.pos && tok.Line > p.tokens[i-1].Line {
			start = tok
		}
		switch tok.Kind {
		case lexer.TokLParen, lexer.TokLBrack, lexer.TokLBrace:
			if depth == 0 {
				inner = start
			}
			depth++
			continue
		case lexer.TokRParen, lexer.TokRBrack, lexer.TokRBrace:
			if depth--; depth < 0 {
				return effectLine, first
			}
			continue
		case lexer.TokIdent, lexer.TokInt, lexer.TokFloat, lexer.TokString, lexer.TokBool, lexer.TokDot:
			inner = start
			continue
		case lexer.TokEOF:
			return effectLine, first
		}
		if depth > 0 {
			continue
		}
		switch {
		case i == p.pos:
			return effectLine, first
		case tok.Kind == lexer.TokEq:
			return definitionLine, inner
		case p.isArrow(i):
			return arrowLine, inner
		case tok.Kind == lexer.TokColon && !p.isMember(i):
			return signatureLine, inner
		}
		return effectLine, first
	}
	return effectLine, first
}

// isArrow reports whether a token and the next one are <-, without a space.
func (p *parser) isArrow(i int) bool {
	if i+1 >= len(p.tokens) || p.tokens[i].Kind != lexer.TokLt || p.tokens[i+1].Kind != lexer.TokMinus {
		return false
	}
	less, minus := p.tokens[i], p.tokens[i+1]
	return less.Line == minus.Line && less.Col+1 == minus.Col
}

func errorAtToken(tok lexer.Token, format string, args ...any) error {
	line, col := placeOf(tok)
	return &ParseError{Msg: fmt.Sprintf(format, args...), Line: line, Col: col}
}

// unexpected is the error for a token that cannot stand where it does. The message ends with the place.
func unexpected(tok lexer.Token, format string, args ...any) error {
	line, col := placeOf(tok)
	return errorAtToken(tok, "%s at line %d, col %d", fmt.Sprintf(format, args...), line, col+1)
}

// placeOf returns the line and the column of a token, which starts at 0. Token.Col counts from the brace in "${...}".
func placeOf(tok lexer.Token) (line, col int) {
	if tok.At.Line == 0 {
		return tok.Line, tok.Col
	}
	return int(tok.At.Line), int(tok.At.Col) - 1
}

// arrowWithoutLet is the error for a line x <- e outside of a let, which starts here.
func (p *parser) arrowWithoutLet(where string) error {
	return errorAtToken(p.peek(), "%s", noArrow(where))
}

// arrowEndsNothing is the error for let x <- e without 'in'.
func arrowEndsNothing(b ast.Bind, where string) error {
	return &ParseError{Msg: noArrow(where), Line: b.Line, Col: b.Col}
}

func noArrow(where string) string {
	return fmt.Sprintf("'<-' cannot be used %s without a let that has an 'in': there is nothing that an Err or Nothing could end. "+
		"Use 'match' to say what happens then. (To compare with a negative number, write x < -1)", where)
}

// ---------------------------------------------------------------------------
// Lines
// ---------------------------------------------------------------------------

// letLine is one line of a let.
type letLine struct {
	start lexer.Token
	kind  lineKind
	name  string      // of a definition
	pat   ast.Pattern // of a definition without a name, or before <-
	arrow diag.Span
	body  ast.Expr
	// What the line above says about the type of the name, or nil
	signature *ast.TypeAnnotation
}

// around returns the let with this line and what comes after it. start is where it begins.
func (l letLine) around(rest ast.Expr, start lexer.Token, col int, at diag.Span) ast.Expr {
	switch {
	case l.kind == effectLine:
		return ast.Do{Body: l.body, InExpr: rest, Line: l.start.Line, Col: col, At: at}
	case l.kind == arrowLine:
		return ast.Bind{Pat: l.pat, ArrowAt: l.arrow, Body: l.body, InExpr: rest, Line: l.start.Line, Col: col, At: at}
	case l.pat != nil:
		return ast.LetPat{Pat: l.pat, Body: l.body, InExpr: rest, Line: start.Line, Col: col, At: at}
	}
	return ast.Let{Name: l.name, NameAt: l.start.At, Signature: l.signature, Body: l.body, InExpr: rest, Line: start.Line, Col: col, At: at}
}

// parseLetLine parses a line of a let. What belongs to it is right of col, where lines start.
func (p *parser) parseLetLine(col int, block bool) (letLine, error) {
	defer p.startsLine()()
	kind, inner := p.leftSide(col)
	line := letLine{start: p.peek(), kind: kind}
	if line.kind == effectLine {
		var err error
		line.body, err = p.parseExpr()
		return line, err
	}
	if inner.Line > line.start.Line { // doThis, and x = 1 in the next line, further to the right
		msg := linesNextToLet
		if block {
			msg = tooFarRight
		}
		if p.paramsBeforeSign() {
			msg += parametersInOneLine
		}
		return line, errorAtToken(inner, "%s", msg)
	}
	if line.kind == signatureLine {
		nextTo := "'let'"
		if block {
			nextTo = ""
		}
		signature, err := p.parseLocalSignature(col, nextTo)
		if err != nil {
			return line, err
		}
		line, err = p.parseLetLine(col, block)
		line.signature = signature
		return line, err
	}
	var params []param
	var err error
	what := "this pattern"
	switch {
	case line.start.Kind == lexer.TokLParen:
		if line.pat, err = p.parseAtomPattern(); err != nil {
			return line, err
		}
	case line.start.Kind == lexer.TokIdent && !isUppercase(line.start.Value.(string)):
		line.name = line.start.Value.(string)
		what = "'" + line.name + "'"
		p.advance()
		if next := p.peek(); line.kind == arrowLine && (next.Kind == lexer.TokIdent || p.isPatternStart(next)) {
			return line, errorAtToken(line.start, "'%s <- ...' takes the value out of a Result or a Maybe, so it has no parameters. "+
				"For a function, write '=' in place of '<-'", line.name)
		}
		if params, err = p.parseParams(&line.start); err != nil {
			return line, err
		}
	case p.isRecordStart():
		if line.pat, err = p.parsePattern(); err != nil {
			return line, err
		}
	case p.isPatternStart(line.start):
		return line, errorAtToken(line.start, "a pattern in a let has to be in parentheses: (...) %s ...", line.kind.sign())
	}
	sign := p.peek()
	if line.kind == arrowLine && p.isArrow(p.pos) {
		p.advance()
		line.arrow = sign.At.To(p.peek().At)
		p.advance()
		if line.pat == nil {
			line.pat = ast.PVar{Name: line.name, At: line.start.At}
			if line.name == "_" {
				line.pat = ast.PWild{At: line.start.At}
			}
		}
	} else if sign.Kind == lexer.TokEq {
		p.advance()
	} else {
		return line, errorAtToken(line.start, "only a name, a name with parameters, a record or a pattern in parentheses can stand on the left side here")
	}

	next := p.peek()
	nextLine := next.Line > line.start.Line && next.Col <= col
	if nextLine && !block {
		kind, _ := p.leftSide(col)
		nextLine = kind != effectLine
	}
	if nextLine || next.Kind == lexer.TokIn || next.Kind == lexer.TokEOF {
		return line, errorAtToken(line.start, "%s has no value here: write it after '%s', on the same line or further to the right than the start of this one", what, line.kind.sign())
	}
	body, err := p.parseExpr()
	if err != nil {
		return line, err
	}
	line.body = p.function(params, body, line.start.Line)
	return line, nil
}

// parseLocalSignature parses the line name : Type above a local definition, and makes sure that the next line defines the name.
// Lines start at col. nextTo is the keyword that the signature stands next to, or "".
func (p *parser) parseLocalSignature(col int, nextTo string) (*ast.TypeAnnotation, error) {
	const noPattern = "only a name can have a signature, not a pattern"
	const noArrow = "only a definition with '=' can have a signature, not a line with '<-'"
	start, sign := p.peek(), p.tokens[p.pos+1]
	if start.Kind != lexer.TokIdent || isUppercase(start.Value.(string)) || sign.Kind == lexer.TokDot {
		return nil, errorAtToken(start, noPattern)
	}
	name := start.Value.(string)
	switch {
	case name == "_":
		return nil, errorAtToken(start, "only a name can have a signature, and _ is none")
	case name == "platform" && sign.Kind == lexer.TokIdent && p.tokens[p.pos+2].Kind == lexer.TokColon:
		return nil, errorAtToken(start, "'platform' can only stand at the top level of a module")
	case sign.Kind != lexer.TokColon:
		return nil, errorAtToken(start, "only a name can have a signature. Its parameters come in the definition below: write '%s : ...'", name)
	case nextTo != "":
		return nil, errorAtToken(start, "a signature has a line of its own, right above the definition: both go below the %s", nextTo)
	}
	from := p.pos
	saved := p.caseArmCol
	p.caseArmCol = max(saved, col)
	annotation, err := p.parseTypeAnnotation()
	p.caseArmCol = saved
	if p.endsEarly(from, col, err != nil) {
		return nil, errorAtToken(start, "the type in the signature of '%s' ends too early: what belongs to it is further to the right than the '%s'", name, name)
	}
	if err != nil {
		return nil, err
	}
	signature := annotation.(ast.TypeAnnotation)

	noDefinition := errorAtToken(start, "there is a signature for '%s', but no definition right below it", name)
	next, line := p.peek(), p.startOfLine()
	isDefined := line.Line > start.Line && line.Kind == lexer.TokIdent && line.Value == name
	switch {
	case isDefined && line.Col != col && (next.Kind == lexer.TokEq || next.At == line.At && p.isToplevelBinding()):
		return nil, errorAtToken(line, "the definition of '%s' has to start in the same column as its signature", name)
	case next.Kind == lexer.TokEq:
		return nil, errorAtToken(next, "a signature has a line of its own: write '%s : ...', and '%s = ...' in the next line, in the same column", name, name)
	case p.isArrow(p.pos):
		return nil, errorAtToken(start, noArrow)
	case next.Kind == lexer.TokEOF || next.Kind == lexer.TokIn:
		return nil, noDefinition
	case next.At != line.At:
		return nil, errorAtToken(next, "this does not belong to the type in the signature of '%s'", name)
	case next.Col != col:
		return nil, noDefinition
	}
	defines := func(what string) error {
		return errorAtToken(start, "there is a signature for '%s', but the next line %s '%s'. A signature stands right above the definition of its name", name, what, next.Value)
	}
	hasName := next.Kind == lexer.TokIdent && !isUppercase(next.Value.(string))
	switch kind, _ := p.leftSide(col); {
	case kind == arrowLine:
		return nil, errorAtToken(start, noArrow)
	case kind == signatureLine && hasName && next.Value == name:
		return nil, errorAtToken(next, "'%s' has two signatures", name)
	case kind == signatureLine && hasName:
		return nil, defines("is the signature of")
	case kind == definitionLine && !hasName:
		return nil, errorAtToken(start, noPattern)
	case kind == definitionLine && next.Value != name:
		return nil, defines("defines")
	case kind != definitionLine:
		return nil, noDefinition
	}
	return &signature, nil
}

// endsEarly reports whether what was parsed since a token goes on in another line of the let, which start at col. failed says
// that the next token was a mistake.
func (p *parser) endsEarly(from, col int, failed bool) bool {
	to := p.pos
	if failed {
		to = min(to+1, len(p.tokens))
	}
	for i := from + 1; i < to; i++ {
		tok := p.tokens[i]
		if tok.Kind == lexer.TokEOF || tok.Line > p.tokens[i-1].Line && tok.Col <= col && (canStartLine(tok.Kind) || tok.Kind == lexer.TokIn) {
			return true
		}
	}
	return false
}

// paramsBeforeSign reports whether there is a lower-case name and then only what can be a parameter before the = of the line
// that starts here, as in a definition. f x with y = 1 in the next line looks the same.
func (p *parser) paramsBeforeSign() bool {
	if first := p.peek(); first.Kind != lexer.TokIdent {
		return false
	}
	depth := 0
	for _, tok := range p.tokens[p.pos:] {
		switch {
		case tok.Kind == lexer.TokLParen:
			depth++
		case tok.Kind == lexer.TokRParen:
			depth--
		case tok.Kind == lexer.TokEOF:
			return false
		case depth > 0:
		case tok.Kind == lexer.TokEq:
			return true
		case tok.Kind != lexer.TokIdent || isUppercase(tok.Value.(string)):
			return false
		}
	}
	return false
}

// startsLine notes that a line of a let or a test starts here, and returns what ends that.
func (p *parser) startsLine() func() {
	saved := p.lineStart
	p.lineStart = p.pos
	return func() { p.lineStart = saved }
}

// negativeAtStartOfLine reports whether the next token is the minus of a number such as -1 that begins a line
// of a let or a test. Then it takes nothing away from the line above. In brackets that the line has opened, it does.
func (p *parser) negativeAtStartOfLine() bool {
	minus, before, after := p.peek(), p.tokens[p.pos-1], p.tokens[p.pos+1]
	if p.caseArmCol < 0 || minus.Col > p.caseArmCol || before.Line == minus.Line || after.Line > minus.Line || after.Col > minus.Col+1 {
		return false
	}
	closed := 0
	for i := p.pos - 1; i >= p.lineStart; i-- {
		switch p.tokens[i].Kind {
		case lexer.TokRParen, lexer.TokRBrack, lexer.TokRBrace:
			closed++
		case lexer.TokLParen, lexer.TokLBrack, lexer.TokLBrace:
			if closed--; closed < 0 {
				return false
			}
		}
	}
	return true
}

// isPatternStart reports whether a token can start a pattern that is more than a lower-case name.
func (p *parser) isPatternStart(tok lexer.Token) bool {
	return isPatternAtomStart(tok.Kind) && (tok.Kind != lexer.TokIdent || isUppercase(tok.Value.(string)))
}

// isRecordStart reports whether the name of a type and a brace come next: Task { or A.Task {
func (p *parser) isRecordStart() bool {
	for i := p.pos; i+1 < len(p.tokens); i += 2 {
		name, next := p.tokens[i], p.tokens[i+1]
		if name.Kind != lexer.TokIdent || !isUppercase(name.Value.(string)) {
			return false
		}
		if next.Kind != lexer.TokDot {
			return next.Kind == lexer.TokLBrace
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Let
// ---------------------------------------------------------------------------

func (p *parser) parseLet() (ast.Expr, error) {
	letTok := p.peek()
	p.advance() // consume 'let'
	next := p.peek()
	switch {
	case next.Kind == lexer.TokRec:
		return p.parseLetRec(letTok)
	case next.Line > letTok.Line && next.Col > letTok.Col && canStartLine(next.Kind):
		return p.parseLetBlock(letTok)
	case !canStartLine(next.Kind):
		return nil, errorAtToken(letTok, emptyLet)
	}

	// What belongs to the line has to be further right than the 'let'
	saved := p.caseArmCol
	if kind, _ := p.leftSide(letTok.Col); kind == signatureLine && next.Line > letTok.Line {
		if next.Col < letTok.Col && next.Col <= max(saved, 0) { // it belongs to something around the let
			return nil, errorAtToken(letTok, emptyLet)
		}
		return nil, errorAtToken(next, linesLeftOfLet)
	}
	p.caseArmCol = max(saved, letTok.Col)
	line, err := p.parseLetLine(letTok.Col, false)
	p.caseArmCol = saved
	if err != nil {
		return nil, err
	}
	rest, err := p.parseLetContinuation()
	if err != nil {
		return nil, err
	}
	if rest == nil {
		if err := p.afterOneLine(letTok, line); err != nil {
			return nil, err
		}
	}
	return line.around(rest, letTok, letTok.Col, p.since(letTok)), nil
}

// afterOneLine finds mistakes after a let with one line and without an 'in'.
func (p *parser) afterOneLine(letTok lexer.Token, line letLine) error {
	next := p.peek()
	if next.Kind == lexer.TokEq {
		if p.startOfLine().Line > line.start.Line {
			return errorAtToken(p.startOfLine(), linesNextToLet)
		}
		return errorAtToken(next, strayEquals)
	}
	if line.start.Line > letTok.Line && next.Line > line.start.Line && next.Col == line.start.Col && canStartLine(next.Kind) {
		return errorAtToken(line.start, linesLeftOfLet)
	}
	return nil
}

const (
	strayEquals    = "'=' cannot stand here. On its left side in a let, there can be a name, a name with parameters, a record or a pattern in parentheses"
	tooFarRight    = "this line is further to the right than the start of the line above it, so it belongs to that one. All lines of a let start in the same column"
	emptyLet       = "this let is empty: write a definition after it, or something to do"
	linesLeftOfLet = "the lines of a let have to be further to the right than the 'let'"
	linesNextToLet = "only one line can stand next to a let. If there are more, all of them go below the 'let', further to the right than it"

	paramsInOneLine     = "all parameters of '%s' have to start in the line of its name"
	parametersInOneLine = ". If this is one definition, all its parameters have to be in the line of its name"
)

// startOfLine returns the first token in the line of the next one.
func (p *parser) startOfLine() lexer.Token {
	i := min(p.pos, len(p.tokens)-1)
	for i > 0 && p.tokens[i-1].Line == p.tokens[i].Line {
		i--
	}
	return p.tokens[i]
}

// parseLetRec parses let rec f = ... and g = ...
func (p *parser) parseLetRec(letTok lexer.Token) (ast.Expr, error) {
	var bindings []ast.LetRecBinding
	// If the first definition is below the let, no other line can start in its column. If one has a signature, no other line
	// can start in the column of both. That goes for what belongs to this one only
	col, own := letTok.Col, 0
	if rec, name := p.peek(), p.tokens[p.pos+1]; rec.Line > letTok.Line {
		col = max(col, rec.Col)
	} else if name.Line > rec.Line {
		col = max(col, name.Col)
	}
	for first := true; first || p.peek().Kind == lexer.TokAnd; first = false {
		keyword := p.peek()
		p.advance() // consume 'rec' or 'and'
		done := p.startsLine()
		own = col
		var signature *ast.TypeAnnotation
		if kind, _ := p.leftSide(p.peek().Col); kind == signatureLine {
			nextTo := ""
			if p.peek().Line == keyword.Line && first {
				nextTo = "'let rec'"
			} else if p.peek().Line == keyword.Line {
				nextTo = "'and'"
			}
			own = max(col, p.peek().Col)
			var err error
			if signature, err = p.parseLocalSignature(p.peek().Col, nextTo); err != nil {
				return nil, err
			}
		}
		nameTok := p.peek()
		name, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		params, err := p.parseParams(&nameTok)
		if err != nil {
			return nil, err
		}
		if err := p.expect(lexer.TokEq); err != nil {
			return nil, err
		}
		saved := p.caseArmCol
		p.caseArmCol = max(saved, own)
		body, err := p.parseExpr()
		p.caseArmCol = saved
		done()
		if err != nil {
			return nil, err
		}
		line := nameTok.Line
		if first && signature == nil {
			line = letTok.Line
		}
		bindings = append(bindings, ast.LetRecBinding{Name: name, NameAt: nameTok.At, Signature: signature, Body: p.function(params, body, line), Line: line})
	}
	if next := p.peek(); next.Line > letTok.Line && next.Col == own && own > letTok.Col && canStartLine(next.Kind) {
		return nil, errorAtToken(next, "after 'let rec', there can only be definitions with 'and' between them. This line goes into a let of its own, after 'in'")
	}
	rest, err := p.parseLetContinuation()
	if err != nil {
		return nil, err
	}
	if len(bindings) == 1 {
		b := bindings[0]
		return ast.Let{Name: b.Name, NameAt: b.NameAt, Signature: b.Signature, Body: b.Body, InExpr: rest, Recursive: true, Line: b.Line, Col: letTok.Col, At: p.since(letTok)}, nil
	}
	return ast.LetRec{Bindings: bindings, InExpr: rest, Line: letTok.Line, Col: letTok.Col, At: p.since(letTok)}, nil
}

// parseLetContinuation parses 'in' and what comes after it. It returns nil if there is no 'in', as at the top
// level and in a test.
func (p *parser) parseLetContinuation() (ast.Expr, error) {
	if p.peek().Kind == lexer.TokIn {
		p.advance()
		return p.parseExpr()
	}
	return nil, nil
}

// canStartLine reports whether a token can start a line of a let.
func canStartLine(kind string) bool {
	switch kind {
	case lexer.TokIn, lexer.TokEOF, lexer.TokThen, lexer.TokElse, lexer.TokWhen, lexer.TokAnd,
		lexer.TokRParen, lexer.TokRBrack, lexer.TokRBrace, lexer.TokComma:
		return false
	}
	return true
}

// parseLetBlock parses the lines below a let, which all start in one column, and what comes after 'in'.
func (p *parser) parseLetBlock(letTok lexer.Token) (ast.Expr, error) {
	col := p.peek().Col
	var lines []letLine
	saved := p.caseArmCol
	p.caseArmCol = col // the next line does not belong to this one
	for p.peek().Col == col && canStartLine(p.peek().Kind) {
		line, err := p.parseLetLine(col, true)
		if err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	p.caseArmCol = saved
	if p.peek().Kind != lexer.TokIn {
		return nil, p.noIn(letTok, col)
	}
	p.advance()
	rest, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	for _, line := range slices.Backward(lines) {
		rest = line.around(rest, line.start, 0, p.since(line.start))
	}
	return rest, nil
}

// noIn says what is wrong if something else comes after the lines of a let than 'in'. The lines start at col.
func (p *parser) noIn(letTok lexer.Token, col int) error {
	next, start := p.peek(), p.startOfLine()
	begins := next.Kind == lexer.TokEOF || next.At == start.At // a line
	switch {
	case next.Kind != lexer.TokEOF && start.Col > col && (begins && canStartLine(next.Kind) || next.Kind == lexer.TokEq):
		return errorAtToken(start, tooFarRight)
	case next.Kind == lexer.TokEq:
		return errorAtToken(next, strayEquals)
	case begins && canStartLine(next.Kind) && next.Col >= letTok.Col:
		return errorAtToken(next, "there should be an 'in' before this, or it is a line of the let above and has to start in the same column as the others")
	case begins:
		return errorAtToken(letTok, "this let has no 'in': write 'in' below its lines, and then what the let gives")
	}
	return p.expect(lexer.TokIn)
}
