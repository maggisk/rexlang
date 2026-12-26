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

// oneBar is the error for a || b. What comes before the bars has been parsed, and next is what comes after them, unless
// there is an error in that.
func (p *parser) oneBar(bars lexer.Token, before []ast.Pattern, next ast.Pattern, err error) error {
	return errorAtToken(bars, "alternatives have one '|' between them%s", example(append(before, next), err == nil))
}

// commaAfter is the error for when a, b ->, where a has been parsed.
func (p *parser) commaAfter(first ast.Pattern) error {
	comma := p.peek()
	alts, err := []ast.Pattern{first}, error(nil)
	for err == nil && p.peek().Kind == lexer.TokComma {
		p.advance()
		var next ast.Pattern
		next, err = p.parsePattern()
		alts = append(alts, next)
	}
	return errorAtToken(comma, "alternatives have '|' between them%s. A pattern for a tuple needs parentheses", example(alts, err == nil))
}

// armWithoutBody is the error for an arm with nothing between its arrow and the when of the next one.
func (p *parser) armWithoutBody(when lexer.Token, pat ast.Pattern) error {
	at := when
	at.At = p.since(when)
	advice := "when ... | ... ->"
	p.advance()
	if next, err := p.parsePattern(); err == nil && sameNames(pat, next) {
		if text := "when " + ast.PatternText(ast.POr{Alts: append(alternativesOf(pat), alternativesOf(next)...)}) + " ->"; len(text) <= mostInAdvice {
			advice = text
		}
	}
	return errorAtToken(at, "this arm has no body. If it does the same as the next one, write both patterns in one arm: %s", advice)
}

// alternativesInList is the error for [Red | Green], where what comes after the | cannot be a list. A name can be one.
// start is where that begins.
func (p *parser) alternativesInList(bracket lexer.Token, items []ast.Pattern, tail ast.Pattern, start int) error {
	switch tail.(type) {
	case ast.PVar, ast.PWild, ast.PNil, ast.PCons, ast.POr:
		return nil
	}
	advice, last := "", len(items)-1
	p.pos = start
	alt, err := p.parsePattern() // it can have arguments, and others can follow
	if err == nil && p.peek().Kind == lexer.TokRBrack && sameNames(items[last], alt) {
		p.advance()
		parts := make([]string, len(items))
		for i, item := range items {
			parts[i] = ast.PatternPart(item)
		}
		parts[last] = ast.PatternPart(ast.POr{Alts: append([]ast.Pattern{items[last]}, alternativesOf(alt)...)})
		if text := "[" + strings.Join(parts, ", ") + "]"; len(text) <= mostInAdvice {
			advice = ": " + text
		}
	}
	if advice != "" {
		bracket.At = p.since(bracket)
	}
	return errorAtToken(bracket, "in a list, '|' stands before the rest of it. Alternatives need parentheses there%s", advice)
}

// alternativesOf returns the alternatives of a pattern, or only the pattern if it has none.
func alternativesOf(pat ast.Pattern) []ast.Pattern {
	if or, ok := pat.(ast.POr); ok {
		return or.Alts
	}
	return []ast.Pattern{pat}
}

// sameNames reports whether two patterns have the same variables, as alternatives must.
func sameNames(a, b ast.Pattern) bool {
	return slices.Equal(slices.Sorted(slices.Values(ast.PatternNames(a))), slices.Sorted(slices.Values(ast.PatternNames(b))))
}

// example returns alternatives as the end of an advice, or nothing if they are not known or too long.
func example(alts []ast.Pattern, known bool) string {
	if !known {
		return ""
	}
	if text := ast.PatternText(ast.POr{Alts: alts}); len(text) <= mostInAdvice {
		return ": " + text
	}
	return ""
}
