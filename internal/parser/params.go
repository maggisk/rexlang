package parser

import (
	"fmt"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/lexer"
)

// A parameter is a name, _, (), or a pattern in parentheses. docs/param-patterns-spec.md has the rules.

// param is one parameter of a function.
type param struct {
	name string      // or "" if it is a pattern
	pat  ast.Pattern // or nil
	at   diag.Span   // with its parentheses
}

// parseParams parses the parameters of a function, if it has any. name is the name of a definition or method, or nil
// for a lambda.
func (p *parser) parseParams(name *lexer.Token) ([]param, error) {
	var params []param
	patterns := false
	for tok := p.peek(); tok.Kind == lexer.TokIdent || p.isPatternStart(tok); tok = p.peek() {
		// Below the name, it could also be a call with a definition below it. Names can stand there
		// in a let rec and in an impl, where nothing else can
		patterns = patterns || p.isPatternStart(tok)
		if name != nil && patterns && tok.Line > name.Line {
			return nil, errorAtToken(tok, paramsInOneLine, name.Value)
		}
		next, err := p.parseParam()
		if err != nil {
			return nil, err
		}
		params = append(params, next)
	}
	return params, noNameTwice(params, name)
}

func (p *parser) parseParam() (param, error) {
	start := p.peek()
	if start.Kind == lexer.TokIdent && !isUppercase(start.Value.(string)) {
		p.advance()
		return param{name: start.Value.(string), at: start.At}, nil
	}
	if start.Kind != lexer.TokLParen {
		return param{}, p.withoutParentheses()
	}
	pat, err := p.parseAtomPattern()
	if err != nil {
		return param{}, err
	}
	switch v := pat.(type) { // (x) is x
	case ast.PVar:
		return param{name: v.Name, at: v.At}, nil
	case ast.PWild:
		return param{name: "_", at: v.At}, nil
	}
	return param{pat: pat, at: p.since(start)}, nil
}

// withoutParentheses is the error for a pattern as a parameter that has no parentheses around it.
func (p *parser) withoutParentheses() error {
	start := p.peek()
	pat, err := p.parsePattern()
	if err != nil {
		return err
	}
	text := ast.PatternText(pat)
	switch ctor := pat.(type) {
	case ast.PRecord, ast.POr:
	case ast.PCtor:
		if len(ctor.Args) > 0 { // some of these can be other parameters
			text = ctor.Name + " ..."
		}
	default:
		return errorAtToken(start, "a parameter has to match every value, and %s does not. Give the parameter a name, and use 'match' in the function", text)
	}
	return errorAtToken(start, "a pattern needs parentheses to be a parameter: (%s)", text)
}

// noNameTwice requires that the parameters of a function have different names, also those in patterns.
func noNameTwice(params []param, function *lexer.Token) error {
	seen := map[string]bool{}
	var twice *ast.PVar
	visit := func(v ast.PVar) {
		if seen[v.Name] && v.Name != "_" && twice == nil {
			twice = &v
		}
		seen[v.Name] = true
	}
	for _, param := range params {
		if param.pat == nil {
			visit(ast.PVar{Name: param.name, At: param.at})
		} else {
			ast.WalkVars(param.pat, visit)
		}
	}
	if twice == nil {
		return nil
	}
	of := "this function"
	if function != nil {
		of = fmt.Sprintf("'%s'", function.Value)
	}
	return &ParseError{
		Msg:  fmt.Sprintf("'%s' stands twice in the parameters of %s. Give each its own name, or write _ for what is not needed", twice.Name, of),
		Line: int(twice.At.Line),
		Col:  int(twice.At.Col) - 1,
		At:   twice.At,
	}
}
