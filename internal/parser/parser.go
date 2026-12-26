// Package parser implements the recursive descent parser for RexLang.
package parser

import (
	"errors"
	"fmt"
	"math"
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
	Col  int       // starts at 0
	At   diag.Span // what exactly is wrong, or the zero Span
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("%s at line %d, col %d", e.Msg, e.Line, e.Col+1)
}

type parser struct {
	tokens         []lexer.Token
	pos            int
	caseArmCol     int  // offside rule column; -1 = unrestricted
	lineStart      int  // the token that starts the innermost line of a let or a test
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
func (p *parser) function(params []param, body ast.Expr, line int) ast.Expr {
	end := p.tokens[p.pos-1].At
	for _, param := range slices.Backward(params) {
		body = ast.Fun{Param: param.name, Pat: param.pat, ParamAt: param.at, Body: body, Line: line, At: param.at.To(end)}
	}
	return body
}

func (p *parser) expect(kind string) error {
	tok := p.peek()
	if tok.Kind == kind {
		p.advance()
		return nil
	}
	return unexpected(tok, "'"+kind+"'", "")
}

// unexpected is the error for a token where something else has to be. What that is can be a kind of token in quotes.
// The advice is only right for what is there now, and not if there is nothing.
func unexpected(tok lexer.Token, want, advice string) error {
	if tok.Kind != lexer.TokEOF {
		return errorAtToken(tok, "expected %s, got '%s'%s", want, tok, advice)
	}
	article := "a"
	if strings.Contains("aeiou", strings.Trim(want, "'")[:1]) {
		article = "an"
	}
	return errorAtToken(tok, "there should be %s %s after this", article, want)
}

// cannotStart is the error for a token at which no expression can start.
func cannotStart(tok lexer.Token) error {
	advice := ""
	switch tok.Kind {
	case lexer.TokEOF:
		return errorAtToken(tok, "something is missing after this")
	case lexer.TokSlash:
		advice = ". A comment starts with '--'"
	}
	return errorAtToken(tok, "unexpected '%s'%s", tok, advice)
}

// cannotFollow is the error for a token that comes after a complete declaration, and does not belong to it.
func cannotFollow(tok lexer.Token) error {
	switch tok.Kind {
	case lexer.TokEq:
		return errorAtToken(tok, "unexpected '='. To compare two values, write '=='")
	case lexer.TokArrow:
		return errorAtToken(tok, "unexpected '->'. An arm starts with 'when', in a 'match', and a function with '\\'")
	case lexer.TokType, lexer.TokTrait, lexer.TokImpl, lexer.TokImport, lexer.TokExport, lexer.TokExternal, lexer.TokTest, lexer.TokLet:
		return errorAtToken(tok, "'%s' starts something new, so it has to be the first thing in its line", tok)
	}
	return cannotStart(tok)
}

func (p *parser) expectIdent() (string, error) {
	tok := p.peek()
	if tok.Kind == lexer.TokIdent {
		p.advance()
		return tok.Value.(string), nil
	}
	return "", unexpected(tok, "name", "")
}

// ---------------------------------------------------------------------------
// Atom parsing
// ---------------------------------------------------------------------------

func (p *parser) parseAtom() (ast.Expr, error) {
	start := p.peek()
	atom, err := p.parseWithoutFields()
	if err != nil {
		return nil, err
	}
	dot, last := p.peek(), p.tokens[p.pos-1]
	if dot.Kind != lexer.TokDot {
		return atom, nil
	}
	if last.Kind != lexer.TokRParen {
		return nil, errorAtToken(dot, "only a name or something in parentheses can have a field: (...).name")
	}
	if dot.At.Line != last.At.EndLine || dot.At.Col != last.At.EndCol {
		return nil, errorAtToken(dot, "a field comes directly after the ')', without a space: (...).name")
	}
	return p.parseFields(atom, start, last.Line)
}

// parseWithoutFields leaves out the fields after a closing parenthesis.
func (p *parser) parseWithoutFields() (ast.Expr, error) {
	tok := p.peek()
	switch tok.Kind {
	case lexer.TokInt:
		if tok.Value.(int) < 0 {
			// Only a pattern has a number with its sign, so there would be no Int for this without the sign
			return nil, errorAtToken(tok, "invalid integer literal: %d", uint64(math.MaxInt)+1)
		}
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
		return p.parseFields(ast.Var{Name: name, Line: tok.Line, At: tok.At}, tok, tok.Line)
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
		if next := p.peek(); next.Kind != lexer.TokPipe {
			advice := ". Braces are for records, as in { person | name = \"Ann\" }"
			if v, ok := recExpr.(ast.Var); ok && next.Kind == lexer.TokEq {
				advice = fmt.Sprintf(". A new record starts with the name of its type: Name { %s = ... }", v.Name)
			}
			return nil, unexpected(next, "'|'", advice)
		}
		p.advance()
		var updates []ast.RecordFieldUpdate
		for {
			start := p.peek()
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
			at := p.since(start)
			if err := p.expect(lexer.TokEq); err != nil {
				return nil, err
			}
			val, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			updates = append(updates, ast.RecordFieldUpdate{Path: path, Value: val, At: at})
			if !p.nextPart(lexer.TokRBrace, 2) {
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
			for p.nextPart(lexer.TokRParen, len(items)) {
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
		for p.nextPart(lexer.TokRBrack, 2) {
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
		return nil, cannotStart(tok)
	}
}

// parseUppercase parses what starts with an uppercase name, which has been
// consumed: a constructor, A.name for what a module exports, a record
// Type { field = ... } or a method of an impl, Type:member.
func (p *parser) parseUppercase(tok lexer.Token) (ast.Expr, error) {
	name := tok.Value.(string)
	module := ""
	if p.peek().Kind == lexer.TokDot {
		p.advance()
		member, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		if !isUppercase(member) {
			return p.parseFields(ast.DotAccess{ModuleName: name, FieldName: member, Line: tok.Line, At: p.since(tok)}, tok, tok.Line)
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
	if p.isMember(p.pos) {
		member := p.tokens[p.pos+1].Value.(string)
		p.advance() // consume ':'
		p.advance() // consume member
		return ast.TypeMember{TypeName: qualified, Member: member, Line: tok.Line, At: p.since(tok)}, nil
	}
	if module != "" {
		return ast.DotAccess{ModuleName: module, FieldName: name, Line: tok.Line, At: p.since(tok)}, nil
	}
	return ast.Var{Name: name, Line: tok.Line, At: tok.At}, nil
}

// isMember reports whether a token is the colon of something like Card:show, without a space on either side.
func (p *parser) isMember(i int) bool {
	if i == 0 || i+1 >= len(p.tokens) || p.tokens[i].Kind != lexer.TokColon {
		return false
	}
	name, colon, next := p.tokens[i-1], p.tokens[i], p.tokens[i+1]
	return name.Kind == lexer.TokIdent && isUppercase(name.Value.(string)) && isRightAfter(colon, name) &&
		next.Kind == lexer.TokIdent && next.Line == colon.Line && next.Col == colon.Col+1 && !isUppercase(next.Value.(string))
}

// isRightAfter reports whether a token follows a name without a space.
func isRightAfter(tok, name lexer.Token) bool {
	return tok.Line == name.Line && tok.Col == name.Col+utf8.RuneCountInString(name.Value.(string))
}

// parseFields parses .field, any number of times, after an expression that starts
// with a certain token. line is where errors about them stand.
func (p *parser) parseFields(record ast.Expr, start lexer.Token, line int) (ast.Expr, error) {
	for p.peek().Kind == lexer.TokDot {
		p.advance()
		field, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		record = ast.FieldAccess{Record: record, Field: field, Line: line, At: p.since(start)}
	}
	return record, nil
}

// parseRecordCreate parses { field = value, ... } after the name of a type, which
// starts with a certain token.
func (p *parser) parseRecordCreate(typeName string, start lexer.Token) (ast.Expr, error) {
	p.advance() // consume '{'
	var fields []ast.RecordFieldExpr
	for p.peek().Kind != lexer.TokRBrace {
		at := p.peek().At
		name, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		if next := p.peek(); next.Kind == lexer.TokPipe {
			return nil, unexpected(next, "'='", fmt.Sprintf(". A changed record needs parentheses to be an argument: %s ({ %s | ... })", typeName, name))
		}
		if err := p.expect(lexer.TokEq); err != nil {
			return nil, err
		}
		value, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		fields = append(fields, ast.RecordFieldExpr{Name: name, Value: value, At: at})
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
	if tokens[0].Kind == lexer.TokEOF {
		return nil, &ParseError{Msg: "\"${}\" is empty: write an expression between the braces", Line: line}
	}
	p := &parser{tokens: upTo(tokens, 0, len(tokens)-1), caseArmCol: -1}
	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if tok := p.peek(); tok.Kind != lexer.TokEOF {
		return nil, errorAtToken(tok, "unexpected '%s': \"${...}\" takes a single expression", tok)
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
		if k == lexer.TokPlusPlus || k == lexer.TokPlus || k == lexer.TokMinus && !p.negativeAtStartOfLine() {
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
	params, err := p.parseParams(nil)
	if err != nil {
		return nil, err
	}
	if p.peek().Kind == lexer.TokMinus {
		return nil, p.withoutParentheses()
	}
	if tok := p.peek(); tok.Kind != lexer.TokArrow {
		return nil, unexpected(tok, "'->'", "")
	}
	arrow := p.peek()
	p.advance() // consume '->'
	if len(params) == 0 {
		return nil, errorAtToken(arrow, "a function needs at least one parameter")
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
		name, _ = p.parseTypeName()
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
	case lexer.TokMinus:
		return p.parseNegativePattern()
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
			for p.nextPart(lexer.TokRParen, len(pats)) {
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
		item, err := p.parseItemPattern()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
		for p.nextPart(lexer.TokRBrack, 2) {
			item, err := p.parseItemPattern()
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		var tail ast.Pattern // [] if it is not given
		if p.peek().Kind == lexer.TokPipe {
			p.advance()
			start := p.pos
			tail, err = p.parseAtomPattern()
			if err != nil {
				return nil, err
			}
			if err := p.noCons(items, tail); err != nil {
				return nil, err
			}
			if err := p.alternativesInList(tok, items, tail, start); err != nil {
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
	return nil, unexpected(tok, "pattern", "")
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

// parsePattern parses a pattern, which can be several with | between them.
func (p *parser) parsePattern() (ast.Pattern, error) {
	start := p.peek()
	first, err := p.parseAlternative()
	// In a line of its own, a | is further to the right than what the pattern belongs to
	goesOn := func() bool {
		tok := p.peek()
		return (tok.Kind == lexer.TokPipe || tok.Kind == lexer.TokPipePipe) && (tok.Line == p.tokens[p.pos-1].Line || tok.Col > p.caseArmCol)
	}
	if err != nil || !goesOn() {
		return first, err
	}
	var alts []ast.Pattern
	add := func(pat ast.Pattern) { alts = append(alts, alternativesOf(pat)...) } // (a | b) | c is a | b | c
	add(first)
	for goesOn() {
		bar := p.peek()
		p.advance()
		next, err := p.parseAlternative()
		if bar.Kind == lexer.TokPipePipe {
			return nil, p.oneBar(bar, alts, next, err)
		}
		if err != nil {
			return nil, err
		}
		add(next)
	}
	return ast.POr{Alts: alts, At: p.since(start)}, nil
}

// parseAlternative parses a pattern without a | outside of parentheses.
func (p *parser) parseAlternative() (ast.Pattern, error) {
	pat, err := p.parseWithoutCons()
	if err != nil {
		return nil, err
	}
	return pat, p.noCons(nil, pat)
}

// parseWithoutCons parses a pattern and does not look at what comes after it.
func (p *parser) parseWithoutCons() (ast.Pattern, error) {
	tok := p.peek()
	if tok.Kind != lexer.TokIdent || !isUppercase(tok.Value.(string)) {
		return p.parseAtomPattern()
	}
	name, _ := p.parseTypeName()
	if p.peek().Kind == lexer.TokLBrace {
		return p.parseRecordPattern(name, tok)
	}
	var args []ast.Pattern
	last := tok // the start of the last argument
	for isPatternAtomStart(p.peek().Kind) {
		last = p.peek()
		arg, err := p.parseAtomPattern()
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
	}
	if p.peek().Kind == lexer.TokMinus || p.isRecordAfter(args) {
		return nil, p.argumentWithoutParentheses(name, args, last)
	}
	return ast.PCtor{Name: name, Args: args, At: p.since(tok)}, nil
}

// parseRecordPattern parses { name = n, age = a } after the name of a type, which starts with a certain token.
func (p *parser) parseRecordPattern(name string, start lexer.Token) (ast.Pattern, error) {
	p.advance() // consume '{'
	var fields []ast.PRecordField
	for p.peek().Kind != lexer.TokRBrace {
		at := p.peek().At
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
		fields = append(fields, ast.PRecordField{Name: fname, Pat: pat, At: at})
		if p.peek().Kind == lexer.TokComma {
			p.advance()
		}
	}
	if err := p.expect(lexer.TokRBrace); err != nil {
		return nil, err
	}
	return ast.PRecord{TypeName: name, Fields: fields, At: p.since(start)}, nil
}

// nextPart consumes the comma after a part of something in brackets, and reports whether another part comes after it. The last
// one can have a comma too, but (x,) is no tuple: so far there are some parts, and it takes two of them for that.
func (p *parser) nextPart(end string, parts int) bool {
	if p.peek().Kind != lexer.TokComma {
		return false
	}
	p.advance()
	return p.peek().Kind != end || parts < 2
}

// endsPart reports whether a token ends what is in brackets, or a part of that.
func endsPart(kind string) bool {
	switch kind {
	case lexer.TokRParen, lexer.TokRBrack, lexer.TokRBrace, lexer.TokComma:
		return true
	}
	return false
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
		advice := ""
		if tok.Kind == lexer.TokArrow {
			advice = ". Every arm of a match starts with it: when ... -> ..."
		}
		return nil, unexpected(tok, "'when'", advice)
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
		if p.peek().Kind == lexer.TokComma {
			return nil, p.commaAfter(pat)
		}
		if err := p.expect(lexer.TokArrow); err != nil {
			return nil, err
		}
		bodyTok := p.peek()
		if bodyTok.Kind == lexer.TokWhen && bodyTok.Col == firstWhenCol {
			return nil, p.armWithoutBody(whenTok, pat)
		}
		body, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		// Check for stray expressions: if the next token is indented past 'when'
		// but isn't 'when' itself, the user likely wrote multiple expressions in
		// an arm body (which is a single expression).
		next := p.peek()
		if next.Kind != lexer.TokEOF && next.Kind != lexer.TokWhen && !endsPart(next.Kind) &&
			next.Line > bodyTok.Line && next.Col > firstWhenCol {
			return nil, &ParseError{
				Msg:  "each match arm must be a single expression, and this is another one. Use 'let ... in' to combine several",
				Line: next.Line,
				Col:  next.Col,
				At:   next.At,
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
func (p *parser) parseTypeHead() (head ast.TypeDecl, err error) {
	nameTok := p.peek()
	name, err := p.expectIdent()
	if err != nil {
		return head, err
	}
	if !isUppercase(name) {
		return head, errorAtToken(nameTok, "type name must start with uppercase, got '%s'", name)
	}
	for tok := p.peek(); tok.Kind == lexer.TokIdent && tok.Line == nameTok.Line && !isUppercase(tok.Value.(string)); tok = p.peek() {
		p.advance()
		head.Params = append(head.Params, tok.Value.(string))
	}
	head.Name, head.NameAt = name, nameTok.At
	return head, nil
}

func (p *parser) parseTypeDecl() (ast.Expr, error) {
	line := p.peek().Line
	p.advance() // consume 'type'
	isAlias := p.peek().Kind == lexer.TokAlias
	if isAlias {
		p.advance() // consume 'alias'
	}
	decl, err := p.parseTypeHead()
	if err != nil {
		return nil, err
	}
	decl.Line = line
	if err := p.expect(lexer.TokEq); err != nil {
		return nil, err
	}
	// Type alias: type alias Name = TypeSig
	if isAlias {
		ty, err := p.parseTypeSig()
		if err != nil {
			return nil, err
		}
		decl.AliasType = ty
		return decl, nil
	}
	// Record type: type Name = { field : Type, ... }
	if p.peek().Kind == lexer.TokLBrace {
		p.advance() // consume '{'
		var fields []ast.RecordFieldDef
		for p.peek().Kind != lexer.TokRBrace {
			nameTok := p.peek()
			fname, err := p.expectIdent()
			if err != nil {
				return nil, err
			}
			if isUppercase(fname) {
				return nil, errorAtToken(nameTok, "a field starts with a lowercase letter, got '%s'", fname)
			}
			if err := p.expect(lexer.TokColon); err != nil {
				return nil, err
			}
			ftype, err := p.parseTypeSig()
			if err != nil {
				return nil, err
			}
			fields = append(fields, ast.RecordFieldDef{Name: fname, Type: ftype, At: nameTok.At})
			if p.peek().Kind == lexer.TokComma {
				p.advance()
			}
		}
		if err := p.expect(lexer.TokRBrace); err != nil {
			return nil, err
		}
		decl.RecordFields = fields
		return decl, nil
	}

	if p.peek().Kind == lexer.TokPipe {
		p.advance()
	}
	var ctors []ast.CtorDef
	for {
		ctorTok := p.peek()
		ctorName, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		if !isUppercase(ctorName) {
			return nil, errorAtToken(ctorTok, "a constructor starts with an uppercase letter, got '%s'", ctorName)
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
		ctors = append(ctors, ast.CtorDef{Name: ctorName, NameAt: ctorTok.At, ArgTypes: argTypes})
		if p.peek().Kind == lexer.TokPipe {
			p.advance()
		} else {
			break
		}
	}
	decl.Ctors = ctors
	return decl, nil
}

// ---------------------------------------------------------------------------
// Import
// ---------------------------------------------------------------------------

func (p *parser) parseImport() (ast.Expr, error) {
	line := p.peek().Line
	p.advance() // consume 'import'
	start := p.peek()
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
	at := p.since(start)
	if p.peek().Kind == lexer.TokAs {
		p.advance()
		aliasTok := p.peek()
		alias, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		if !isUppercase(alias) {
			return nil, &ParseError{
				Msg:  fmt.Sprintf("the name for a module has to start with an uppercase letter, got '%s': %s.name would read a field", alias, alias),
				Line: aliasTok.Line,
				Col:  aliasTok.Col,
				At:   aliasTok.At,
			}
		}
		return ast.Import{Module: module, ModuleAt: at, Alias: alias, AliasAt: aliasTok.At, Line: line}, nil
	}
	switch next := p.peek(); next.Kind {
	case lexer.TokLParen:
		p.advance()
	case lexer.TokEOF:
		some, last := "someName", module[strings.LastIndexAny(module, ":.")+1:]
		if module == "Std:List" {
			some = "map, filter"
		}
		return nil, errorAtToken(next, "write which names to import, as in 'import %s (%s)', or a name for the module: 'import %s as %s'", module, some, module, last)
	case lexer.TokIdent:
		return nil, errorAtToken(next, "the names to import stand in parentheses: 'import %s (%s)'", module, next)
	default:
		return nil, p.expect(lexer.TokLParen)
	}
	var names []string
	var places []diag.Span
	for {
		places = append(places, p.peek().At)
		name, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		names = append(names, name)
		if !p.nextPart(lexer.TokRParen, 2) {
			break
		}
	}
	if err := p.expect(lexer.TokRParen); err != nil {
		return nil, err
	}
	return ast.Import{Module: module, ModuleAt: at, Names: names, NamesAt: places, Line: line}, nil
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
	if p.peek().Line == exportTok.Line {
		if err := p.noDefinition(); err != nil {
			return nil, err
		}
	}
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
	case p.isPlatform():
		return p.parsePlatform(true)
	case p.peek().Kind == lexer.TokOpaque:
		p.advance() // consume 'opaque'
		if p.peek().Kind != lexer.TokType {
			tok := p.peek()
			return nil, errorAtToken(tok, "expected 'type' after 'opaque'")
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
		at := []diag.Span{p.peek().At}
		name, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		names := []string{name}
		for p.peek().Kind == lexer.TokComma {
			p.advance()
			at = append(at, p.peek().At)
			n, err := p.expectIdent()
			if err != nil {
				return nil, err
			}
			names = append(names, n)
		}
		return ast.Export{Names: names, NamesAt: at, Line: exportTok.Line}, nil
	}
}

// parseExternal parses what the host language provides: a function or value
// (external name : Type) or a type (external type Name a b).
func (p *parser) parseExternal(exported bool) (ast.Expr, error) {
	line := p.peek().Line
	p.advance() // consume 'external'
	if p.peek().Kind == lexer.TokType {
		p.advance()
		decl, err := p.parseTypeHead()
		if err != nil {
			return nil, err
		}
		if tok := p.peek(); tok.Kind == lexer.TokEq {
			return nil, &ParseError{
				Msg:  "an external type has no definition in Rex, so leave out '=' and what follows it",
				Line: tok.Line,
				Col:  tok.Col,
				At:   tok.At,
			}
		}
		decl.External, decl.Exported, decl.Line = true, exported, line
		return decl, nil
	}
	// Expect: name : TypeSig
	at := p.peek().At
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
	return ast.ExternalDecl{Name: name, NameAt: at, Type: ty, Exported: exported, Line: line}, nil
}

// isPlatform reports whether platform name : Type starts here. The word is an ordinary name everywhere else, also
// in "export platform" with the next declaration below it.
func (p *parser) isPlatform() bool {
	if tok := p.peek(); tok.Kind != lexer.TokIdent || tok.Value != "platform" || p.pos+2 >= len(p.tokens) {
		return false
	}
	name, colon := p.tokens[p.pos+1], p.tokens[p.pos+2]
	return name.Kind == lexer.TokIdent && name.Col > 0 && colon.Kind == lexer.TokColon
}

// parsePlatform parses what the file for each target has to define: platform name : Type.
func (p *parser) parsePlatform(exported bool) (ast.Expr, error) {
	line := p.peek().Line
	p.advance() // consume 'platform'
	switch name := p.peek(); {
	case name.Value == "_":
		return nil, errorAtToken(name, "'platform' declares something that both targets define, and _ is no name for that. Give it one")
	case isUppercase(name.Value.(string)):
		return nil, errorAtToken(name, "the name of a value starts with a lowercase letter, got '%s'", name.Value)
	}
	e, err := p.parseTypeAnnotation()
	if err != nil {
		return nil, err
	}
	declared := e.(ast.TypeAnnotation)
	return ast.PlatformDecl{Name: declared.Name, NameAt: declared.NameAt, Type: declared.Type, Exported: exported, Line: line}, nil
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
			constraint, ok := p.tryParseOneConstraint()
			if !ok {
				p.pos = savedPos
				return nil, false
			}
			constraints = append(constraints, constraint)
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
	constraint, ok := p.tryParseOneConstraint()
	if !ok {
		p.pos = savedPos
		return nil, false
	}
	if p.peek().Kind != lexer.TokFatArrow {
		p.pos = savedPos
		return nil, false
	}
	p.advance()
	return []ast.TyConstraint{constraint}, true
}

// tryParseOneConstraint tries to parse "TraitName varName"
func (p *parser) tryParseOneConstraint() (c ast.TyConstraint, ok bool) {
	tok := p.peek()
	if tok.Kind != lexer.TokIdent {
		return c, false
	}
	if name, ok := tok.Value.(string); !ok || !isUppercase(name) {
		return c, false
	}
	name, at := p.parseTypeName()
	tok2 := p.peek()
	if tok2.Kind != lexer.TokIdent {
		return c, false
	}
	varName, ok := tok2.Value.(string)
	if !ok || isUppercase(varName) {
		return c, false
	}
	p.advance()
	return ast.TyConstraint{Trait: name, Var: varName, At: at}, true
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
		name, at := p.parseTypeName()
		return ast.TyName{Name: name, At: at}, nil
	}
	return p.parseTypeSigAtom()
}

// parseTypeName consumes the name of a type, trait or constructor, which can be
// one of a module: a, Int or Alias.Int.
func (p *parser) parseTypeName() (string, diag.Span) {
	start := p.peek()
	name := start.Value.(string)
	p.advance()
	if p.peek().Kind == lexer.TokDot && p.pos+1 < len(p.tokens) {
		if next := p.tokens[p.pos+1]; next.Kind == lexer.TokIdent && isUppercase(next.Value.(string)) {
			p.advance()
			p.advance()
			return name + "." + next.Value.(string), p.since(start)
		}
	}
	return name, start.At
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
			for p.nextPart(lexer.TokRParen, len(elems)) {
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
		name, at := p.parseTypeName()
		if !isUppercase(name) {
			return ast.TyName{Name: name, At: at}, nil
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
			return ast.TyApp{Name: name, Args: args, At: at}, nil
		}
		return ast.TyName{Name: name, At: at}, nil
	default:
		return nil, unexpected(tok, "type", "")
	}
}

// ---------------------------------------------------------------------------
// Trait declaration
// ---------------------------------------------------------------------------

func (p *parser) parseTraitDecl() (ast.Expr, error) {
	line := p.peek().Line
	p.advance() // consume 'trait'
	at := p.peek().At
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
		mtok := p.peek()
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
		methods = append(methods, ast.TraitMethod{Name: mname, NameAt: mtok.At, Type: mtype, Line: mtok.Line})
	}
	if len(methods) == 0 {
		return nil, &ParseError{Msg: fmt.Sprintf("trait '%s' must have at least one method", traitName), Line: line}
	}
	return ast.TraitDecl{Name: traitName, NameAt: at, Param: param, Methods: methods, Line: line}, nil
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
	traitName, traitAt := p.parseTypeName()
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
		nameTok := p.peek()
		mLine := nameTok.Line
		mname, err := p.expectIdent()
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
		body, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		methods = append(methods, ast.ImplMethod{Name: mname, NameAt: nameTok.At, Body: p.function(params, body, mLine), Line: mLine})
	}
	p.caseArmCol = saved
	return ast.ImplDecl{TraitName: traitName, TraitAt: traitAt, TargetType: targetType, Methods: methods, Line: line}, nil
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
	name, at := p.parseTypeName()
	return ast.TyName{Name: name, At: at}, nil
}

// ---------------------------------------------------------------------------
// Test declaration
// ---------------------------------------------------------------------------

func (p *parser) parseTest() (ast.Expr, error) {
	testLine := p.peek().Line
	p.advance() // consume 'test'
	tok := p.peek()
	if tok.Kind != lexer.TokString {
		return nil, unexpected(tok, "name in quotes", "")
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
	var lines []int
	for p.peek().Kind != lexer.TokEOF && p.peek().Col >= bodyCol {
		lines = append(lines, p.peek().Line)
		e, err := p.parseTestLine(bodyCol)
		if err != nil {
			return nil, err
		}
		body = append(body, e)
	}
	p.caseArmCol = saved
	if len(body) == 0 {
		return nil, &ParseError{Msg: fmt.Sprintf("test '%s' has empty body", name), Line: testLine}
	}
	return ast.TestDecl{Name: name, Line: testLine, Body: body, Lines: lines}, nil
}

// parseTestLine parses a line of a test: a definition, or something to do. Lines start at
// bodyCol.
func (p *parser) parseTestLine(bodyCol int) (ast.Expr, error) {
	defer p.startsLine()()
	start := p.peek()
	switch kind, _ := p.leftSide(bodyCol); kind {
	case arrowLine:
		return nil, p.arrowWithoutLet("in a test")
	case definitionLine:
		return nil, errorAtToken(start, "a definition in a test starts with 'let', such as: let x = ...")
	case signatureLine:
		if p.tokens[p.pos+1].Kind != lexer.TokColon {
			break // platform fetch : Int, for example
		}
		return nil, errorAtToken(start, "a signature in a test stands in a let that has an 'in', below the 'let' and right above the definition")
	}
	e, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	switch let := e.(type) {
	case ast.Bind:
		if let.InExpr == nil {
			return nil, arrowEndsNothing(let, "in a test")
		}
	case ast.Do:
		if let.InExpr == nil {
			return nil, errorAtToken(start, "this let defines nothing. A line of a test that only does something stands there without 'let'")
		}
	}
	return e, nil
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
	nameTok := p.peek()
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
	return ast.TypeAnnotation{Name: name, NameAt: nameTok.At, Type: ty, Line: nameTok.Line}, nil
}

// isToplevelBinding reports whether a definition such as f x (a, b) = e starts here. Its parameters start in
// the line of the name.
func (p *parser) isToplevelBinding() bool {
	name := p.peek()
	if name.Kind != lexer.TokIdent || isUppercase(name.Value.(string)) {
		return false
	}
	kind, inner := p.leftSide(0)
	return kind == definitionLine && inner.Line == name.Line
}

// noDefinition is the error for what looks like a definition at the top level but is none, or nil.
func (p *parser) noDefinition() error {
	name := p.peek()
	kind, inner := p.leftSide(0)
	if name.Kind != lexer.TokIdent || kind != definitionLine {
		return nil
	}
	if next := p.tokens[p.pos+1]; next.Kind == lexer.TokIdent && isUppercase(next.Value.(string)) &&
		slices.Contains([]string{"data", "newtype", "typ", "enum", "record", "struct"}, name.Value.(string)) {
		return errorAtToken(name, "a type is defined with 'type': type %s = ...", next.Value)
	}
	if isUppercase(name.Value.(string)) {
		return errorAtToken(name, "the name of a value starts with a lowercase letter, got '%s'", name)
	}
	if inner.Line > name.Line && p.paramsBeforeSign() {
		return errorAtToken(inner, paramsInOneLine, name.Value)
	}
	return nil
}

// parseToplevelBinding parses "name params = body" at the top level.
// Returns ast.Let with Recursive: true and InExpr: nil.
func (p *parser) parseToplevelBinding() (ast.Expr, error) {
	start := p.peek()
	name, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	params, err := p.parseParams(&start)
	if err != nil {
		return nil, err
	}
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

// Declarations returns the number of the first token of each declaration in a file without mistakes. An 'export' in a line of
// its own counts as one.
func Declarations(tokens []lexer.Token) ([]int, error) {
	top := &topLevel{patternPrefix: ast.PatternPrefix}
	err := parseInto(top, tokens)
	return top.starts, err
}

// parseTokens does the same. patternPrefix starts the names of the values of
// top-level patterns. After an error it goes on with the next declaration. Several errors
// are joined (errors.Join).
func parseTokens(tokens []lexer.Token, patternPrefix string) ([]ast.Expr, error) {
	top := &topLevel{patternPrefix: patternPrefix}
	if err := parseInto(top, tokens); err != nil {
		return nil, err
	}
	return top.exprs, nil
}

func parseInto(top *topLevel, tokens []lexer.Token) error {
	var errs []error
	all := &parser{tokens: tokens}
	for all.peek().Kind != lexer.TokEOF {
		start := all.pos
		top.starts = append(top.starts, start)
		parse := func() error {
			p := &parser{tokens: upTo(tokens, start, all.pos)}
			err := p.parseDeclaration(top)
			next := p.peek()
			switch {
			case err != nil || next.Kind == lexer.TokEOF:
				return err
			case next.Col == 0:
				all.pos = start + p.pos // no declaration, but it gets an error of its own
				return nil
			}
			return cannotFollow(next)
		}
		all.toDeclaration(start + 1)
		end := all.pos
		err := parse()
		if closed := closesAt(tokens, start, end); err != nil && closed > 0 {
			// Something in braces can start in the first column too
			if all.toDeclaration(closed + 1); parse() == nil {
				err = nil
			} else {
				all.pos = end
			}
		}
		if err != nil {
			errs = append(errs, err)
			top.pendingExport = false
		}
	}
	if len(errs) == 1 {
		return errs[0]
	}
	return errors.Join(errs...)
}

// toDeclaration goes to the next declaration, or to the end.
func (p *parser) toDeclaration(from int) {
	for p.pos = from; p.peek().Kind != lexer.TokEOF && !p.startsDeclaration(); {
		p.advance()
	}
}

// closesAt returns the token that closes the last brace that is open at the end of some tokens, or 0 if none is open or
// nothing closes it.
func closesAt(tokens []lexer.Token, start, end int) int {
	depth := 0
	for i, tok := range tokens[start:] {
		switch tok.Kind {
		case lexer.TokLBrace:
			depth++
		case lexer.TokRBrace:
			depth--
		}
		if start+i >= end-1 && depth <= 0 {
			if start+i == end-1 {
				return 0
			}
			return start + i
		}
	}
	return 0
}

// upTo returns the tokens from a number up to another, and an end. That stands where the next token does, so that it
// ends lines in the same way, but errors about it are about the last token.
func upTo(tokens []lexer.Token, start, end int) []lexer.Token {
	last := tokens[end]
	return append(slices.Clip(tokens[start:end]), lexer.Token{Kind: lexer.TokEOF, Line: last.Line, Col: last.Col, At: tokens[end-1].At})
}

// startsDeclaration reports whether a declaration starts at the current token, for all that is known without what
// comes before it.
func (p *parser) startsDeclaration() bool {
	tok := p.peek()
	if tok.Col > 0 {
		return false
	}
	switch tok.Kind {
	case lexer.TokType, lexer.TokTrait, lexer.TokImpl, lexer.TokImport, lexer.TokExport, lexer.TokExternal, lexer.TokTest, lexer.TokLet:
		return true
	}
	return p.startsAnnotation() || p.isPlatform() || p.isToplevelBinding()
}

// startsAnnotation reports whether the signature of a definition starts here: a lowercase name and ':'.
func (p *parser) startsAnnotation() bool {
	return p.peek().Kind == lexer.TokIdent && !isUppercase(p.peek().Value.(string)) &&
		p.pos+1 < len(p.tokens) && p.tokens[p.pos+1].Kind == lexer.TokColon
}

// topLevel is what has been parsed of a file.
type topLevel struct {
	exprs         []ast.Expr
	starts        []int // the first token of each declaration
	patternPrefix string
	patterns      int  // how many stand at top level
	pendingExport bool // the last thing was an export without names, which is about what follows
}

func (p *parser) parseDeclaration(top *topLevel) error {
	if p.startsAnnotation() {
		ann, err := p.parseTypeAnnotation()
		if err != nil {
			return err
		}
		top.exprs = append(top.exprs, ann)
		return nil
	}
	if p.isPlatform() {
		e, err := p.parsePlatform(top.pendingExport)
		if err != nil {
			return err
		}
		top.pendingExport = false
		top.exprs = append(top.exprs, e)
		return nil
	}
	if kind, _ := p.leftSide(0); kind == arrowLine {
		return p.arrowWithoutLet("at the top level")
	}
	if err := p.noDefinition(); err != nil {
		return err
	}
	// Check for bare top-level binding: name [params] =
	if p.isToplevelBinding() {
		e, err := p.parseToplevelBinding()
		if err != nil {
			return err
		}
		if top.pendingExport {
			if l, ok := e.(ast.Let); ok {
				l.Exported = true
				e = l
			}
			top.pendingExport = false
		}
		top.exprs = append(top.exprs, e)
		return nil
	}
	e, err := p.parseExpr()
	if err != nil {
		return err
	}
	if b, ok := e.(ast.Bind); ok && b.InExpr == nil {
		return arrowEndsNothing(b, "at the top level")
	}
	// Auto-set Recursive for top-level let (no in-expr) so self-recursion works
	if l, ok := e.(ast.Let); ok && l.InExpr == nil && !l.Recursive {
		l.Recursive = true
		e = l
	}
	// Handle bare 'export' (no names) — mark the next binding as exported
	if ex, ok := e.(ast.Export); ok && ex.Names == nil {
		top.pendingExport = true
		return nil
	}
	if top.pendingExport {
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
		top.pendingExport = false
	}
	if lp, ok := e.(ast.LetPat); ok && lp.InExpr == nil {
		top.patterns++
		top.exprs = append(top.exprs, splitTopLevelPattern(lp, fmt.Sprintf("%s%d", top.patternPrefix, top.patterns))...)
		return nil
	}
	top.exprs = append(top.exprs, e)
	return nil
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
	const value = ast.PatternValue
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
		ast.WalkVars(lp.Pat, func(v ast.PVar) {
			if v.Name == name {
				b.NameAt = v.At
			}
		})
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
