// Package parser implements the recursive descent parser for RexLang.
package parser

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/lexer"
)

// ParseError is returned for parser errors.
type ParseError struct {
	Msg  string
	Line int
	Col  int
}

func (e *ParseError) Error() string {
	return e.Msg
}

type parser struct {
	tokens         []lexer.Token
	pos            int
	caseArmCol     int  // offside rule column; -1 = unrestricted
	trailingLambda bool // when true, parseFun bounds body by indentation
}

func isUppercase(s string) bool {
	if s == "" {
		return false
	}
	return unicode.IsUpper([]rune(s)[0])
}

func (p *parser) peek() lexer.Token {
	if p.pos < len(p.tokens) {
		return p.tokens[p.pos]
	}
	return p.tokens[len(p.tokens)-1]
}

func (p *parser) advance() {
	p.pos++
}

// since returns the piece of the source from a token to the last one that was
// consumed.
func (p *parser) since(start lexer.Token) diag.Span { return start.At.To(p.tokens[p.pos-1].At) }

// function returns the function with some parameters, of which the body has just
// been parsed: f x y = body is f = \x -> \y -> body.
func (p *parser) function(params []lexer.Token, body ast.Expr, line int) ast.Expr {
	for _, param := range slices.Backward(params) {
		body = ast.Fun{Param: param.Value.(string), ParamAt: param.At, Body: body, Line: line, At: p.since(param)}
	}
	return body
}

func (p *parser) expect(kind string) error {
	tok := p.peek()
	if tok.Kind == kind {
		p.advance()
		return nil
	}
	return &ParseError{
		Msg:  fmt.Sprintf("expected '%s', got '%s' at line %d, col %d", kind, tok, tok.Line, tok.Col+1),
		Line: tok.Line,
		Col:  tok.Col,
	}
}

func (p *parser) expectIdent() (string, error) {
	tok := p.peek()
	if tok.Kind == lexer.TokIdent {
		p.advance()
		return tok.Value.(string), nil
	}
	return "", &ParseError{
		Msg:  fmt.Sprintf("expected identifier, got '%s' at line %d, col %d", tok, tok.Line, tok.Col+1),
		Line: tok.Line,
		Col:  tok.Col,
	}
}

// ---------------------------------------------------------------------------
// Atom parsing
// ---------------------------------------------------------------------------

func (p *parser) parseAtom() (ast.Expr, error) {
	tok := p.peek()
	switch tok.Kind {
	case lexer.TokInt:
		p.advance()
		return ast.IntLit{Value: tok.Value.(int), Line: tok.Line, At: tok.At}, nil
	case lexer.TokFloat:
		p.advance()
		return ast.FloatLit{Value: tok.Value.(float64), Line: tok.Line, At: tok.At}, nil
	case lexer.TokString:
		p.advance()
		return ast.StringLit{Value: tok.Value.(string), Line: tok.Line, At: tok.At}, nil
	case lexer.TokInterp:
		p.advance()
		parts := tok.Value.([]lexer.InterpPart)
		var exprParts []ast.Expr
		for _, part := range parts {
			if part.Literal {
				exprParts = append(exprParts, ast.StringLit{Value: part.Str, Line: tok.Line, At: tok.At})
			} else {
				expr, err := parseInterpolated(part.Tokens, tok.Line)
				if err != nil {
					return nil, err
				}
				exprParts = append(exprParts, expr)
			}
		}
		return ast.StringInterp{Parts: exprParts, Line: tok.Line, At: tok.At}, nil
	case lexer.TokTaggedInterp:
		p.advance()
		tv := tok.Value.(lexer.TaggedInterpValue)
		var fragments []string
		var values []ast.Expr
		for _, part := range tv.Parts {
			if part.Literal {
				fragments = append(fragments, part.Str)
			} else {
				expr, err := parseInterpolated(part.Tokens, tok.Line)
				if err != nil {
					return nil, err
				}
				values = append(values, expr)
			}
		}
		return ast.TaggedTemplate{Tag: tv.Tag, Strings: fragments, Values: values, Line: tok.Line, At: tok.At}, nil
	case lexer.TokBool:
		p.advance()
		return ast.BoolLit{Value: tok.Value.(bool), Line: tok.Line, At: tok.At}, nil
	case lexer.TokIdent:
		p.advance()
		name := tok.Value.(string)
		if isUppercase(name) {
			return p.parseUppercase(tok)
		}
		return p.parseFields(ast.Var{Name: name, Line: tok.Line, At: tok.At}, tok)
	case lexer.TokLBrace:
		// Record update: { expr | field = val, ... }
		p.advance() // consume '{'
		savedCAC := p.caseArmCol
		p.caseArmCol = -1
		recExpr, err := p.parseExpr()
		if err != nil {
			p.caseArmCol = savedCAC
			return nil, err
		}
		p.caseArmCol = savedCAC
		if err := p.expect(lexer.TokPipe); err != nil {
			return nil, err
		}
		var updates []ast.RecordFieldUpdate
		for {
			fname, err := p.expectIdent()
			if err != nil {
				return nil, err
			}
			path := []string{fname}
			for p.peek().Kind == lexer.TokDot {
				p.advance() // consume '.'
				next, err := p.expectIdent()
				if err != nil {
					return nil, err
				}
				path = append(path, next)
			}
			if err := p.expect(lexer.TokEq); err != nil {
				return nil, err
			}
			val, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			updates = append(updates, ast.RecordFieldUpdate{Path: path, Value: val})
			if p.peek().Kind == lexer.TokComma {
				p.advance()
			} else {
				break
			}
		}
		if err := p.expect(lexer.TokRBrace); err != nil {
			return nil, err
		}
		return ast.RecordUpdate{Record: recExpr, Updates: updates, Line: tok.Line, At: p.since(tok)}, nil

	case lexer.TokLParen:
		p.advance()
		if p.peek().Kind == lexer.TokRParen {
			p.advance()
			return ast.UnitLit{Line: tok.Line, At: p.since(tok)}, nil
		}
		first, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if p.peek().Kind == lexer.TokComma {
			items := []ast.Expr{first}
			for p.peek().Kind == lexer.TokComma {
				p.advance()
				item, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				items = append(items, item)
			}
			if err := p.expect(lexer.TokRParen); err != nil {
				return nil, err
			}
			return ast.TupleLit{Items: items, Line: tok.Line, At: p.since(tok)}, nil
		}
		if err := p.expect(lexer.TokRParen); err != nil {
			return nil, err
		}
		return first, nil
	case lexer.TokLBrack:
		p.advance()
		if p.peek().Kind == lexer.TokRBrack {
			p.advance()
			return ast.ListLit{Items: nil, Line: tok.Line, At: p.since(tok)}, nil
		}
		items := []ast.Expr{}
		item, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
		for p.peek().Kind == lexer.TokComma {
			p.advance()
			item, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		if err := p.expect(lexer.TokRBrack); err != nil {
			return nil, err
		}
		return ast.ListLit{Items: items, Line: tok.Line, At: p.since(tok)}, nil
	default:
		return nil, &ParseError{
			Msg:  fmt.Sprintf("unexpected token: '%s' at line %d, col %d", tok, tok.Line, tok.Col+1),
			Line: tok.Line,
			Col:  tok.Col,
		}
	}
}

// parseUppercase parses what starts with an uppercase name, which has been
// consumed: a constructor, A.name for what a module exports, a record
// Type { field = ... } or a method of an impl, Type:member.
func (p *parser) parseUppercase(tok lexer.Token) (ast.Expr, error) {
	name := tok.Value.(string)
	module, last := "", tok
	if p.peek().Kind == lexer.TokDot {
		p.advance()
		last = p.peek()
		member, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		if !isUppercase(member) {
			return p.parseFields(ast.DotAccess{ModuleName: name, FieldName: member, Line: tok.Line, At: p.since(tok)}, tok)
		}
		module, name = name, member
	}
	qualified := name
	if module != "" {
		qualified = module + "." + name
	}
	if p.peek().Kind == lexer.TokLBrace {
		return p.parseRecordCreate(qualified, tok)
	}
	// Type:member has no space on either side. x : Int and Std:List in an import
	// are something else.
	if colon := p.peek(); colon.Kind == lexer.TokColon && isRightAfter(colon, last) && p.pos+1 < len(p.tokens) {
		if next := p.tokens[p.pos+1]; next.Kind == lexer.TokIdent && next.Line == colon.Line && next.Col == colon.Col+1 && !isUppercase(next.Value.(string)) {
			p.advance() // consume ':'
			p.advance() // consume member
			return ast.TypeMember{TypeName: qualified, Member: next.Value.(string), Line: tok.Line, At: p.since(tok)}, nil
		}
	}
	if module != "" {
		return ast.DotAccess{ModuleName: module, FieldName: name, Line: tok.Line, At: p.since(tok)}, nil
	}
	return ast.Var{Name: name, Line: tok.Line, At: tok.At}, nil
}

// isRightAfter reports whether a token follows a name without a space.
func isRightAfter(tok, name lexer.Token) bool {
	return tok.Line == name.Line && tok.Col == name.Col+utf8.RuneCountInString(name.Value.(string))
}

// parseFields parses .field, any number of times, after an expression that starts
// with a certain token.
func (p *parser) parseFields(record ast.Expr, start lexer.Token) (ast.Expr, error) {
	for p.peek().Kind == lexer.TokDot {
		p.advance()
		field, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		record = ast.FieldAccess{Record: record, Field: field, Line: start.Line, At: p.since(start)}
	}
	return record, nil
}

// parseRecordCreate parses { field = value, ... } after the name of a type, which
// starts with a certain token.
func (p *parser) parseRecordCreate(typeName string, start lexer.Token) (ast.Expr, error) {
	p.advance() // consume '{'
	var fields []ast.RecordFieldExpr
	for p.peek().Kind != lexer.TokRBrace {
		name, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		if err := p.expect(lexer.TokEq); err != nil {
			return nil, err
		}
		value, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		fields = append(fields, ast.RecordFieldExpr{Name: name, Value: value})
		if p.peek().Kind == lexer.TokComma {
			p.advance()
		}
	}
	if err := p.expect(lexer.TokRBrace); err != nil {
		return nil, err
	}
	return ast.RecordCreate{TypeName: typeName, Fields: fields, Line: start.Line, At: p.since(start)}, nil
}

// parseInterpolated parses what stands between "${" and "}" in a string, which
// is one expression. line is where the string starts.
func parseInterpolated(tokens []lexer.Token, line int) (ast.Expr, error) {
	p := &parser{tokens: tokens, caseArmCol: -1}
	if p.peek().Kind == lexer.TokEOF {
		return nil, &ParseError{Msg: fmt.Sprintf("\"${}\" is empty at line %d: write an expression between the braces", line), Line: line}
	}
	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if tok := p.peek(); tok.Kind != lexer.TokEOF {
		return nil, &ParseError{
			Msg:  fmt.Sprintf("unexpected '%s' at line %d: \"${...}\" takes a single expression", tok, tok.Line),
			Line: tok.Line,
			Col:  tok.Col,
		}
	}
	return expr, nil
}

// ---------------------------------------------------------------------------
// Application
// ---------------------------------------------------------------------------

func isAtomStart(kind string) bool {
	switch kind {
	case lexer.TokInt, lexer.TokFloat, lexer.TokString, lexer.TokInterp, lexer.TokTaggedInterp, lexer.TokBool,
		lexer.TokIdent, lexer.TokLParen, lexer.TokLBrack, lexer.TokLBrace:
		return true
	}
	return false
}

func (p *parser) parseApp() (ast.Expr, error) {
	start := p.peek()
	f, err := p.parseAtom()
	if err != nil {
		return nil, err
	}
	for isAtomStart(p.peek().Kind) {
		if p.caseArmCol >= 0 && p.peek().Col <= p.caseArmCol {
			break
		}
		argLine := p.peek().Line
		arg, err := p.parseAtom()
		if err != nil {
			return nil, err
		}
		f = ast.App{Func: f, Arg: arg, Line: argLine, At: p.since(start)}
	}
	// Trailing lambda: unparenthesized \ as last argument
	if p.peek().Kind == lexer.TokBackslash {
		if p.caseArmCol >= 0 && p.peek().Col <= p.caseArmCol {
			return f, nil
		}
		lamLine := p.peek().Line
		p.trailingLambda = true
		lambda, err := p.parseFun()
		p.trailingLambda = false
		if err != nil {
			return nil, err
		}
		f = ast.App{Func: f, Arg: lambda, Line: lamLine, At: p.since(start)}
	}
	return f, nil
}

// ---------------------------------------------------------------------------
// Unary minus
// ---------------------------------------------------------------------------

func (p *parser) parseUnary() (ast.Expr, error) {
	if start := p.peek(); start.Kind == lexer.TokMinus {
		p.advance()
		e, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return ast.UnaryMinus{Expr: e, Line: start.Line, At: p.since(start)}, nil
	}
	return p.parseApp()
}

// ---------------------------------------------------------------------------
// Multiplicative
// ---------------------------------------------------------------------------

func (p *parser) parseMult() (ast.Expr, error) {
	start := p.peek()
	lhs, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for {
		opTok := p.peek()
		k := opTok.Kind
		if k == lexer.TokStar || k == lexer.TokSlash || k == lexer.TokPercent {
			p.advance()
			rhs, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			op := map[string]string{
				lexer.TokStar:    "Mul",
				lexer.TokSlash:   "Div",
				lexer.TokPercent: "Mod",
			}[k]
			lhs = ast.Binop{Op: op, Left: lhs, Right: rhs, Line: opTok.Line, At: p.since(start)}
		} else {
			break
		}
	}
	return lhs, nil
}

// ---------------------------------------------------------------------------
// Additive
// ---------------------------------------------------------------------------

func (p *parser) parseAdd() (ast.Expr, error) {
	start := p.peek()
	lhs, err := p.parseMult()
	if err != nil {
		return nil, err
	}
	for {
		opTok := p.peek()
		k := opTok.Kind
		if k == lexer.TokPlusPlus || k == lexer.TokPlus || k == lexer.TokMinus {
			p.advance()
			rhs, err := p.parseMult()
			if err != nil {
				return nil, err
			}
			op := map[string]string{
				lexer.TokPlusPlus: "Concat",
				lexer.TokPlus:     "Add",
				lexer.TokMinus:    "Sub",
			}[k]
			lhs = ast.Binop{Op: op, Left: lhs, Right: rhs, Line: opTok.Line, At: p.since(start)}
		} else {
			break
		}
	}
	return lhs, nil
}

// ---------------------------------------------------------------------------
// Cons (right-associative)
// ---------------------------------------------------------------------------

func (p *parser) parseCons() (ast.Expr, error) {
	start := p.peek()
	lhs, err := p.parseAdd()
	if err != nil {
		return nil, err
	}
	if p.peek().Kind == lexer.TokColonColon {
		line := p.peek().Line
		p.advance()
		rhs, err := p.parseCons()
		if err != nil {
			return nil, err
		}
		return ast.Binop{Op: "Cons", Left: lhs, Right: rhs, Line: line, At: p.since(start)}, nil
	}
	return lhs, nil
}

// ---------------------------------------------------------------------------
// Comparison (non-associative)
// ---------------------------------------------------------------------------

func (p *parser) parseCompare() (ast.Expr, error) {
	start := p.peek()
	lhs, err := p.parsePipe()
	if err != nil {
		return nil, err
	}
	opMap := map[string]string{
		lexer.TokLt:     "Lt",
		lexer.TokGt:     "Gt",
		lexer.TokLtEq:   "Leq",
		lexer.TokGtEq:   "Geq",
		lexer.TokEqEq:   "Eq",
		lexer.TokBangEq: "Neq",
	}
	opTok := p.peek()
	k := opTok.Kind
	if op, ok := opMap[k]; ok {
		p.advance()
		rhs, err := p.parsePipe()
		if err != nil {
			return nil, err
		}
		return ast.Binop{Op: op, Left: lhs, Right: rhs, Line: opTok.Line, At: p.since(start)}, nil
	}
	return lhs, nil
}

// ---------------------------------------------------------------------------
// Logical and
// ---------------------------------------------------------------------------

func (p *parser) parseLogicAnd() (ast.Expr, error) {
	start := p.peek()
	lhs, err := p.parseCompare()
	if err != nil {
		return nil, err
	}
	for p.peek().Kind == lexer.TokAmpAmp {
		line := p.peek().Line
		p.advance()
		rhs, err := p.parseCompare()
		if err != nil {
			return nil, err
		}
		lhs = ast.Binop{Op: "And", Left: lhs, Right: rhs, Line: line, At: p.since(start)}
	}
	return lhs, nil
}

// ---------------------------------------------------------------------------
// Logical or
// ---------------------------------------------------------------------------

func (p *parser) parseLogicOr() (ast.Expr, error) {
	start := p.peek()
	lhs, err := p.parseLogicAnd()
	if err != nil {
		return nil, err
	}
	for p.peek().Kind == lexer.TokPipePipe {
		line := p.peek().Line
		p.advance()
		rhs, err := p.parseLogicAnd()
		if err != nil {
			return nil, err
		}
		lhs = ast.Binop{Op: "Or", Left: lhs, Right: rhs, Line: line, At: p.since(start)}
	}
	return lhs, nil
}

// ---------------------------------------------------------------------------
// Pipe: x |> f => App(f, x), except that x is evaluated first
// ---------------------------------------------------------------------------

func (p *parser) parsePipe() (ast.Expr, error) {
	start := p.peek()
	lhs, err := p.parseCons()
	if err != nil {
		return nil, err
	}
	for p.peek().Kind == lexer.TokPipeGt {
		line := p.peek().Line
		p.advance()
		rhs, err := p.parseCons()
		if err != nil {
			return nil, err
		}
		lhs = ast.App{Func: rhs, Arg: lhs, Pipe: true, Line: line, At: p.since(start)}
	}
	return lhs, nil
}

// ---------------------------------------------------------------------------
// Let
// ---------------------------------------------------------------------------

func (p *parser) parseLet() (ast.Expr, error) {
	letTok := p.peek()
	p.advance() // consume 'let'

	// Let-block: let followed by indented bindings on the next line(s), then 'in'.
	//   let
	//       a = 1
	//       b = a + 2
	//   in a + b
	// Detected when the next token is on a different line and indented past 'let'.
	if p.peek().Line > letTok.Line && p.peek().Col > letTok.Col &&
		(p.peek().Kind == lexer.TokLParen ||
			(p.peek().Kind == lexer.TokIdent && !isUppercase(p.peek().Value.(string)))) {
		return p.parseLetBlock()
	}

	if p.peek().Kind == lexer.TokLParen {
		pat, err := p.parseAtomPattern()
		if err != nil {
			return nil, err
		}
		if err := p.expect(lexer.TokEq); err != nil {
			return nil, err
		}
		body, err := p.parseLetBody(letTok.Col)
		if err != nil {
			return nil, err
		}
		inExpr, err := p.parseLetContinuation(letTok.Col)
		if err != nil {
			return nil, err
		}
		return ast.LetPat{Pat: pat, Body: body, InExpr: inExpr, Line: letTok.Line, Col: letTok.Col, At: p.since(letTok)}, nil
	}

	recursive := p.peek().Kind == lexer.TokRec
	if recursive {
		p.advance()
	}
	nameAt := p.peek().At
	name, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	params := p.parseParams()
	if err := p.expect(lexer.TokEq); err != nil {
		return nil, err
	}

	body, err := p.parseLetBody(letTok.Col)
	if err != nil {
		return nil, err
	}
	body = p.function(params, body, letTok.Line)

	// Mutual recursion: let rec f = ... and g = ...
	if recursive && p.peek().Kind == lexer.TokAnd {
		bindings := []ast.LetRecBinding{{Name: name, NameAt: nameAt, Body: body, Line: letTok.Line}}
		for p.peek().Kind == lexer.TokAnd {
			p.advance()
			nameTok := p.peek()
			name2, err := p.expectIdent()
			if err != nil {
				return nil, err
			}
			params2 := p.parseParams()
			if err := p.expect(lexer.TokEq); err != nil {
				return nil, err
			}
			body2, err := p.parseLetBody(letTok.Col)
			if err != nil {
				return nil, err
			}
			body2 = p.function(params2, body2, nameTok.Line)
			bindings = append(bindings, ast.LetRecBinding{Name: name2, NameAt: nameTok.At, Body: body2, Line: nameTok.Line})
		}
		inExpr, err := p.parseLetContinuation(letTok.Col)
		if err != nil {
			return nil, err
		}
		return ast.LetRec{Bindings: bindings, InExpr: inExpr, Line: letTok.Line, Col: letTok.Col, At: p.since(letTok)}, nil
	}

	inExpr, err := p.parseLetContinuation(letTok.Col)
	if err != nil {
		return nil, err
	}

	return ast.Let{Name: name, NameAt: nameAt, Body: body, InExpr: inExpr, Recursive: recursive, Line: letTok.Line, Col: letTok.Col, At: p.since(letTok)}, nil
}

// parseParams parses the parameters of a definition, if it has any.
func (p *parser) parseParams() []lexer.Token {
	var params []lexer.Token
	for p.peek().Kind == lexer.TokIdent {
		params = append(params, p.peek())
		p.advance()
	}
	return params
}

// parseLetBody parses the RHS of a let binding, bounded so it cannot extend
// to tokens at letCol or before (tokens must be indented past the 'let').
func (p *parser) parseLetBody(letCol int) (ast.Expr, error) {
	savedCAC := p.caseArmCol
	// Tighten the column bound: body tokens must be past letCol.
	if p.caseArmCol < 0 || letCol > p.caseArmCol {
		p.caseArmCol = letCol
	}
	body, err := p.parseExpr()
	p.caseArmCol = savedCAC
	return body, err
}

// parseLetContinuation parses the continuation after a let body.
// Explicit 'in' is required — no implicit continuation.
// Returns nil when no 'in' is found (top-level / test body).
func (p *parser) parseLetContinuation(_ int) (ast.Expr, error) {
	if p.peek().Kind == lexer.TokIn {
		p.advance()
		return p.parseExpr()
	}
	return nil, nil
}

// ---------------------------------------------------------------------------
// Let-block: let\n    a = 1\n    b = 2\nin expr
// ---------------------------------------------------------------------------

func (p *parser) parseLetBlock() (ast.Expr, error) {
	// A let-block binding is either:
	//   name [params] = body       → Let (or nested Fun for params)
	//   (pat) = body               → LetPat
	type letBinding struct {
		name  string      // non-empty for named bindings
		pat   ast.Pattern // non-nil for pattern bindings
		body  ast.Expr
		start lexer.Token
	}
	bindingCol := p.peek().Col
	var bindings []letBinding

	isBindingStart := func() bool {
		tok := p.peek()
		if tok.Col != bindingCol {
			return false
		}
		if tok.Kind == lexer.TokLParen {
			return true
		}
		if tok.Kind == lexer.TokIdent && !isUppercase(tok.Value.(string)) {
			return true
		}
		return false
	}

	// Use caseArmCol to bound each binding body so it doesn't consume the next binding.
	savedCAC := p.caseArmCol
	p.caseArmCol = bindingCol
	for isBindingStart() {
		start := p.peek()
		if start.Kind == lexer.TokLParen {
			// Pattern binding: (a, b) = expr
			pat, err := p.parseAtomPattern()
			if err != nil {
				p.caseArmCol = savedCAC
				return nil, err
			}
			if err := p.expect(lexer.TokEq); err != nil {
				p.caseArmCol = savedCAC
				return nil, err
			}
			body, err := p.parseExpr()
			if err != nil {
				p.caseArmCol = savedCAC
				return nil, err
			}
			bindings = append(bindings, letBinding{pat: pat, body: body, start: start})
		} else {
			// Named binding: name [params] = body
			name, err := p.expectIdent()
			if err != nil {
				p.caseArmCol = savedCAC
				return nil, err
			}
			params := p.parseParams()
			if err := p.expect(lexer.TokEq); err != nil {
				p.caseArmCol = savedCAC
				return nil, err
			}
			body, err := p.parseExpr()
			if err != nil {
				p.caseArmCol = savedCAC
				return nil, err
			}
			body = p.function(params, body, start.Line)
			bindings = append(bindings, letBinding{name: name, body: body, start: start})
		}
	}
	p.caseArmCol = savedCAC

	if len(bindings) == 0 {
		return nil, &ParseError{
			Msg:  "expected bindings in let block",
			Line: p.peek().Line,
			Col:  p.peek().Col,
		}
	}

	if err := p.expect(lexer.TokIn); err != nil {
		return nil, err
	}
	inExpr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}

	// Desugar: [a=1, (x,y)=pair, c=3] + inExpr
	//   → Let{a,1, LetPat{(x,y),pair, Let{c,3, inExpr}}}
	var result ast.Expr = inExpr
	for i := len(bindings) - 1; i >= 0; i-- {
		b := bindings[i]
		if b.pat != nil {
			result = ast.LetPat{Pat: b.pat, Body: b.body, InExpr: result, Line: b.start.Line, At: p.since(b.start)}
		} else {
			result = ast.Let{Name: b.name, NameAt: b.start.At, Body: b.body, InExpr: result, Line: b.start.Line, At: p.since(b.start)}
		}
	}
	return result, nil
}

// ---------------------------------------------------------------------------
// If
// ---------------------------------------------------------------------------

func (p *parser) parseIf() (ast.Expr, error) {
	ifTok := p.peek()
	p.advance() // consume 'if'
	cond, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if err := p.expect(lexer.TokThen); err != nil {
		return nil, err
	}
	then, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if err := p.expect(lexer.TokElse); err != nil {
		return nil, err
	}
	els, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	return ast.If{Cond: cond, ThenExpr: then, ElseExpr: els, Line: ifTok.Line, Col: ifTok.Col, At: p.since(ifTok)}, nil
}

// ---------------------------------------------------------------------------
// Fun
// ---------------------------------------------------------------------------

func (p *parser) parseFun() (ast.Expr, error) {
	start := p.peek()
	p.advance() // consume '\'
	params := p.parseParams()
	if tok := p.peek(); tok.Kind != lexer.TokArrow {
		return nil, &ParseError{
			Msg:  fmt.Sprintf("expected parameter or '->', got '%s' at line %d, col %d", tok, tok.Line, tok.Col+1),
			Line: tok.Line,
			Col:  tok.Col,
		}
	}
	arrow := p.peek()
	p.advance() // consume '->'
	if len(params) == 0 {
		return nil, &ParseError{
			Msg:  fmt.Sprintf("fn requires at least one parameter at line %d, col %d", arrow.Line, arrow.Col+1),
			Line: arrow.Line,
			Col:  arrow.Col,
		}
	}
	// Trailing lambda: bound body by indentation so it terminates
	// when the next token drops to/below the body's start column.
	// The flag stays set for the body, so a lambda in there sets a limit of its own. It can start on this
	// line and have its body on the next one, which is left of the limit of this one. A trailing lambda in the
	// body clears the flag, so what was there before is kept here.
	saved, trailing := p.caseArmCol, p.trailingLambda
	if trailing {
		p.caseArmCol = p.peek().Col - 1
	}
	body, err := p.parseExpr()
	p.caseArmCol = saved
	if err != nil {
		return nil, err
	}
	fun := p.function(params, body, start.Line).(ast.Fun)
	fun.At = p.since(start)
	return fun, nil
}

// ---------------------------------------------------------------------------
// Patterns
// ---------------------------------------------------------------------------

func (p *parser) parseAtomPattern() (ast.Pattern, error) {
	tok := p.peek()
	if tok.Kind == lexer.TokIdent {
		name := tok.Value.(string)
		if name == "_" {
			p.advance()
			return ast.PWild{At: tok.At}, nil
		}
		if !isUppercase(name) {
			p.advance()
			return ast.PVar{Name: name, At: tok.At}, nil
		}
		// Uppercase ident as atom pattern — nullary constructor (no args).
		// This allows constructors like Nothing to appear as arguments
		// to other constructors (e.g. Just Nothing) and inside tuples.
		name = p.parseTypeName()
		return ast.PCtor{Name: name, Args: nil, At: p.since(tok)}, nil
	}
	switch tok.Kind {
	case lexer.TokInt:
		p.advance()
		return ast.PInt{Value: tok.Value.(int), At: tok.At}, nil
	case lexer.TokFloat:
		p.advance()
		return ast.PFloat{Value: tok.Value.(float64), At: tok.At}, nil
	case lexer.TokString:
		p.advance()
		return ast.PString{Value: tok.Value.(string), At: tok.At}, nil
	case lexer.TokBool:
		p.advance()
		return ast.PBool{Value: tok.Value.(bool), At: tok.At}, nil
	case lexer.TokLParen:
		p.advance()
		if p.peek().Kind == lexer.TokRParen {
			p.advance()
			return ast.PUnit{At: p.since(tok)}, nil
		}
		first, err := p.parsePattern()
		if err != nil {
			return nil, err
		}
		if p.peek().Kind == lexer.TokComma {
			pats := []ast.Pattern{first}
			for p.peek().Kind == lexer.TokComma {
				p.advance()
				pat, err := p.parsePattern()
				if err != nil {
					return nil, err
				}
				pats = append(pats, pat)
			}
			if err := p.expect(lexer.TokRParen); err != nil {
				return nil, err
			}
			return ast.PTuple{Pats: pats, At: p.since(tok)}, nil
		}
		if err := p.expect(lexer.TokRParen); err != nil {
			return nil, err
		}
		return first, nil
	case lexer.TokLBrack:
		p.advance()
		if p.peek().Kind == lexer.TokRBrack {
			p.advance()
			return ast.PNil{At: p.since(tok)}, nil
		}
		items := []ast.Pattern{}
		item, err := p.parseAtomPattern()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
		for p.peek().Kind == lexer.TokComma {
			p.advance()
			item, err := p.parseAtomPattern()
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		var tail ast.Pattern // [] if it is not given
		if p.peek().Kind == lexer.TokPipe {
			p.advance()
			tail, err = p.parseAtomPattern()
			if err != nil {
				return nil, err
			}
		}
		if err := p.expect(lexer.TokRBrack); err != nil {
			return nil, err
		}
		at := p.since(tok)
		if tail == nil {
			tail = ast.PNil{At: at}
		}
		for _, item := range slices.Backward(items) {
			tail = ast.PCons{Head: item, Tail: tail, At: at}
		}
		return tail, nil
	}
	return nil, &ParseError{
		Msg:  fmt.Sprintf("expected pattern, got '%s' at line %d, col %d", tok, tok.Line, tok.Col+1),
		Line: tok.Line,
		Col:  tok.Col,
	}
}

func isPatternAtomStart(kind string) bool {
	if kind == lexer.TokIdent {
		return true
	}
	switch kind {
	case lexer.TokInt, lexer.TokFloat, lexer.TokString, lexer.TokBool,
		lexer.TokLParen, lexer.TokLBrack:
		return true
	}
	return false
}

func (p *parser) parsePattern() (ast.Pattern, error) {
	tok := p.peek()
	if tok.Kind == lexer.TokIdent && isUppercase(tok.Value.(string)) {
		name := p.parseTypeName()
		// Record pattern: Person { name = n, age = a }
		if p.peek().Kind == lexer.TokLBrace {
			p.advance() // consume '{'
			var fields []ast.PRecordField
			for p.peek().Kind != lexer.TokRBrace {
				fname, err := p.expectIdent()
				if err != nil {
					return nil, err
				}
				if err := p.expect(lexer.TokEq); err != nil {
					return nil, err
				}
				pat, err := p.parsePattern()
				if err != nil {
					return nil, err
				}
				fields = append(fields, ast.PRecordField{Name: fname, Pat: pat})
				if p.peek().Kind == lexer.TokComma {
					p.advance()
				}
			}
			if err := p.expect(lexer.TokRBrace); err != nil {
				return nil, err
			}
			return ast.PRecord{TypeName: name, Fields: fields, At: p.since(tok)}, nil
		}
		var args []ast.Pattern
		for {
			t := p.peek()
			if isPatternAtomStart(t.Kind) {
				arg, err := p.parseAtomPattern()
				if err != nil {
					return nil, err
				}
				args = append(args, arg)
			} else {
				break
			}
		}
		return ast.PCtor{Name: name, Args: args, At: p.since(tok)}, nil
	}
	return p.parseAtomPattern()
}

// ---------------------------------------------------------------------------
// Match
// ---------------------------------------------------------------------------

func (p *parser) parseMatch() (ast.Expr, error) {
	matchTok := p.peek()
	p.advance() // consume 'match'
	scrutinee, err := p.parseExpr()
	if err != nil {
		return nil, err
	}

	if p.peek().Kind != lexer.TokWhen {
		tok := p.peek()
		return nil, &ParseError{
			Msg:  fmt.Sprintf("expected 'when' after match expression, got '%s' at line %d, col %d", tok, tok.Line, tok.Col+1),
			Line: tok.Line,
			Col:  tok.Col,
		}
	}
	firstWhenCol := p.peek().Col
	saved := p.caseArmCol
	p.caseArmCol = firstWhenCol

	var arms []ast.MatchArm
	for p.peek().Kind == lexer.TokWhen && p.peek().Col == firstWhenCol {
		whenTok := p.peek()
		p.advance() // consume 'when'
		pat, err := p.parsePattern()
		if err != nil {
			return nil, err
		}
		if err := p.expect(lexer.TokArrow); err != nil {
			return nil, err
		}
		bodyTok := p.peek()
		body, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		// Check for stray expressions: if the next token is indented past 'when'
		// but isn't 'when' itself, the user likely wrote multiple expressions in
		// an arm body (which is a single expression).
		next := p.peek()
		if next.Kind != lexer.TokEOF && next.Kind != lexer.TokWhen &&
			next.Line > bodyTok.Line && next.Col > firstWhenCol {
			return nil, &ParseError{
				Msg:  fmt.Sprintf("each match arm must be a single expression; found extra expression at line %d, col %d — use 'let ... in' to combine multiple expressions", next.Line, next.Col+1),
				Line: next.Line,
				Col:  next.Col,
			}
		}
		arms = append(arms, ast.MatchArm{Pat: pat, Body: body, Line: whenTok.Line, Col: whenTok.Col, BodyLine: bodyTok.Line, BodyCol: bodyTok.Col})
	}

	p.caseArmCol = saved
	return ast.Match{Scrutinee: scrutinee, Arms: arms, Line: matchTok.Line, Col: matchTok.Col, At: p.since(matchTok)}, nil
}

// ---------------------------------------------------------------------------
// Type declaration
// ---------------------------------------------------------------------------

// parseTypeHead parses the name and parameters of a type: Map k v. They end at
// the end of the line, since an external type has nothing after them.
func (p *parser) parseTypeHead() (name string, params []string, err error) {
	nameTok := p.peek()
	name, err = p.expectIdent()
	if err != nil {
		return "", nil, err
	}
	if !isUppercase(name) {
		return "", nil, &ParseError{
			Msg:  fmt.Sprintf("type name must start with uppercase, got '%s' at line %d, col %d", name, nameTok.Line, nameTok.Col+1),
			Line: nameTok.Line,
			Col:  nameTok.Col,
		}
	}
	for tok := p.peek(); tok.Kind == lexer.TokIdent && tok.Line == nameTok.Line && !isUppercase(tok.Value.(string)); tok = p.peek() {
		p.advance()
		params = append(params, tok.Value.(string))
	}
	return name, params, nil
}

func (p *parser) parseTypeDecl() (ast.Expr, error) {
	line := p.peek().Line
	p.advance() // consume 'type'
	isAlias := p.peek().Kind == lexer.TokAlias
	if isAlias {
		p.advance() // consume 'alias'
	}
	name, params, err := p.parseTypeHead()
	if err != nil {
		return nil, err
	}
	if err := p.expect(lexer.TokEq); err != nil {
		return nil, err
	}
	// Type alias: type alias Name = TypeSig
	if isAlias {
		ty, err := p.parseTypeSig()
		if err != nil {
			return nil, err
		}
		return ast.TypeDecl{Name: name, Params: params, AliasType: ty, Line: line}, nil
	}
	// Record type: type Name = { field : Type, ... }
	if p.peek().Kind == lexer.TokLBrace {
		p.advance() // consume '{'
		var fields []ast.RecordFieldDef
		for p.peek().Kind != lexer.TokRBrace {
			fname, err := p.expectIdent()
			if err != nil {
				return nil, err
			}
			if err := p.expect(lexer.TokColon); err != nil {
				return nil, err
			}
			ftype, err := p.parseTypeSig()
			if err != nil {
				return nil, err
			}
			fields = append(fields, ast.RecordFieldDef{Name: fname, Type: ftype})
			if p.peek().Kind == lexer.TokComma {
				p.advance()
			}
		}
		if err := p.expect(lexer.TokRBrace); err != nil {
			return nil, err
		}
		return ast.TypeDecl{Name: name, Params: params, RecordFields: fields, Line: line}, nil
	}

	if p.peek().Kind == lexer.TokPipe {
		p.advance()
	}
	var ctors []ast.CtorDef
	for {
		ctorName, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		var argTypes []ast.TySyntax
		for {
			if p.caseArmCol >= 0 && p.peek().Col <= p.caseArmCol {
				break
			}
			tok := p.peek()
			if tok.Kind != lexer.TokLParen && tok.Kind != lexer.TokLBrack && tok.Kind != lexer.TokIdent {
				break
			}
			ty, err := p.parseTypeArg()
			if err != nil {
				return nil, err
			}
			argTypes = append(argTypes, ty)
		}
		ctors = append(ctors, ast.CtorDef{Name: ctorName, ArgTypes: argTypes})
		if p.peek().Kind == lexer.TokPipe {
			p.advance()
		} else {
			break
		}
	}
	return ast.TypeDecl{Name: name, Params: params, Ctors: ctors, Line: line}, nil
}

// ---------------------------------------------------------------------------
// Import
// ---------------------------------------------------------------------------

func (p *parser) parseImport() (ast.Expr, error) {
	line := p.peek().Line
	p.advance() // consume 'import'
	nsOrName, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	var module string
	if p.peek().Kind == lexer.TokColon {
		// Namespaced import: Std:List
		p.advance()
		rest, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		module = nsOrName + ":" + rest
		// Consume dot-separated segments: Std:Json.Decode
		for p.peek().Kind == lexer.TokDot {
			if p.pos+1 < len(p.tokens) {
				next := p.tokens[p.pos+1]
				if next.Kind == lexer.TokIdent && isUppercase(next.Value.(string)) {
					p.advance() // consume '.'
					part, err := p.expectIdent()
					if err != nil {
						return nil, err
					}
					module = module + "." + part
					continue
				}
			}
			break
		}
	} else {
		// User module — consume dot-separated path: Lib.Helpers
		module = nsOrName
		for p.peek().Kind == lexer.TokDot {
			// Check if next token after dot is an uppercase ident (module path)
			if p.pos+1 < len(p.tokens) {
				next := p.tokens[p.pos+1]
				if next.Kind == lexer.TokIdent && isUppercase(next.Value.(string)) {
					p.advance() // consume '.'
					part, err := p.expectIdent()
					if err != nil {
						return nil, err
					}
					module = module + "." + part
					continue
				}
			}
			break
		}
	}
	if p.peek().Kind == lexer.TokAs {
		p.advance()
		aliasTok := p.peek()
		alias, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		if !isUppercase(alias) {
			return nil, &ParseError{
				Msg:  fmt.Sprintf("the name for a module has to start with an uppercase letter, got '%s' at line %d, col %d: %s.name would read a field", alias, aliasTok.Line, aliasTok.Col+1, alias),
				Line: aliasTok.Line,
				Col:  aliasTok.Col,
			}
		}
		return ast.Import{Module: module, Names: nil, Alias: alias, Line: line}, nil
	}
	if err := p.expect(lexer.TokLParen); err != nil {
		return nil, err
	}
	name, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	names := []string{name}
	for p.peek().Kind == lexer.TokComma {
		p.advance()
		n, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	if err := p.expect(lexer.TokRParen); err != nil {
		return nil, err
	}
	return ast.Import{Module: module, Names: names, Line: line}, nil
}

// ---------------------------------------------------------------------------
// Export
// ---------------------------------------------------------------------------

// exportAll marks every definition of a let rec ... and ... as exported.
func exportAll(e ast.LetRec) ast.LetRec {
	for i := range e.Bindings {
		e.Bindings[i].Exported = true
	}
	return e
}

func (p *parser) parseExport() (ast.Expr, error) {
	exportTok := p.peek()
	p.advance() // consume 'export'
	switch {
	case p.peek().Kind == lexer.TokLet:
		expr, err := p.parseLet()
		if err != nil {
			return nil, err
		}
		switch e := expr.(type) {
		case ast.Let:
			e.Exported = true
			return e, nil
		case ast.LetRec:
			return exportAll(e), nil
		case ast.LetPat:
			e.Exported = true
			return e, nil
		default:
			return expr, nil
		}
	case p.isToplevelBinding():
		expr, err := p.parseToplevelBinding()
		if err != nil {
			return nil, err
		}
		if e, ok := expr.(ast.Let); ok {
			e.Exported = true
			return e, nil
		}
		return expr, nil
	case p.peek().Kind == lexer.TokExternal:
		return p.parseExternal(true)
	case p.peek().Kind == lexer.TokOpaque:
		p.advance() // consume 'opaque'
		if p.peek().Kind != lexer.TokType {
			tok := p.peek()
			return nil, &ParseError{Msg: fmt.Sprintf("expected 'type' after 'opaque' at line %d, col %d", tok.Line, tok.Col+1), Line: tok.Line, Col: tok.Col}
		}
		expr, err := p.parseTypeDecl()
		if err != nil {
			return nil, err
		}
		if td, ok := expr.(ast.TypeDecl); ok {
			td.Exported = true
			td.Opaque = true
			return td, nil
		}
		return expr, nil
	case p.peek().Kind == lexer.TokType:
		expr, err := p.parseTypeDecl()
		if err != nil {
			return nil, err
		}
		if td, ok := expr.(ast.TypeDecl); ok {
			td.Exported = true
			return td, nil
		}
		return expr, nil
	case p.peek().Kind == lexer.TokTrait:
		expr, err := p.parseTraitDecl()
		if err != nil {
			return nil, err
		}
		if td, ok := expr.(ast.TraitDecl); ok {
			td.Exported = true
			return td, nil
		}
		return expr, nil
	default:
		// Bare 'export' on its own line: marks the next declaration as exported
		if p.peek().Line > exportTok.Line {
			return ast.Export{Line: exportTok.Line}, nil
		}
		// Standalone export: comma-separated ident list (for re-exporting builtins)
		name, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		names := []string{name}
		for p.peek().Kind == lexer.TokComma {
			p.advance()
			n, err := p.expectIdent()
			if err != nil {
				return nil, err
			}
			names = append(names, n)
		}
		return ast.Export{Names: names, Line: exportTok.Line}, nil
	}
}

// parseExternal parses what the host language provides: a function or value
// (external name : Type) or a type (external type Name a b).
func (p *parser) parseExternal(exported bool) (ast.Expr, error) {
	line := p.peek().Line
	p.advance() // consume 'external'
	if p.peek().Kind == lexer.TokType {
		p.advance()
		name, params, err := p.parseTypeHead()
		if err != nil {
			return nil, err
		}
		if tok := p.peek(); tok.Kind == lexer.TokEq {
			return nil, &ParseError{
				Msg:  fmt.Sprintf("an external type has no definition in Rex, so leave out '=' and what follows it at line %d", tok.Line),
				Line: tok.Line,
				Col:  tok.Col,
			}
		}
		return ast.TypeDecl{Name: name, Params: params, External: true, Exported: exported, Line: line}, nil
	}
	// Expect: name : TypeSig
	name, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	if err := p.expect(lexer.TokColon); err != nil {
		return nil, err
	}
	ty, err := p.parseTypeSig()
	if err != nil {
		return nil, err
	}
	return ast.ExternalDecl{Name: name, Type: ty, Exported: exported, Line: line}, nil
}

// ---------------------------------------------------------------------------
// Type signature (for trait method signatures)
// ---------------------------------------------------------------------------

func (p *parser) parseTypeSig() (ast.TySyntax, error) {
	// Try to parse constraint prefix: Trait a => ... or (Trait a, Trait2 b) => ...
	constraints, ok := p.tryParseConstraintPrefix()
	if ok {
		inner, err := p.parseTypeSig()
		if err != nil {
			return nil, err
		}
		return ast.TyConstrained{Constraints: constraints, Inner: inner}, nil
	}

	ty, err := p.parseTypeSigAtom()
	if err != nil {
		return nil, err
	}
	if p.peek().Kind == lexer.TokArrow {
		p.advance()
		ret, err := p.parseTypeSig()
		if err != nil {
			return nil, err
		}
		return ast.TyFun{Arg: ty, Ret: ret}, nil
	}
	return ty, nil
}

// tryParseConstraintPrefix tries to parse "Trait a =>" or "(Trait a, Trait b) =>"
// Returns constraints and true if successful, or nil and false (with position reset).
func (p *parser) tryParseConstraintPrefix() ([]ast.TyConstraint, bool) {
	savedPos := p.pos
	// Case 1: (Trait a, Trait b) => ...
	if p.peek().Kind == lexer.TokLParen {
		p.advance()
		var constraints []ast.TyConstraint
		for {
			trait, tvar, ok := p.tryParseOneConstraint()
			if !ok {
				p.pos = savedPos
				return nil, false
			}
			constraints = append(constraints, ast.TyConstraint{Trait: trait, Var: tvar})
			if p.peek().Kind == lexer.TokComma {
				p.advance()
			} else {
				break
			}
		}
		if p.peek().Kind != lexer.TokRParen {
			p.pos = savedPos
			return nil, false
		}
		p.advance()
		if p.peek().Kind != lexer.TokFatArrow {
			p.pos = savedPos
			return nil, false
		}
		p.advance()
		return constraints, true
	}
	// Case 2: Trait a => ...
	trait, tvar, ok := p.tryParseOneConstraint()
	if !ok {
		p.pos = savedPos
		return nil, false
	}
	if p.peek().Kind != lexer.TokFatArrow {
		p.pos = savedPos
		return nil, false
	}
	p.advance()
	return []ast.TyConstraint{{Trait: trait, Var: tvar}}, true
}

// tryParseOneConstraint tries to parse "TraitName varName"
func (p *parser) tryParseOneConstraint() (string, string, bool) {
	tok := p.peek()
	if tok.Kind != lexer.TokIdent {
		return "", "", false
	}
	if name, ok := tok.Value.(string); !ok || !isUppercase(name) {
		return "", "", false
	}
	name := p.parseTypeName()
	tok2 := p.peek()
	if tok2.Kind != lexer.TokIdent {
		return "", "", false
	}
	varName, ok := tok2.Value.(string)
	if !ok || isUppercase(varName) {
		return "", "", false
	}
	p.advance()
	return name, varName, true
}

// isTypeArgStart reports whether the type before the current token goes on with
// an argument. A name with ':' after it starts the next signature or field.
func (p *parser) isTypeArgStart() bool {
	if p.caseArmCol >= 0 && p.peek().Col <= p.caseArmCol {
		return false
	}
	switch p.peek().Kind {
	case lexer.TokLParen, lexer.TokLBrack, lexer.TokLBrace:
		return true
	case lexer.TokIdent:
		return p.pos+1 >= len(p.tokens) || p.tokens[p.pos+1].Kind != lexer.TokColon
	}
	return false
}

// parseTypeArg parses an argument of a type. A name takes no arguments of its
// own there: Maybe List Int is not Maybe (List Int).
func (p *parser) parseTypeArg() (ast.TySyntax, error) {
	if p.peek().Kind == lexer.TokIdent {
		return ast.TyName{Name: p.parseTypeName()}, nil
	}
	return p.parseTypeSigAtom()
}

// parseTypeName consumes the name of a type, trait or constructor, which can be
// one of a module: a, Int or Alias.Int.
func (p *parser) parseTypeName() string {
	name := p.peek().Value.(string)
	p.advance()
	if p.peek().Kind == lexer.TokDot && p.pos+1 < len(p.tokens) {
		if next := p.tokens[p.pos+1]; next.Kind == lexer.TokIdent && isUppercase(next.Value.(string)) {
			p.advance()
			p.advance()
			return name + "." + next.Value.(string)
		}
	}
	return name
}

func (p *parser) parseTypeSigAtom() (ast.TySyntax, error) {
	tok := p.peek()
	switch tok.Kind {
	case lexer.TokLBrace:
		p.advance() // consume '{'
		var fields []ast.TyRecordField
		for p.peek().Kind != lexer.TokRBrace {
			fname, err := p.expectIdent()
			if err != nil {
				return nil, err
			}
			if err := p.expect(lexer.TokColon); err != nil {
				return nil, err
			}
			ftype, err := p.parseTypeSig()
			if err != nil {
				return nil, err
			}
			fields = append(fields, ast.TyRecordField{Name: fname, Type: ftype})
			if p.peek().Kind == lexer.TokComma {
				p.advance()
			}
		}
		if err := p.expect(lexer.TokRBrace); err != nil {
			return nil, err
		}
		return ast.TyRecord{Fields: fields}, nil
	case lexer.TokLParen:
		p.advance()
		if p.peek().Kind == lexer.TokRParen {
			p.advance()
			return ast.TyUnit{}, nil
		}
		first, err := p.parseTypeSig()
		if err != nil {
			return nil, err
		}
		if p.peek().Kind == lexer.TokComma {
			elems := []ast.TySyntax{first}
			for p.peek().Kind == lexer.TokComma {
				p.advance()
				e, err := p.parseTypeSig()
				if err != nil {
					return nil, err
				}
				elems = append(elems, e)
			}
			if err := p.expect(lexer.TokRParen); err != nil {
				return nil, err
			}
			return ast.TyTuple{Elems: elems}, nil
		}
		if err := p.expect(lexer.TokRParen); err != nil {
			return nil, err
		}
		return first, nil
	case lexer.TokLBrack:
		p.advance()
		elem, err := p.parseTypeSig()
		if err != nil {
			return nil, err
		}
		if err := p.expect(lexer.TokRBrack); err != nil {
			return nil, err
		}
		return ast.TyList{Elem: elem}, nil
	case lexer.TokIdent:
		name := p.parseTypeName()
		if !isUppercase(name) {
			return ast.TyName{Name: name}, nil
		}
		var args []ast.TySyntax
		for p.isTypeArgStart() {
			arg, err := p.parseTypeArg()
			if err != nil {
				return nil, err
			}
			args = append(args, arg)
		}
		if len(args) > 0 {
			return ast.TyApp{Name: name, Args: args}, nil
		}
		return ast.TyName{Name: name}, nil
	default:
		return nil, &ParseError{
			Msg:  fmt.Sprintf("expected type, got '%s' at line %d, col %d", tok, tok.Line, tok.Col+1),
			Line: tok.Line,
			Col:  tok.Col,
		}
	}
}

// ---------------------------------------------------------------------------
// Trait declaration
// ---------------------------------------------------------------------------

func (p *parser) parseTraitDecl() (ast.Expr, error) {
	line := p.peek().Line
	p.advance() // consume 'trait'
	traitName, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	if !isUppercase(traitName) {
		return nil, &ParseError{Msg: fmt.Sprintf("trait name must start with uppercase, got '%s'", traitName), Line: line}
	}
	param, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	if err := p.expect(lexer.TokWhere); err != nil {
		return nil, err
	}
	var methods []ast.TraitMethod
	// A method's type ends where the next method starts
	methodCol := p.peek().Col
	saved := p.caseArmCol
	p.caseArmCol = methodCol
	defer func() { p.caseArmCol = saved }()
	for p.peek().Kind == lexer.TokIdent && p.peek().Col >= methodCol {
		mline := p.peek().Line
		mname, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		if err := p.expect(lexer.TokColon); err != nil {
			return nil, err
		}
		mtype, err := p.parseTypeSig()
		if err != nil {
			return nil, err
		}
		methods = append(methods, ast.TraitMethod{Name: mname, Type: mtype, Line: mline})
	}
	if len(methods) == 0 {
		return nil, &ParseError{Msg: fmt.Sprintf("trait '%s' must have at least one method", traitName), Line: line}
	}
	return ast.TraitDecl{Name: traitName, Param: param, Methods: methods, Line: line}, nil
}

// ---------------------------------------------------------------------------
// Impl declaration
// ---------------------------------------------------------------------------

func (p *parser) parseImpl() (ast.Expr, error) {
	line := p.peek().Line
	p.advance() // consume 'impl'
	if tok := p.peek(); tok.Kind != lexer.TokIdent {
		_, err := p.expectIdent()
		return nil, err
	}
	traitName := p.parseTypeName()
	targetType, err := p.parseImplTarget()
	if err != nil {
		return nil, err
	}
	if err := p.expect(lexer.TokWhere); err != nil {
		return nil, err
	}
	var methods []ast.ImplMethod
	methodCol := p.peek().Col
	saved := p.caseArmCol
	p.caseArmCol = methodCol
	for p.peek().Kind == lexer.TokIdent && p.peek().Col >= methodCol {
		mLine := p.peek().Line
		mname, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		params := p.parseParams()
		if err := p.expect(lexer.TokEq); err != nil {
			return nil, err
		}
		body, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		methods = append(methods, ast.ImplMethod{Name: mname, Body: p.function(params, body, mLine), Line: mLine})
	}
	p.caseArmCol = saved
	return ast.ImplDecl{TraitName: traitName, TargetType: targetType, Methods: methods, Line: line}, nil
}

// parseImplTarget parses the target type in an impl declaration.
// Handles: `Int`, `(List a)`, `(a, b)`, etc. Stops before `where`.
func (p *parser) parseImplTarget() (ast.TySyntax, error) {
	tok := p.peek()
	if tok.Kind == lexer.TokLParen {
		// Parenthesized type expression: (List a), (a, b), etc.
		return p.parseTypeSigAtom()
	}
	if tok.Kind == lexer.TokLBrack {
		// [Int] sugar for List Int
		return p.parseTypeSigAtom()
	}
	// Simple ident: Int, String, etc.
	if tok.Kind != lexer.TokIdent {
		_, err := p.expectIdent()
		return nil, err
	}
	return ast.TyName{Name: p.parseTypeName()}, nil
}

// ---------------------------------------------------------------------------
// Test declaration
// ---------------------------------------------------------------------------

func (p *parser) parseTest() (ast.Expr, error) {
	testLine := p.peek().Line
	p.advance() // consume 'test'
	tok := p.peek()
	if tok.Kind != lexer.TokString {
		return nil, &ParseError{
			Msg:  fmt.Sprintf("expected test name string, got '%s' at line %d, col %d", tok, tok.Line, tok.Col+1),
			Line: tok.Line,
			Col:  tok.Col,
		}
	}
	name := tok.Value.(string)
	p.advance()
	if err := p.expect(lexer.TokEq); err != nil {
		return nil, err
	}
	bodyCol := p.peek().Col
	saved := p.caseArmCol
	p.caseArmCol = bodyCol
	var body []ast.Expr
	for p.peek().Kind != lexer.TokEOF && p.peek().Col >= bodyCol {
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		body = append(body, e)
	}
	p.caseArmCol = saved
	if len(body) == 0 {
		return nil, &ParseError{Msg: fmt.Sprintf("test '%s' has empty body", name), Line: testLine}
	}
	return ast.TestDecl{Name: name, Line: testLine, Body: body}, nil
}

// ---------------------------------------------------------------------------
// Assert
// ---------------------------------------------------------------------------

func (p *parser) parseAssert() (ast.Expr, error) {
	tok := p.peek()
	p.advance() // consume 'assert'
	expr, err := p.parseLogicOr()
	if err != nil {
		return nil, err
	}
	return ast.Assert{Expr: expr, Line: tok.Line, At: p.since(tok)}, nil
}

// ---------------------------------------------------------------------------
// Top-level dispatch
// ---------------------------------------------------------------------------

func (p *parser) parseExpr() (ast.Expr, error) {
	k := p.peek().Kind
	switch k {
	case lexer.TokLet:
		return p.parseLet()
	case lexer.TokIf:
		return p.parseIf()
	case lexer.TokBackslash:
		return p.parseFun()
	case lexer.TokMatch:
		return p.parseMatch()
	case lexer.TokType:
		return p.parseTypeDecl()
	case lexer.TokImport:
		return p.parseImport()
	case lexer.TokExport:
		return p.parseExport()
	case lexer.TokExternal:
		return p.parseExternal(false)
	case lexer.TokTrait:
		return p.parseTraitDecl()
	case lexer.TokImpl:
		return p.parseImpl()
	case lexer.TokTest:
		return p.parseTest()
	case lexer.TokAssert:
		return p.parseAssert()
	default:
		return p.parseLogicOr()
	}
}

// ---------------------------------------------------------------------------
// Public API
// ---------------------------------------------------------------------------

// parseTypeAnnotation parses "name : TypeSig" at the top level.
func (p *parser) parseTypeAnnotation() (ast.Expr, error) {
	line := p.peek().Line
	name, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	if err := p.expect(lexer.TokColon); err != nil {
		return nil, err
	}
	ty, err := p.parseTypeSig()
	if err != nil {
		return nil, err
	}
	return ast.TypeAnnotation{Name: name, Type: ty, Line: line}, nil
}

// isToplevelBinding checks if the current position looks like a bare top-level
// binding: lowercase ident followed by zero or more lowercase idents, then '=',
// all on the same line.
func (p *parser) isToplevelBinding() bool {
	if p.peek().Kind != lexer.TokIdent || isUppercase(p.peek().Value.(string)) {
		return false
	}
	line := p.peek().Line
	i := p.pos + 1
	for i < len(p.tokens) && p.tokens[i].Kind == lexer.TokIdent &&
		!isUppercase(p.tokens[i].Value.(string)) && p.tokens[i].Line == line {
		i++
	}
	return i < len(p.tokens) && p.tokens[i].Kind == lexer.TokEq && p.tokens[i].Line == line
}

// parseToplevelBinding parses "name params = body" at the top level.
// Returns ast.Let with Recursive: true and InExpr: nil.
func (p *parser) parseToplevelBinding() (ast.Expr, error) {
	start := p.peek()
	name, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	params := p.parseParams() // lowercase ones, see isToplevelBinding
	if err := p.expect(lexer.TokEq); err != nil {
		return nil, err
	}
	body, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	body = p.function(params, body, start.Line)
	return ast.Let{Name: name, NameAt: start.At, Body: body, InExpr: nil, Recursive: true, Line: start.Line, At: p.since(start)}, nil
}

// ParseTokens parses a token list into a list of top-level expressions.
func ParseTokens(tokens []lexer.Token) ([]ast.Expr, error) {
	return parseTokens(tokens, ast.PatternPrefix)
}

// parseTokens does the same. patternPrefix starts the names of the values of
// top-level patterns.
func parseTokens(tokens []lexer.Token, patternPrefix string) ([]ast.Expr, error) {
	p := &parser{tokens: tokens, pos: 0, caseArmCol: -1}
	var exprs []ast.Expr
	patterns := 0 // how many stand at top level
	pendingExport := false
	for {
		if p.peek().Kind == lexer.TokEOF {
			break
		}
		p.caseArmCol = 0
		// Check for type annotation: lowercase ident followed by ':'
		if p.peek().Kind == lexer.TokIdent && !isUppercase(p.peek().Value.(string)) &&
			p.pos+1 < len(p.tokens) && p.tokens[p.pos+1].Kind == lexer.TokColon {
			ann, err := p.parseTypeAnnotation()
			if err != nil {
				return nil, err
			}
			exprs = append(exprs, ann)
			continue
		}
		// Check for bare top-level binding: name [params] =
		if p.isToplevelBinding() {
			e, err := p.parseToplevelBinding()
			if err != nil {
				return nil, err
			}
			if pendingExport {
				if l, ok := e.(ast.Let); ok {
					l.Exported = true
					e = l
				}
				pendingExport = false
			}
			exprs = append(exprs, e)
			continue
		}
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		// Auto-set Recursive for top-level let (no in-expr) so self-recursion works
		if l, ok := e.(ast.Let); ok && l.InExpr == nil && !l.Recursive {
			l.Recursive = true
			e = l
		}
		// Handle bare 'export' (no names) — mark the next binding as exported
		if ex, ok := e.(ast.Export); ok && ex.Names == nil {
			pendingExport = true
			continue
		}
		if pendingExport {
			switch et := e.(type) {
			case ast.Let:
				et.Exported = true
				e = et
			case ast.LetRec:
				e = exportAll(et)
			case ast.TypeDecl:
				et.Exported = true
				e = et
			case ast.TraitDecl:
				et.Exported = true
				e = et
			case ast.ExternalDecl:
				et.Exported = true
				e = et
			case ast.LetPat:
				et.Exported = true
				e = et
			}
			pendingExport = false
		}
		if lp, ok := e.(ast.LetPat); ok && lp.InExpr == nil {
			patterns++
			exprs = append(exprs, splitTopLevelPattern(lp, fmt.Sprintf("%s%d", patternPrefix, patterns))...)
			continue
		}
		exprs = append(exprs, e)
	}
	return exprs, nil
}

// splitTopLevelPattern turns a top-level let (a, b) = e into plain bindings, so
// that the rest of the compiler only has to know those:
//
//	0pattern1 = e
//	a = let (_value, _) = 0pattern1 in _value
//	b = let (_, _value) = 0pattern1 in _value
//
// No name in the source starts with a digit. wholeName is what to call the value
// itself, 0pattern1 in this example. It is different for each pattern of a module.
func splitTopLevelPattern(lp ast.LetPat, wholeName string) []ast.Expr {
	const value = "_value"
	binding := func(name string, body ast.Expr) ast.Let {
		return ast.Let{Name: name, Recursive: true, Body: body, Line: lp.Line, At: lp.At}
	}
	names := ast.PatternNames(lp.Pat)
	if len(names) == 0 {
		// Nothing to bind, but e may do something: _ = (\_value -> match _value when () -> ()) e
		arm := ast.MatchArm{Pat: lp.Pat, Body: ast.UnitLit{Line: lp.Line, At: lp.At}, Line: lp.Line}
		match := ast.Match{Scrutinee: ast.Var{Name: value, Line: lp.Line, At: lp.At}, Arms: []ast.MatchArm{arm}, Line: lp.Line, At: lp.At}
		return []ast.Expr{binding("_", ast.App{
			Func: ast.Fun{Param: value, Body: match, Line: lp.Line, At: lp.At},
			Arg:  lp.Body,
			Line: lp.Line,
			At:   lp.At,
		})}
	}
	whole := binding(wholeName, lp.Body)
	whole.Pattern = "(" + strings.Join(names, ", ") + ")"
	exprs := []ast.Expr{whole}
	for _, name := range names {
		b := binding(name, ast.LetPat{
			Pat:    ast.OnlyName(lp.Pat, name, value),
			Body:   ast.Var{Name: whole.Name, Line: lp.Line, At: lp.At},
			InExpr: ast.Var{Name: value, Line: lp.Line, At: lp.At},
			Line:   lp.Line,
			At:     lp.At,
		})
		b.Exported = lp.Exported
		exprs = append(exprs, b)
	}
	return exprs
}

// Parse tokenizes and parses source code.
func Parse(source string) ([]ast.Expr, error) {
	tokens, err := lexer.Tokenize(source)
	if err != nil {
		return nil, err
	}
	return ParseTokens(tokens)
}

// ParseFrom parses one of several files that make up a module. Line numbers
// start at line, so that they tell the files of the module apart.
func ParseFrom(source string, line int) ([]ast.Expr, error) {
	if line == 1 {
		return Parse(source)
	}
	tokens, err := lexer.TokenizeFrom(source, line)
	if err != nil {
		return nil, err
	}
	return parseTokens(tokens, fmt.Sprintf("%s%d_", ast.PatternPrefix, line))
}
