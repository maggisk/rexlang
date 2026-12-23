package lexer

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/maggisk/rexlang/internal/diag"
)

// LexError is returned for lexer errors.
type LexError struct {
	Msg  string
	Line int
	Col  int
	// Rest says that it is about all of the line from there on
	Rest bool
}

func (e *LexError) Error() string {
	return fmt.Sprintf("%s at line %d, col %d", e.Msg, e.Line, e.Col)
}

var keywords = map[string]bool{
	"let": true, "rec": true, "and": true, "in": true,
	"if": true, "then": true, "else": true,
	"match": true, "when": true, "type": true, "import": true,
	"export": true, "external": true, "as": true, "trait": true, "impl": true,
	"where": true, "test": true, "assert": true, "alias": true, "opaque": true,
}

// smallestInt has a value of its own, with a sign, if it stands directly after a '-'. No other token of a
// number is negative.
const smallestInt = "9223372036854775808"

// Tokenize converts source code into a slice of tokens.
func Tokenize(source string) ([]Token, error) {
	return TokenizeFrom(source, 1)
}

// TokenizeFrom tokenizes a piece of source code that starts at the given line.
func TokenizeFrom(source string, line int) ([]Token, error) {
	return tokenize(source, line, 0)
}

// tokenize does the same for code that starts after some characters of its line.
func tokenize(source string, line, indent int) ([]Token, error) {
	firstLine := line
	runes := []rune(source)
	n := len(runes)
	pos := 0
	lineStart := 0
	var tokens []Token

	// column returns where pos is in its line of the file, from 1
	column := func() int {
		if line == firstLine {
			return indent + pos - lineStart + 1
		}
		return pos - lineStart + 1
	}

	lexErr := func(msg string) error {
		return &LexError{Msg: msg, Line: line, Col: column()}
	}
	// open is the error for something that starts at a place and has no end
	open := func(line, col int, msg string) error {
		return &LexError{Msg: msg, Line: line, Col: col, Rest: true}
	}

	skipWhitespace := func() error {
		for {
			for pos < n && (runes[pos] == ' ' || runes[pos] == '\n' || runes[pos] == '\t' || runes[pos] == '\r') {
				if runes[pos] == '\n' {
					pos++
					line++
					lineStart = pos
				} else {
					pos++
				}
			}
			if pos+1 < n && runes[pos] == '-' && runes[pos+1] == '-' {
				pos += 2
				for pos < n && runes[pos] != '\n' {
					pos++
				}
			} else {
				break
			}
		}
		return nil
	}

	for {
		if err := skipWhitespace(); err != nil {
			return nil, err
		}
		at := diag.Span{Line: int32(line), Col: int32(column())}
		if pos >= n {
			at.EndLine, at.EndCol = at.Line, at.Col
			tokens = append(tokens, Token{Kind: TokEOF, Line: line, Col: pos - lineStart, At: at})
			break
		}
		tokCol := pos - lineStart
		tokLine := line
		c := runes[pos]

		switch {
		case unicode.IsDigit(c):
			start := pos
			// Check for 0x, 0o, 0b prefixes
			if c == '0' && pos+1 < n {
				prefix := runes[pos+1]
				if prefix == 'x' || prefix == 'X' || prefix == 'o' || prefix == 'O' || prefix == 'b' || prefix == 'B' {
					pos += 2 // skip "0x" etc.
					digitStart := pos
					for pos < n && (isHexDigit(runes[pos], prefix) || runes[pos] == '_') {
						pos++
					}
					raw := string(runes[digitStart:pos])
					if err := validateUnderscores(raw); err != nil {
						return nil, lexErr(err.Error())
					}
					stripped := stripUnderscores(raw)
					if len(stripped) == 0 {
						return nil, lexErr(fmt.Sprintf("no digits after 0%c prefix", prefix))
					}
					var base int
					switch prefix {
					case 'x', 'X':
						base = 16
					case 'o', 'O':
						base = 8
					case 'b', 'B':
						base = 2
					}
					val, err := strconv.ParseInt(stripped, base, 64)
					if err != nil {
						return nil, lexErr(fmt.Sprintf("invalid number literal: %s", string(runes[start:pos])))
					}
					tokens = append(tokens, Token{Kind: TokInt, Value: int(val), Line: tokLine, Col: tokCol})
					break
				}
			}
			// Decimal integer or float
			for pos < n && (unicode.IsDigit(runes[pos]) || runes[pos] == '_') {
				pos++
			}
			if (pos < n && runes[pos] == '.') || hasExponent(runes, pos) {
				intPart := string(runes[start:pos])
				if err := validateUnderscores(intPart); err != nil {
					return nil, lexErr(err.Error())
				}
				if len(intPart) > 0 && intPart[len(intPart)-1] == '_' {
					return nil, lexErr("underscore before decimal point")
				}
				digits := func() string {
					from := pos
					for pos < n && (unicode.IsDigit(runes[pos]) || runes[pos] == '_') {
						pos++
					}
					return string(runes[from:pos])
				}
				if runes[pos] == '.' {
					pos++
					fracPart := digits()
					if len(fracPart) > 0 && fracPart[0] == '_' {
						return nil, lexErr("underscore after decimal point")
					}
					if err := validateUnderscores(fracPart); err != nil {
						return nil, lexErr(err.Error())
					}
				}
				if hasExponent(runes, pos) {
					pos++
					if runes[pos] == '+' || runes[pos] == '-' {
						pos++
					}
					if err := validateUnderscores(digits()); err != nil {
						return nil, lexErr(err.Error())
					}
				}
				full := stripUnderscores(string(runes[start:pos]))
				f, err := strconv.ParseFloat(full, 64)
				if errors.Is(err, strconv.ErrRange) {
					literal := string(runes[start:pos])
					pos = start
					return nil, lexErr(literal + " is too large for a Float")
				}
				if err != nil {
					return nil, lexErr(fmt.Sprintf("invalid float literal: %s", string(runes[start:pos])))
				}
				tokens = append(tokens, Token{Kind: TokFloat, Value: f, Line: tokLine, Col: tokCol})
			} else {
				raw := string(runes[start:pos])
				if err := validateUnderscores(raw); err != nil {
					return nil, lexErr(err.Error())
				}
				stripped := stripUnderscores(raw)
				i, err := strconv.Atoi(stripped)
				if stripped == smallestInt && start > 0 && runes[start-1] == '-' {
					i, err = math.MinInt, nil // the parser says where it can stand
				}
				if err != nil {
					return nil, lexErr(fmt.Sprintf("invalid integer literal: %s", string(runes[start:pos])))
				}
				tokens = append(tokens, Token{Kind: TokInt, Value: i, Line: tokLine, Col: tokCol})
			}

		case c == '"':
			startLine, startCol := line, column()
			pos++ // skip opening '"'
			// Check for triple-quote
			tripleQuote := pos+1 < n && runes[pos] == '"' && runes[pos+1] == '"'
			if tripleQuote {
				pos += 2 // skip the other two quotes
				// Strip first newline if present
				if pos < n && runes[pos] == '\n' {
					pos++
					line++
					lineStart = pos
				} else if pos+1 < n && runes[pos] == '\r' && runes[pos+1] == '\n' {
					pos += 2
					line++
					lineStart = pos
				}
			}
			var buf []rune
			var parts []InterpPart
			hasInterp := false
			for {
				if pos >= n {
					if tripleQuote {
						return nil, open(startLine, startCol, `the string that starts here has no end. Write """ after it`)
					}
					return nil, open(startLine, startCol, noClosingQuote)
				}
				ch := runes[pos]
				if ch == '\n' && !tripleQuote {
					return nil, open(startLine, startCol, noClosingQuote)
				}
				pos++
				// Check for closing delimiter
				if ch == '"' {
					if tripleQuote {
						if pos+1 < n && runes[pos] == '"' && runes[pos+1] == '"' {
							pos += 2
							break
						}
						// lone " or "" inside triple-quoted string
						buf = append(buf, '"')
						continue
					}
					break
				}
				if ch == '\\' {
					if pos >= n {
						return nil, open(startLine, startCol, noClosingQuote)
					}
					esc := runes[pos]
					pos++
					switch esc {
					case 'n':
						buf = append(buf, '\n')
					case 'r':
						buf = append(buf, '\r')
					case 't':
						buf = append(buf, '\t')
					case '\\':
						buf = append(buf, '\\')
					case '"':
						buf = append(buf, '"')
					case '$':
						buf = append(buf, '$')
					case 'u':
						r, err := scanCharacter(runes, &pos)
						if err != nil {
							return nil, lexErr(err.Error())
						}
						buf = append(buf, r)
					default:
						return nil, lexErr(fmt.Sprintf("unknown escape: \\%c", esc))
					}
				} else if ch == '$' && pos < n && runes[pos] == '{' {
					hasInterp = true
					pos++ // skip '{'
					// Save accumulated literal
					if len(buf) > 0 {
						parts = append(parts, InterpPart{Literal: true, Str: string(buf)})
						buf = nil
					}
					// Find matching '}' using mutual recursion helpers
					exprStart := pos
					if err := skipInterp(runes, &pos, n); err != nil {
						pos = exprStart - 2
						return nil, open(line, column(), err.Error())
					}
					exprSrc := string(runes[exprStart : pos-1]) // exclude closing '}'
					exprTokens, err := tokenize(exprSrc, line, column()-1-(pos-exprStart))
					if err != nil {
						return nil, err
					}
					if i := strings.LastIndex(exprSrc, "\n"); i >= 0 {
						line += strings.Count(exprSrc, "\n")
						lineStart = pos - 1 - utf8.RuneCountInString(exprSrc[i+1:])
					}
					parts = append(parts, InterpPart{Literal: false, Tokens: exprTokens})
				} else if tripleQuote && ch == '\n' {
					buf = append(buf, '\n')
					line++
					lineStart = pos
				} else if tripleQuote && ch == '\r' {
					// normalize \r\n to \n; lone \r kept as-is
					if pos < n && runes[pos] == '\n' {
						continue // skip \r, \n handled next iteration
					}
					buf = append(buf, '\r')
				} else {
					buf = append(buf, ch)
				}
			}
			if hasInterp {
				// Trailing literal
				if len(buf) > 0 {
					parts = append(parts, InterpPart{Literal: true, Str: string(buf)})
				}
				tokens = append(tokens, Token{Kind: TokInterp, Value: parts, Line: tokLine, Col: tokCol})
			} else {
				tokens = append(tokens, Token{Kind: TokString, Value: string(buf), Line: tokLine, Col: tokCol})
			}

		case unicode.IsLetter(c) || c == '_':
			start := pos
			for pos < n && (unicode.IsLetter(runes[pos]) || unicode.IsDigit(runes[pos]) || runes[pos] == '_') {
				pos++
			}
			s := string(runes[start:pos])
			// Check for tagged template: ident`...` (no space between ident and backtick)
			if !keywords[s] && s != "true" && s != "false" && pos < n && runes[pos] == '`' {
				pos = start
				startLine, startCol := line, column()
				pos += len([]rune(s)) + 1 // the opening backtick too
				parts, err := scanBacktickTemplate(runes, &pos, n, &line, &lineStart, column)
				if errors.Is(err, errNoBacktick) {
					return nil, open(startLine, startCol, err.Error())
				}
				if inside := (*LexError)(nil); errors.As(err, &inside) {
					return nil, err // in ${...}, and it says where
				} else if err != nil {
					return nil, lexErr(err.Error())
				}
				tokens = append(tokens, Token{
					Kind:  TokTaggedInterp,
					Value: TaggedInterpValue{Tag: s, Parts: parts},
					Line:  tokLine,
					Col:   tokCol,
				})
			} else if keywords[s] {
				tokens = append(tokens, Token{Kind: s, Line: tokLine, Col: tokCol})
			} else if s == "true" {
				tokens = append(tokens, Token{Kind: TokBool, Value: true, Line: tokLine, Col: tokCol})
			} else if s == "false" {
				tokens = append(tokens, Token{Kind: TokBool, Value: false, Line: tokLine, Col: tokCol})
			} else {
				tokens = append(tokens, Token{Kind: TokIdent, Value: s, Line: tokLine, Col: tokCol})
			}

		case c == '+':
			pos++
			if pos < n && runes[pos] == '+' {
				pos++
				tokens = append(tokens, Token{Kind: TokPlusPlus, Line: tokLine, Col: tokCol})
			} else {
				tokens = append(tokens, Token{Kind: TokPlus, Line: tokLine, Col: tokCol})
			}

		case c == '*':
			pos++
			tokens = append(tokens, Token{Kind: TokStar, Line: tokLine, Col: tokCol})

		case c == '%':
			pos++
			tokens = append(tokens, Token{Kind: TokPercent, Line: tokLine, Col: tokCol})

		case c == '/':
			pos++
			tokens = append(tokens, Token{Kind: TokSlash, Line: tokLine, Col: tokCol})

		case c == '\\':
			pos++
			tokens = append(tokens, Token{Kind: TokBackslash, Line: tokLine, Col: tokCol})

		case c == '!':
			pos++
			if pos < n && runes[pos] == '=' {
				pos++
				tokens = append(tokens, Token{Kind: TokBangEq, Line: tokLine, Col: tokCol})
			} else {
				pos--
				return nil, lexErr("unexpected '!'. The opposite of a Bool is 'not x', and '!=' compares")
			}

		case c == '=':
			pos++
			if pos < n && runes[pos] == '=' {
				pos++
				tokens = append(tokens, Token{Kind: TokEqEq, Line: tokLine, Col: tokCol})
			} else if pos < n && runes[pos] == '>' {
				pos++
				tokens = append(tokens, Token{Kind: TokFatArrow, Line: tokLine, Col: tokCol})
			} else {
				tokens = append(tokens, Token{Kind: TokEq, Line: tokLine, Col: tokCol})
			}

		case c == '(':
			pos++
			tokens = append(tokens, Token{Kind: TokLParen, Line: tokLine, Col: tokCol})

		case c == ')':
			pos++
			tokens = append(tokens, Token{Kind: TokRParen, Line: tokLine, Col: tokCol})

		case c == '|':
			pos++
			if pos < n && runes[pos] == '>' {
				pos++
				tokens = append(tokens, Token{Kind: TokPipeGt, Line: tokLine, Col: tokCol})
			} else if pos < n && runes[pos] == '|' {
				pos++
				tokens = append(tokens, Token{Kind: TokPipePipe, Line: tokLine, Col: tokCol})
			} else {
				tokens = append(tokens, Token{Kind: TokPipe, Line: tokLine, Col: tokCol})
			}

		case c == '&':
			pos++
			if pos < n && runes[pos] == '&' {
				pos++
				tokens = append(tokens, Token{Kind: TokAmpAmp, Line: tokLine, Col: tokCol})
			} else {
				pos--
				return nil, lexErr("unexpected '&'. Two conditions are joined with '&&'")
			}

		case c == '-':
			pos++
			if pos < n && runes[pos] == '>' {
				pos++
				tokens = append(tokens, Token{Kind: TokArrow, Line: tokLine, Col: tokCol})
			} else {
				tokens = append(tokens, Token{Kind: TokMinus, Line: tokLine, Col: tokCol})
			}

		case c == '<':
			pos++
			if pos < n && runes[pos] == '=' {
				pos++
				tokens = append(tokens, Token{Kind: TokLtEq, Line: tokLine, Col: tokCol})
			} else {
				tokens = append(tokens, Token{Kind: TokLt, Line: tokLine, Col: tokCol})
			}

		case c == '>':
			pos++
			if pos < n && runes[pos] == '=' {
				pos++
				tokens = append(tokens, Token{Kind: TokGtEq, Line: tokLine, Col: tokCol})
			} else {
				tokens = append(tokens, Token{Kind: TokGt, Line: tokLine, Col: tokCol})
			}

		case c == '[':
			pos++
			tokens = append(tokens, Token{Kind: TokLBrack, Line: tokLine, Col: tokCol})

		case c == ']':
			pos++
			tokens = append(tokens, Token{Kind: TokRBrack, Line: tokLine, Col: tokCol})

		case c == '{':
			pos++
			tokens = append(tokens, Token{Kind: TokLBrace, Line: tokLine, Col: tokCol})

		case c == '}':
			pos++
			tokens = append(tokens, Token{Kind: TokRBrace, Line: tokLine, Col: tokCol})

		case c == ',':
			pos++
			tokens = append(tokens, Token{Kind: TokComma, Line: tokLine, Col: tokCol})

		case c == ':':
			pos++
			if pos < n && runes[pos] == ':' {
				pos++
				tokens = append(tokens, Token{Kind: TokColonColon, Line: tokLine, Col: tokCol})
			} else {
				tokens = append(tokens, Token{Kind: TokColon, Line: tokLine, Col: tokCol})
			}

		case c == '.':
			pos++
			tokens = append(tokens, Token{Kind: TokDot, Line: tokLine, Col: tokCol})

		case c == ';':
			return nil, lexErr("unexpected ';'. A line needs nothing at its end")

		case c == '\'':
			return nil, lexErr("unexpected '''. Text stands in double quotes: \"...\"")

		default:
			return nil, lexErr(fmt.Sprintf("unexpected '%c'", c))
		}
		at.EndLine, at.EndCol = int32(line), int32(column())
		tokens[len(tokens)-1].At = at
	}

	return tokens, nil
}

const noClosingQuote = `this string has no closing " in its line. A string with several lines starts and ends with """`

var (
	errStringInside = errors.New(`a string in this ${...} has no closing " in its line`)
	errNoBacktick   = errors.New("the template that starts here has no closing `")
)

// skipInterp advances pos past a ${...} expression body (pos is right after the '{').
// On return, pos points just past the closing '}'.
func skipInterp(runes []rune, pos *int, n int) error {
	depth := 1
	for depth > 0 {
		if *pos >= n {
			return errors.New("this ${ has no closing }")
		}
		ch := runes[*pos]
		*pos++
		switch ch {
		case '{':
			depth++
		case '}':
			depth--
		case '"':
			if err := skipString(runes, pos, n); err != nil {
				return err
			}
		case '`':
			if err := skipBacktickString(runes, pos, n); err != nil {
				return err
			}
		}
	}
	return nil
}

// isHexDigit checks if r is a valid digit for the given prefix (x/o/b).
func isHexDigit(r rune, prefix rune) bool {
	switch prefix {
	case 'x', 'X':
		return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
	case 'o', 'O':
		return r >= '0' && r <= '7'
	case 'b', 'B':
		return r == '0' || r == '1'
	}
	return false
}

// hasExponent reports whether the number that ends before pos has an exponent: an e with digits, or
// with a sign and digits.
func hasExponent(runes []rune, pos int) bool {
	if pos >= len(runes) || runes[pos] != 'e' && runes[pos] != 'E' {
		return false
	}
	pos++
	if pos < len(runes) && (runes[pos] == '+' || runes[pos] == '-') {
		pos++
	}
	return pos < len(runes) && runes[pos] >= '0' && runes[pos] <= '9'
}

const characterExample = `. Write its number in braces, in hexadecimal, such as \u{e9}`

// scanCharacter returns the character that \u{...} in a string stands for. pos is after the u, and
// then after the brace, or at the backslash if there is an error.
func scanCharacter(runes []rune, pos *int) (rune, error) {
	start := *pos - 2
	fail := func(format string, args ...any) (rune, error) {
		*pos = start
		return 0, fmt.Errorf(format, args...)
	}
	// digits returns those from some place on
	digits := func(from int) string {
		to := from
		for to < len(runes) && isHexDigit(runes[to], 'x') {
			to++
		}
		return string(runes[from:to])
	}
	if *pos == len(runes) || runes[*pos] != '{' {
		// What other languages write: four digits, and two of these for a character above ffff
		digits := digits(*pos)
		if digits == "" {
			return fail(`\u stands for a character by its number%s`, characterExample)
		}
		digits = digits[:min(len(digits), 4)]
		if after := *pos + 4; after+6 <= len(runes) && string(runes[after:after+2]) == `\u` {
			high, _ := strconv.ParseUint(digits, 16, 32)
			low, err := strconv.ParseUint(string(runes[after+2:after+6]), 16, 32)
			if whole := utf16.DecodeRune(rune(high), rune(low)); err == nil && whole != unicode.ReplacementChar {
				digits = fmt.Sprintf("%x", whole)
			}
		}
		return fail(`\u needs braces around the number: \u{%s}`, digits)
	}
	*pos++
	number := digits(*pos)
	*pos += len(number)
	switch {
	case *pos < len(runes) && !strings.ContainsRune("}\"`\\\n", runes[*pos]):
		return fail(`%q is no hexadecimal digit, so it cannot be in \u{...}`, runes[*pos])
	case number == "":
		return fail(`there is no number in \u{}%s`, characterExample)
	case *pos == len(runes) || runes[*pos] != '}':
		return fail(`\u{%s has no }`, number)
	case len(number) > 6:
		return fail(`\u{%s} has more than 6 digits`, number)
	}
	*pos++
	value, _ := strconv.ParseUint(number, 16, 32)
	switch r := rune(value); {
	case r > unicode.MaxRune:
		return fail(`\u{%s} is no character, because the last one is \u{10ffff}`, number)
	case utf16.IsSurrogate(r):
		return fail(`\u{%s} is no character, because d800 to dfff are only halves of one in UTF-16`, number)
	default:
		return r, nil
	}
}

// stripUnderscores removes all '_' characters from s.
func stripUnderscores(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '_' {
			out = append(out, s[i])
		}
	}
	return string(out)
}

// validateUnderscores checks for leading, trailing, or double underscores.
func validateUnderscores(s string) error {
	if len(s) == 0 {
		return nil
	}
	if s[0] == '_' {
		return fmt.Errorf("leading underscore in number literal")
	}
	if s[len(s)-1] == '_' {
		return fmt.Errorf("trailing underscore in number literal")
	}
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '_' && s[i+1] == '_' {
			return fmt.Errorf("double underscore in number literal")
		}
	}
	return nil
}

// scanBacktickTemplate scans the body of a backtick template (pos is right after the opening '`').
// Returns the parts (alternating literal strings and tokenized expressions).
func scanBacktickTemplate(runes []rune, pos *int, n int, line *int, lineStart *int, column func() int) ([]InterpPart, error) {
	var buf []rune
	var parts []InterpPart
	for {
		if *pos >= n {
			return nil, errNoBacktick
		}
		ch := runes[*pos]
		*pos++
		if ch == '`' {
			break
		}
		if ch == '\\' {
			if *pos >= n {
				return nil, errNoBacktick
			}
			esc := runes[*pos]
			*pos++
			switch esc {
			case 'n':
				buf = append(buf, '\n')
			case 'r':
				buf = append(buf, '\r')
			case 't':
				buf = append(buf, '\t')
			case '\\':
				buf = append(buf, '\\')
			case '`':
				buf = append(buf, '`')
			case '$':
				buf = append(buf, '$')
			case 'u':
				r, err := scanCharacter(runes, pos)
				if err != nil {
					return nil, err
				}
				buf = append(buf, r)
			default:
				return nil, fmt.Errorf("unknown escape in tagged template: \\%c", esc)
			}
		} else if ch == '$' && *pos < n && runes[*pos] == '{' {
			*pos++ // skip '{'
			// Save accumulated literal
			parts = append(parts, InterpPart{Literal: true, Str: string(buf)})
			buf = nil
			// Find matching '}' using skipInterp
			exprStart := *pos
			if err := skipInterp(runes, pos, n); err != nil {
				return nil, err
			}
			exprSrc := string(runes[exprStart : *pos-1]) // exclude closing '}'
			exprTokens, err := tokenize(exprSrc, *line, column()-1-(*pos-exprStart))
			if err != nil {
				return nil, err
			}
			if i := strings.LastIndex(exprSrc, "\n"); i >= 0 {
				*line += strings.Count(exprSrc, "\n")
				*lineStart = *pos - 1 - utf8.RuneCountInString(exprSrc[i+1:])
			}
			parts = append(parts, InterpPart{Literal: false, Tokens: exprTokens})
		} else if ch == '\n' {
			buf = append(buf, '\n')
			*line++
			*lineStart = *pos
		} else {
			buf = append(buf, ch)
		}
	}
	// Trailing literal (always present — even if empty string)
	parts = append(parts, InterpPart{Literal: true, Str: string(buf)})
	return parts, nil
}

// skipBacktickString advances pos past a backtick template (pos is right after the opening '`').
func skipBacktickString(runes []rune, pos *int, n int) error {
	for {
		if *pos >= n {
			return errors.New("a template in this ${...} has no closing `")
		}
		ch := runes[*pos]
		*pos++
		switch ch {
		case '`':
			return nil
		case '\\':
			if *pos < n {
				*pos++ // skip escaped char
			}
		case '$':
			if *pos < n && runes[*pos] == '{' {
				*pos++
				if err := skipInterp(runes, pos, n); err != nil {
					return err
				}
			}
		}
	}
}

// skipString advances pos past a string literal (pos is right after the opening '"').
func skipString(runes []rune, pos *int, n int) error {
	// Check for triple-quote
	if *pos+1 < n && runes[*pos] == '"' && runes[*pos+1] == '"' {
		*pos += 2 // skip past the opening """
		for {
			if *pos >= n {
				return errors.New(`a string in this ${...} has no closing """`)
			}
			ch := runes[*pos]
			*pos++
			switch ch {
			case '"':
				if *pos+1 < n && runes[*pos] == '"' && runes[*pos+1] == '"' {
					*pos += 2
					return nil
				}
			case '\\':
				if *pos < n {
					*pos++
				}
			case '$':
				if *pos < n && runes[*pos] == '{' {
					*pos++
					if err := skipInterp(runes, pos, n); err != nil {
						return err
					}
				}
			}
		}
	}
	// Regular single-line string
	for {
		if *pos >= n {
			return errStringInside
		}
		ch := runes[*pos]
		if ch == '\n' {
			return errStringInside
		}
		*pos++
		switch ch {
		case '"':
			return nil
		case '\\':
			if *pos < n {
				*pos++ // skip escaped char
			}
		case '$':
			if *pos < n && runes[*pos] == '{' {
				*pos++ // skip '{'
				if err := skipInterp(runes, pos, n); err != nil {
					return err
				}
			}
		}
	}
}
