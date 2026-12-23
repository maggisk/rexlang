package lexer

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// textOf returns what the only token of some code stands for: a string, or the parts of one.
func textOf(t *testing.T, code string) string {
	t.Helper()
	tokens, err := Tokenize(code)
	if err != nil {
		t.Errorf("%s: %v", code, err)
		return ""
	}
	if len(tokens) != 2 {
		t.Errorf("%s: %d tokens", code, len(tokens)-1)
		return ""
	}
	parts := func(list []InterpPart) string {
		var b strings.Builder
		for _, p := range list {
			if p.Literal {
				b.WriteString(p.Str)
			} else {
				fmt.Fprintf(&b, "<%d tokens>", len(p.Tokens)-1)
			}
		}
		return b.String()
	}
	switch v := tokens[0].Value.(type) {
	case string:
		return v
	case []InterpPart:
		return parts(v)
	case TaggedInterpValue:
		return parts(v.Parts)
	}
	t.Errorf("%s is no string", code)
	return ""
}

func TestCharactersByNumber(t *testing.T) {
	for _, tt := range []struct{ code, want string }{
		{`"\u{e9}"`, "é"},
		{`"\u{E9}\u{0000e9}"`, "éé"},
		{`"caf\u{e9}s"`, "cafés"},
		{`"e\u{301}"`, "e\u0301"},
		{`"\u{1f600}\u{10ffff}"`, "😀\U0010ffff"},
		{`"\u{0}\u{a}"`, "\x00\n"},
		{`"\u{d7ff}\u{e000}"`, "\ud7ff\ue000"},
		{`"\u{41}\\u{41}"`, `A\u{41}`},
		{`"\u{24}{x}"`, "${x}"}, // what an escape stands for is never the start of something
		{`"\u{22}\u{5c}n"`, `"\n`},
		{`"\u{e9}${x}\u{e9}"`, "é<1 tokens>é"},
		{`"${f "\u{7d}"}"`, "<2 tokens>"},
		{"\"\"\"\n\\u{e9}\n\"\\u{24}{x}\"\"\"", "é\n\"${x}"},
		{"html`\\u{e9}\\u{24}{x}\\u{60}${x}`", "é${x}`<1 tokens>"},
		{"\"${f html`\\u{60}`}\"", "<2 tokens>"},
	} {
		if got := textOf(t, tt.code); got != tt.want {
			t.Errorf("%s is %q, want %q", tt.code, got, tt.want)
		}
	}
}

func TestMistakesInCharactersByNumber(t *testing.T) {
	example := `. Write its number in braces, in hexadecimal, such as \u{e9}`
	for _, tt := range []struct{ code, want string }{
		{`"ab\u00e9"`, `\u needs braces around the number: \u{00e9} at line 1, col 4`},
		{`"\u00e9s"`, `\u needs braces around the number: \u{00e9} at line 1, col 2`},
		{`"\ud83d\ude00"`, `\u needs braces around the number: \u{1f600} at line 1, col 2`},
		{`"\u41"`, `\u needs braces around the number: \u{41} at line 1, col 2`},
		{`"\ux"`, `\u stands for a character by its number` + example},
		{`"\u"`, `\u stands for a character by its number` + example},
		{`"\u{}"`, `there is no number in \u{}` + example},
		{`"\u{`, `there is no number in \u{}` + example},
		{`"\u{ e9 }"`, `' ' is no hexadecimal digit, so it cannot be in \u{...}`},
		{`"\u{xyz}"`, `'x' is no hexadecimal digit, so it cannot be in \u{...}`},
		{`"\u{e9"`, `\u{e9 has no } at line 1, col 2`},
		{`"\u{e9`, `\u{e9 has no }`},
		{`"\u{00000e9}"`, `\u{00000e9} has more than 6 digits`},
		{`"\u{110000}"`, `\u{110000} is no character, because the last one is \u{10ffff}`},
		{`"\u{d800}"`, `\u{d800} is no character, because d800 to dfff are only halves of one in UTF-16`},
		{`"\u{DFFF}"`, `\u{DFFF} is no character`},
		{"html`a\\u{}`", `there is no number in \u{}` + example + ` at line 1, col 7`},
		{"\"\"\"\nab\n c\\u{}\"\"\"", ` at line 3, col 3`},
		{`"\u{e9}\u{1f600}\u{}"`, ` at line 1, col 17`},
		{`"a ${f "\u{}"}"`, ` at line 1, col 9`},
		{"html`a ${f \"\\u{}\"}`", ` at line 1, col 13`},
		{"\"a ${f\n \"\\u{}\"}\"", ` at line 2, col 3`},
	} {
		_, err := Tokenize(tt.code)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s\ngives %v\nwant  %s", tt.code, err, tt.want)
		} else if strings.Count(err.Error(), "at line") != 1 {
			t.Errorf("%s: more than one place in: %v", tt.code, err)
		}
	}
}

// numbersOf returns the tokens of some code: numbers with their type, and names.
func numbersOf(code string) string {
	tokens, err := Tokenize(code)
	if err != nil {
		return err.Error()
	}
	var out []string
	for _, tok := range tokens[:len(tokens)-1] {
		switch v := tok.Value.(type) {
		case int, float64:
			out = append(out, fmt.Sprintf("%T %v", v, v))
		case string:
			out = append(out, v)
		default:
			out = append(out, fmt.Sprint(tok.Kind))
		}
	}
	return strings.Join(out, ", ")
}

func TestNumbersWithExponent(t *testing.T) {
	minus, plus := fmt.Sprint(TokMinus), fmt.Sprint(TokPlus)
	for _, tt := range []struct{ code, want string }{
		{"1e21", "float64 1e+21"},
		{"1E21", "float64 1e+21"},
		{"1e+21", "float64 1e+21"},
		{"1.5e-3", "float64 0.0015"},
		{"0e0", "float64 0"},
		{"1e0005", "float64 100000"},
		{"1_000e1_0", "float64 1e+13"},
		{"1_0.2_5e2", "float64 1025"},
		{"1.e5", "float64 100000"},
		{"1e-400", "float64 0"}, // the nearest Float
		{"5e-324", "float64 5e-324"},
		{"1.7976931348623157e308", "float64 1.7976931348623157e+308"},
		{"1e5x", "float64 100000, x"},
		{"1e2e3", "float64 100, e3"},
		{"1e2.5", "float64 100, " + fmt.Sprint(TokDot) + ", int 5"},
		{"x-1e3", "x, " + minus + ", float64 1000"},
		// No exponent
		{"1e", "int 1, e"},
		{"1e+", "int 1, e, " + plus},
		{"1e+x", "int 1, e, " + plus + ", x"},
		{"1e-x", "int 1, e, " + minus + ", x"},
		{"1ex", "int 1, ex"},
		{"1e_5", "int 1, e_5"},
		{"1 e5", "int 1, e5"},
		{"1e 5", "int 1, e, int 5"},
		{"1e + 5", "int 1, e, " + plus + ", int 5"},
		{"1else", "int 1, " + fmt.Sprint(Token{Kind: "else"}.Kind)},
		{"0x1e5", "int 485"},
		{"0b1e5", "int 1, e5"},
		{"x1e5", "x1e5"},
		// Mistakes
		{"1e400", "1e400 is too large for a Float at line 1, col 1"},
		{"x + 1_0.5e+999", "1_0.5e+999 is too large for a Float at line 1, col 5"},
		{strings.Repeat("9", 400) + ".0", " is too large for a Float"},
		{"1e5_", "trailing underscore in number literal"},
		{"1e5__0", "double underscore in number literal"},
		{"1_e5", "trailing underscore in number literal"},
	} {
		if got := numbersOf(tt.code); got != tt.want && !(strings.Contains(tt.want, " in number") || strings.HasPrefix(tt.want, " is")) || !strings.Contains(got, tt.want) {
			t.Errorf("%s is %s, want %s", tt.code, got, tt.want)
		}
	}
	tokens, err := Tokenize("1.7976931348623157e308")
	if err != nil || tokens[0].Value != math.MaxFloat64 {
		t.Errorf("the largest Float is %v, %v", tokens, err)
	}
}
