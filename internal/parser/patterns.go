package parser

import (
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/lexer"
)

// This file has the parts of patterns that need parentheses in some places, and the errors that say so. See
// docs/small-syntax-spec.md.

// parseNegativePattern parses a number with a '-' directly before it.
func (p *parser) parseNegativePattern() (ast.Pattern, error) {
	minus := p.peek()
	p.advance()
	number := p.peek()
	var pat ast.Pattern
	switch v := number.Value.(type) {
	case int:
		pat = ast.PInt{Value: -v, At: minus.At.To(number.At)} // the smallest one is negative already, and stays the same
	case float64:
		pat = ast.PFloat{Value: -v, At: minus.At.To(number.At)}
	default:
		return nil, errorAtToken(minus, "in a pattern, '-' can only stand directly before a number, such as -1")
	}
	if minus.At.EndLine != number.At.Line || minus.At.EndCol != number.At.Col {
		return nil, errorAtToken(minus, "a negative number has no space after the '-': %s", ast.PatternText(pat))
	}
	p.advance()
	return pat, nil
}

// parseItemPattern parses an element of a list. One that starts with a constructor and goes on needs parentheses.
func (p *parser) parseItemPattern() (ast.Pattern, error) {
	start := p.peek()
	pat, err := p.parseWithoutCons()
	if err != nil {
		return nil, err
	}
	if err := p.noCons(pat); err != nil {
		return nil, err
	}
	what := ""
	switch v := pat.(type) {
	case ast.PRecord:
		what = "a record"
	case ast.PCtor:
		if len(v.Args) > 0 {
			what = "a pattern with arguments"
		}
	}
	if what == "" || start.Kind == lexer.TokLParen {
		return pat, nil
	}
	return nil, errorAtToken(start, "in a list, %s needs parentheses: %s", what, ast.PatternPart(pat))
}

// mostInAdvice is how long a pattern can be for an error to show it as it has to be written.
const mostInAdvice = 50

// noCons is the error for h :: t, where the first part has been parsed.
func (p *parser) noCons(first ast.Pattern) error {
	cons := p.peek()
	if cons.Kind != lexer.TokColonColon {
		return nil
	}
	advice := "[first | rest]"
	items, more := []ast.Pattern{first}, true
	for more && p.peek().Kind == lexer.TokColonColon {
		p.advance()
		next, err := p.parseWithoutCons()
		more = err == nil
		items = append(items, next)
	}
	if more {
		last := len(items) - 1
		tail := items[last]
		items = items[:last]
		for list, ok := tail.(ast.PCons); ok; list, ok = tail.(ast.PCons) {
			items, tail = append(items, list.Head), list.Tail
		}
		parts := make([]string, len(items))
		for i, item := range items {
			parts[i] = ast.PatternPart(item)
		}
		text := "[" + strings.Join(parts, ", ")
		if _, all := tail.(ast.PNil); !all {
			text += " | " + ast.PatternPart(tail)
		}
		if text += "]"; len(text) <= mostInAdvice {
			advice = text
		}
	}
	return errorAtToken(cons, "a list is taken apart with %s, not with '::'", advice)
}

// isRecordAfter reports whether the last argument of a constructor is the name of a record that goes on with a brace.
func (p *parser) isRecordAfter(args []ast.Pattern) bool {
	if p.peek().Kind != lexer.TokLBrace || len(args) == 0 {
		return false
	}
	_, isName := args[len(args)-1].(ast.PCtor)
	return isName && p.tokens[p.pos-1].Kind == lexer.TokIdent
}

// argumentWithoutParentheses is the error for Just -1 and Just Task { ... }. What comes before the - or the brace
// has been parsed, and last is where the last argument starts.
func (p *parser) argumentWithoutParentheses(name string, args []ast.Pattern, last lexer.Token) error {
	at, what, advice := p.peek(), "a negative number", ""
	if at.Kind == lexer.TokLBrace {
		at, what = last, "a record"
		advice = name + " (" + args[len(args)-1].(ast.PCtor).Name + " { ... })"
	}
	// The other arguments can have the same mistake
	for {
		var arg ast.Pattern
		var err error
		switch next := p.peek(); {
		case next.Kind == lexer.TokMinus:
			arg, err = p.parseNegativePattern()
		case p.isRecordAfter(args):
			record := args[len(args)-1].(ast.PCtor)
			args = args[:len(args)-1]
			arg, err = p.parseRecordPattern(record.Name, next)
		case isPatternAtomStart(next.Kind):
			arg, err = p.parseAtomPattern()
		default:
			if text := ast.PatternText(ast.PCtor{Name: name, Args: args}); advice == "" || len(text) <= mostInAdvice {
				advice = text
			}
			return errorAtToken(at, "%s needs parentheses here: %s", what, advice)
		}
		if err != nil && advice == "" {
			return err
		} else if err != nil {
			return errorAtToken(at, "%s needs parentheses here: %s", what, advice)
		}
		args = append(args, arg)
	}
}
