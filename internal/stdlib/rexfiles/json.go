//go:build ignore

package main

import (
	rexfmt "fmt"
	rexstrconv "strconv"
	rexstrings "strings"
	rexutf16 "unicode/utf16"
	rexutf8 "unicode/utf8"
)

// The parser and its messages are the same as in Json.mjs. A random test compares them.

// rexJSON reads a JSON text.
type rexJSON struct {
	text  string
	at    int // where it is
	depth int // how many lists and objects are around that
}

const rexJSONMostLevels = 1000

type rexJSONError string

func (e rexJSONError) Error() string { return string(e) }

func Std_Json_jsonParse(s string) (result any, err error) {
	defer func() {
		switch problem := recover().(type) {
		case nil:
		case rexJSONError:
			err = problem
		default:
			panic(problem)
		}
	}()
	r := &rexJSON{text: s}
	result = r.value()
	if r.space(); r.at < len(s) {
		r.expected("the end of the text")
	}
	return result, nil
}

// fail says what is wrong at a place.
func (r *rexJSON) fail(at int, problem string) {
	before := r.text[:at]
	line := rexstrings.Count(before, "\n") + 1
	column := rexutf8.RuneCountInString(before[rexstrings.LastIndexByte(before, '\n')+1:]) + 1
	panic(rexJSONError(rexfmt.Sprintf("line %d, column %d: %s", line, column, problem)))
}

func (r *rexJSON) expected(what string) {
	found := "the text ends here"
	if r.at < len(r.text) {
		found = "found " + r.found()
	}
	r.fail(r.at, "expected "+what+", but "+found)
}

// found shows what is at this place: a word or number, or else one code point.
func (r *rexJSON) found() string {
	if word := r.word(); word != "" {
		return "'" + rexShortened(word) + "'"
	}
	c, size := rexutf8.DecodeRuneInString(r.text[r.at:])
	if c <= ' ' || c >= 0x7f && c <= 0xa0 || c >= 0x2000 && c <= 0x206f || c == 0xfeff {
		return rexfmt.Sprintf("U+%04X", c)
	}
	return "'" + r.text[r.at:r.at+size] + "'"
}

func rexShortened(text string) string {
	if len(text) > 20 {
		return text[:20] + "..."
	}
	return text
}

// word returns the letters and digits from here on.
func (r *rexJSON) word() string {
	end := r.at
	for end < len(r.text) {
		c := r.text[end]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_') {
			break
		}
		end++
	}
	return r.text[r.at:end]
}

func (r *rexJSON) space() {
	for r.at < len(r.text) {
		if c := r.text[r.at]; c != ' ' && c != '\n' && c != '\r' && c != '\t' {
			return
		}
		r.at++
	}
}

// is returns whether a character comes next, and goes on after it.
func (r *rexJSON) is(c byte) bool {
	if r.at < len(r.text) && r.text[r.at] == c {
		r.at++
		return true
	}
	return false
}

func (r *rexJSON) enter() {
	if r.depth == rexJSONMostLevels {
		r.fail(r.at, rexfmt.Sprintf("there are more than %d lists and objects inside each other", rexJSONMostLevels))
	}
	r.depth++
	r.at++
	r.space()
}

func (r *rexJSON) value() any {
	r.space()
	if r.at < len(r.text) {
		switch c := r.text[r.at]; {
		case c == '"':
			return Rex_Json_JStr{F0: r.str()}
		case c == '-' || c >= '0' && c <= '9':
			return Rex_Json_JNum{F0: r.number()}
		case c == '{':
			return r.object()
		case c == '[':
			return r.list()
		}
		switch word := r.word(); word {
		case "true", "false":
			r.at += len(word)
			return Rex_Json_JBool{F0: word == "true"}
		case "null":
			r.at += len(word)
			return Rex_Json_JNull{}
		}
	}
	r.expected("a value")
	return nil
}

func (r *rexJSON) list() any {
	r.enter()
	var items, last *RexList
	if !r.is(']') {
		for {
			cell := &RexList{Head: r.value()}
			if last == nil {
				items = cell
			} else {
				last.Tail = cell
			}
			last = cell
			if r.space(); r.is(',') {
				continue
			}
			if r.is(']') {
				break
			}
			r.expected("',' or ']'")
		}
	}
	r.depth--
	return Rex_Json_JArr{F0: items}
}

func (r *rexJSON) object() any {
	r.enter()
	var pairs, last *RexList
	if !r.is('}') {
		what := "a key in double quotes or '}'"
		size := 0
		var known map[string]*RexList // for a large object
		for {
			if r.space(); r.at == len(r.text) || r.text[r.at] != '"' {
				r.expected(what)
			}
			what = "a key in double quotes"
			key := r.str()
			if r.space(); !r.is(':') {
				r.expected("':'")
			}
			pair := Tuple2{F0: key, F1: r.value()}

			// If a key is there twice, the last value counts, at the place of the first one
			var same *RexList
			if known != nil {
				same = known[key]
			} else {
				for same = pairs; same != nil && same.Head.(Tuple2).F0 != any(key); {
					same = same.Tail
				}
			}
			if same != nil {
				same.Head = pair
			} else {
				cell := &RexList{Head: pair}
				if last == nil {
					pairs = cell
				} else {
					last.Tail = cell
				}
				last = cell
				if size++; known != nil {
					known[key] = cell
				} else if size == 16 {
					known = map[string]*RexList{}
					for p := pairs; p != nil; p = p.Tail {
						known[p.Head.(Tuple2).F0.(string)] = p
					}
				}
			}

			if r.space(); r.is(',') {
				continue
			}
			if r.is('}') {
				break
			}
			r.expected("',' or '}'")
		}
	}
	r.depth--
	return Rex_Json_JObj{F0: pairs}
}

func (r *rexJSON) digits() {
	start := r.at
	for r.at < len(r.text) && r.text[r.at] >= '0' && r.text[r.at] <= '9' {
		r.at++
	}
	if r.at == start {
		r.expected("a digit")
	}
}

func (r *rexJSON) number() float64 {
	start := r.at
	r.is('-')
	if !r.is('0') {
		r.digits()
	}
	if r.is('.') {
		r.digits()
	}
	if r.is('e') || r.is('E') {
		if !r.is('+') {
			r.is('-')
		}
		r.digits()
	}
	text := r.text[start:r.at]
	n, err := rexstrconv.ParseFloat(text, 64)
	if err != nil {
		r.fail(start, "the number "+rexShortened(text)+" is too large for a Float")
	}
	return n
}

// str reads a string. Most have nothing to change, and then this is a part of the text.
func (r *rexJSON) str() string {
	start := r.at
	r.at++
	var b []byte
	from, isASCII := r.at, true
	for {
		if r.at == len(r.text) {
			r.fail(start, "this string has no end")
		}
		switch c := r.text[r.at]; {
		case c == '"':
			s := r.text[from:r.at]
			if r.at++; b != nil {
				s = string(append(b, s...))
			}
			if !isASCII && !rexutf8.ValidString(s) {
				s = string([]rune(s)) // each wrong byte becomes U+FFFD
			}
			return s
		case c == '\\':
			b = append(b, r.text[from:r.at]...)
			r.at++
			b = rexutf8.AppendRune(b, r.escape())
			from = r.at
		case c < ' ':
			r.fail(r.at, rexfmt.Sprintf("a string cannot have U+%04X in it. Write \\u%04x", c, c))
		default:
			isASCII = isASCII && c < 0x80
			r.at++
		}
	}
}

// escape reads what comes after a backslash.
func (r *rexJSON) escape() rune {
	if r.at < len(r.text) {
		c := r.text[r.at]
		if i := rexstrings.IndexByte(`"\/bfnrt`, c); i >= 0 {
			r.at++
			return rune("\"\\/\b\f\n\r\t"[i])
		}
		if c == 'u' {
			r.at++
			first := r.hex()
			if first < 0xd800 || first > 0xdfff {
				return first
			}
			if at := r.at; first < 0xdc00 {
				if r.is('\\') && r.is('u') {
					if pair := rexutf16.DecodeRune(first, r.hex()); pair != rexutf8.RuneError {
						return pair
					}
				}
				r.at = at
			}
			return rexutf8.RuneError // half a pair
		}
	}
	r.expected(`one of " \ / b f n r t u after the backslash`)
	return 0
}

func (r *rexJSON) hex() rune {
	var n rune
	for range 4 {
		digit := -1
		if r.at < len(r.text) {
			digit = rexstrings.IndexByte("0123456789abcdef0123456789ABCDEF", r.text[r.at])
		}
		if digit < 0 {
			r.expected(`4 hexadecimal digits after \u`)
		}
		n = n<<4 | rune(digit&15)
		r.at++
	}
	return n
}

// Std_Json_quote returns a string as JSON has it.
func Std_Json_quote(s string) string {
	b := make([]byte, 0, len(s)+2)
	b = append(b, '"')
	from := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= ' ' && c != '"' && c != '\\' {
			continue
		}
		b = append(b, s[from:i]...)
		from = i + 1
		switch c {
		case '"', '\\':
			b = append(b, '\\', c)
		case '\n':
			b = append(b, `\n`...)
		case '\r':
			b = append(b, `\r`...)
		case '\t':
			b = append(b, `\t`...)
		default:
			b = rexfmt.Appendf(b, `\u%04x`, c)
		}
	}
	return string(append(append(b, s[from:]...), '"'))
}
