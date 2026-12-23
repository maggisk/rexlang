package parser

import (
	"fmt"
	"slices"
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
	if err := p.noCons(nil, pat); err != nil {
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

// noCons is the error for h :: t, where the first part has been parsed. In [a | h :: t], a is before it.
func (p *parser) noCons(before []ast.Pattern, first ast.Pattern) error {
	cons := p.peek()
	if cons.Kind != lexer.TokColonColon {
		return nil
	}
	advice := "[first | rest]"
	items, more := append(slices.Clone(before), first), true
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
	at, what, isRecord := p.peek(), "a negative number", p.peek().Kind == lexer.TokLBrace
	if isRecord {
		at, what = last, "a record"
	}
	needs := func(advice string) error { return errorAtToken(at, "%s needs parentheses here: %s", what, advice) }

	args, part, err := p.parseWithParentheses(args)
	if err != nil && !isRecord {
		return err
	}
	if before := nameAtEnd(args[:len(args)-1]); before != "" {
		return needs(fmt.Sprintf("%s. If it belongs to %s, write (%s %s)", part, before, before, part))
	}
	short := name + " " + part
	// The other arguments can have the same mistake
	for err == nil {
		switch {
		case p.peek().Kind == lexer.TokMinus || p.isRecordAfter(args):
			if args, _, err = p.parseWithParentheses(args); nameAtEnd(args[:len(args)-1]) != "" {
				return needs(part)
			}
		case isPatternAtomStart(p.peek().Kind):
			var arg ast.Pattern
			arg, err = p.parseAtomPattern()
			args = append(args, arg)
		default:
			if text := ast.PatternText(ast.PCtor{Name: name, Args: args}); !isRecord || len(text) <= mostInAdvice {
				return needs(text)
			}
			return needs(short)
		}
	}
	if !isRecord {
		return err
	}
	return needs(short)
}

// parseWithParentheses parses an argument that needs parentheses and has none: a negative number, or a record of which
// the name is the last one in args. It returns the arguments with this one at the end, and how to write it.
func (p *parser) parseWithParentheses(args []ast.Pattern) ([]ast.Pattern, string, error) {
	if p.peek().Kind == lexer.TokMinus {
		number, err := p.parseNegativePattern()
		if err != nil {
			return append(args, nil), "", err
		}
		return append(args, number), "(" + ast.PatternText(number) + ")", nil
	}
	last := len(args) - 1
	name := args[last].(ast.PCtor).Name
	record, err := p.parseRecordPattern(name, p.peek())
	args = append(args[:last], record)
	if err == nil {
		if text := ast.PatternPart(record); len(text) <= mostInAdvice {
			return args, text, nil
		}
	}
	return args, "(" + name + " { ... })", err
}

// nameAtEnd returns the constructor that the last pattern consists of, or "". Only its type says whether it takes what
// comes next, as in Just Just -1, or not, as in Pair Nothing -1.
func nameAtEnd(pats []ast.Pattern) string {
	if len(pats) == 0 {
		return ""
	}
	if ctor, ok := pats[len(pats)-1].(ast.PCtor); ok && len(ctor.Args) == 0 {
		return ctor.Name
	}
	return ""
}
