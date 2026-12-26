package formatter

import (
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/lexer"
)

// source is a file as its tokens, with what the lexer leaves out.
type source struct {
	tokens   []lexer.Token // the last one is the end of the file
	texts    []string      // each token as it is written
	gaps     []string      // what stands before each token
	comments [][]comment   // before each token
	tight    []bool        // no space between a token and the one before it, if they are in one line

	starts, ends map[[2]int32]int // the token that starts at a place, and the one after the token that ends there

	// How many of the tokens before one are in a line after that of the token before, or have a comment before them, and how
	// many are a let or a match, which always take several lines
	breaks, blocks []int
}

// comment is a comment without the spaces around it.
type comment struct {
	text string
	line int32
	col  int32
	own  bool // nothing stands before it in its line
}

func read(code string) (*source, error) {
	tokens, err := lexer.Tokenize(code)
	if err != nil {
		return nil, err
	}
	n := len(tokens)
	s := &source{
		tokens: tokens, texts: make([]string, n), gaps: make([]string, n), comments: make([][]comment, n), tight: make([]bool, n),
		starts: map[[2]int32]int{}, ends: map[[2]int32]int{}, breaks: make([]int, n+1), blocks: make([]int, n+1),
	}
	var lines [][]rune
	for line := range strings.SplitSeq(code, "\n") {
		lines = append(lines, []rune(strings.TrimSuffix(line, "\r")))
	}
	between := func(line, col, endLine, endCol int32) string {
		var text []string
		for l := line; l <= endLine; l++ {
			piece := lines[l-1]
			if l == endLine {
				piece = piece[:min(int(endCol)-1, len(piece))]
			}
			if l == line {
				piece = piece[min(int(col)-1, len(piece)):]
			}
			text = append(text, string(piece))
		}
		// A line break in a string is always the same character for the program
		return strings.Join(text, "\n")
	}
	line, col := int32(1), int32(1)
	var open []string
	for i, t := range tokens {
		s.gaps[i] = between(line, col, t.At.Line, t.At.Col)
		s.texts[i] = between(t.At.Line, t.At.Col, t.At.EndLine, t.At.EndCol)
		for j, piece := range strings.Split(s.gaps[i], "\n") {
			if text := strings.TrimSpace(piece); text != "" {
				before := int32(utf8.RuneCountInString(piece) - utf8.RuneCountInString(strings.TrimLeftFunc(piece, unicode.IsSpace)))
				if j == 0 {
					before += col - 1
				}
				s.comments[i] = append(s.comments[i], comment{text, line + int32(j), before + 1, j > 0 || i == 0})
			}
		}
		if t.Kind != lexer.TokEOF { // which has no width
			s.starts[[2]int32{t.At.Line, t.At.Col}] = i
			s.ends[[2]int32{t.At.EndLine, t.At.EndCol}] = i + 1
		}
		if i > 0 {
			s.tight[i] = s.isTight(i, open)
		}
		switch t.Kind {
		case lexer.TokLParen, lexer.TokLBrack, lexer.TokLBrace:
			open = append(open, t.Kind)
		case lexer.TokRParen, lexer.TokRBrack, lexer.TokRBrace:
			open = open[:max(len(open)-1, 0)]
		}
		line, col = t.At.EndLine, t.At.EndCol
	}
	// A comment above a comma is about what comes after the comma
	for i, t := range tokens {
		if t.Kind == lexer.TokComma {
			own := slices.IndexFunc(s.comments[i], func(c comment) bool { return c.own })
			if own >= 0 {
				s.comments[i+1] = slices.Concat(s.comments[i][own:], s.comments[i+1])
				s.comments[i] = s.comments[i][:own]
			}
		}
	}
	for i, t := range tokens {
		s.breaks[i+1], s.blocks[i+1] = s.breaks[i], s.blocks[i]
		if s.isBreak(i) {
			s.breaks[i+1]++
		}
		if t.Kind == lexer.TokLet || t.Kind == lexer.TokMatch {
			s.blocks[i+1]++
		}
	}
	return s, nil
}

// isBreak reports whether a token starts a line, or has a comment before it.
func (s *source) isBreak(i int) bool {
	return i > 0 && (s.tokens[i].At.Line > s.tokens[i-1].At.EndLine || len(s.comments[i]) > 0)
}

// isTight reports whether no space belongs before a token, which stands in some open brackets.
func (s *source) isTight(i int, open []string) bool {
	before, t := s.tokens[i-1], s.tokens[i]
	kind := func(i int) string { return s.tokens[max(i, 0)].Kind }
	switch t.Kind {
	case lexer.TokRParen, lexer.TokRBrack, lexer.TokComma, lexer.TokDot:
		return true
	case lexer.TokRBrace:
		return before.Kind == lexer.TokLBrace
	case lexer.TokColon: // Card:show, and in import Std:List
		return isUpper(before) || kind(i-2) == lexer.TokImport
	case lexer.TokPipe: // [h|t]
		return len(open) > 0 && open[len(open)-1] == lexer.TokLBrack
	}
	switch before.Kind {
	case lexer.TokLParen, lexer.TokLBrack, lexer.TokDot, lexer.TokBackslash:
		return true
	case lexer.TokColon, lexer.TokPipe:
		return s.tight[i-1]
	case lexer.TokMinus: // -1, but not --1, which is a comment
		return i > 1 && !endsValue(kind(i-2)) && t.Kind != lexer.TokMinus
	}
	return false
}

func isUpper(t lexer.Token) bool {
	name, _ := t.Value.(string)
	first, _ := utf8.DecodeRuneInString(name)
	return t.Kind == lexer.TokIdent && unicode.IsUpper(first)
}

// endsValue reports whether a minus after such a token takes something away.
func endsValue(kind string) bool {
	switch kind {
	case lexer.TokIdent, lexer.TokInt, lexer.TokFloat, lexer.TokString, lexer.TokInterp, lexer.TokTaggedInterp, lexer.TokBool,
		lexer.TokRParen, lexer.TokRBrack, lexer.TokRBrace:
		return true
	}
	return false
}

// findSigns corrects the spaces around what only the syntax tree knows: a minus that starts a line, and the <-.
func (s *source) findSigns(v reflect.Value) {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if !v.IsNil() {
			s.findSigns(v.Elem())
		}
	case reflect.Slice:
		for i := range v.Len() {
			s.findSigns(v.Index(i))
		}
	case reflect.Struct:
		switch e := v.Interface().(type) {
		case ast.StringInterp: // one token, whatever is in it
			return
		case ast.UnaryMinus:
			if i := s.startOf(e.At); s.tokens[i+1].Kind != lexer.TokMinus {
				s.tight[i+1] = true
			}
		case ast.Bind:
			i := s.startOf(e.ArrowAt)
			s.tight[i+1] = true
			s.tight[i+2] = s.tokens[i+2].Kind == lexer.TokComma
		}
		for i := range v.NumField() {
			s.findSigns(v.Field(i))
		}
	}
}

// startOf returns the token that starts at the start of a place.
func (s *source) startOf(at diag.Span) int {
	i, ok := s.starts[[2]int32{at.Line, at.Col}]
	if !ok {
		panic(noLayout("nothing starts at the start of a part"))
	}
	return i
}

// endOf returns the token after a place.
func (s *source) endOf(at diag.Span) int {
	i, ok := s.ends[[2]int32{at.EndLine, at.EndCol}]
	if !ok {
		panic(noLayout("nothing ends at the end of a part"))
	}
	return i
}

// find returns the first token of a kind from a number on, outside of brackets that open there.
func (s *source) find(kind string, from, to int) int {
	depth := 0
	for i := from; i < to; i++ {
		if depth == 0 && s.tokens[i].Kind == kind {
			return i
		}
		switch s.tokens[i].Kind {
		case lexer.TokLParen, lexer.TokLBrack, lexer.TokLBrace:
			depth++
		case lexer.TokRParen, lexer.TokRBrack, lexer.TokRBrace:
			depth--
		}
	}
	panic(noLayout("there is no " + kind))
}

func (s *source) has(kind string, from, to int) bool {
	for i := from; i < to; i++ {
		if s.tokens[i].Kind == kind {
			return true
		}
	}
	return false
}

// isOneLine reports whether the tokens from a number up to another can stand in one line: they do so already, and nothing in
// them always takes several.
func (s *source) isOneLine(from, to int) bool {
	return from >= to || s.breaks[to] == s.breaks[from+1] && s.blocks[to] == s.blocks[from]
}

// isDropped reports whether a token goes away in a line: the comma after the last element.
func (s *source) isDropped(i int) bool {
	if s.tokens[i].Kind != lexer.TokComma {
		return false
	}
	switch s.tokens[i+1].Kind {
	case lexer.TokRParen, lexer.TokRBrack, lexer.TokRBrace:
		return true
	}
	return false
}

func isText(kind string) bool {
	return kind == lexer.TokString || kind == lexer.TokInterp || kind == lexer.TokTaggedInterp
}

// widthOf returns how long some tokens are in one line. A text that is too long for a line of its own, one step to the right of
// indent, counts as nothing: no line break would help. Of one with several lines, the first counts, and nothing after it.
func (s *source) widthOf(from, to, indent int) int {
	width := 0
	for i := from; i < to; i++ {
		if s.isDropped(i) {
			continue
		}
		if i > from && !s.tight[i] {
			width++
		}
		first, _, several := strings.Cut(s.texts[i], "\n")
		if n := utf8.RuneCountInString(first); !isText(s.tokens[i].Kind) || n <= mostWidth-indent-step {
			width += n
		}
		if several {
			return width
		}
	}
	return width
}

// commentsIn returns the characters of all comments of a file, in a fixed order, to see that none is missing. Two can end up in
// one line, and sorted imports take theirs with them.
func (s *source) commentsIn() string {
	var all []rune
	for _, comments := range s.comments {
		for _, c := range comments {
			all = append(all, []rune(strings.Join(strings.Fields(c.text), ""))...)
		}
	}
	slices.Sort(all)
	return string(all)
}
