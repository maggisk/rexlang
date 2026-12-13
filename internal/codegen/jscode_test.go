package codegen

import (
	"strings"
	"testing"
)

func TestJSCode(t *testing.T) {
	// The second one is what is left of the first one without the rest
	for source, want := range map[string]string{
		"a = 1 // text\nb /* text\nimport */ c":                            "a = 1 b  c",
		`a("text // \" 'text'", 'it\'s "', b)`:                             "a(, , b)",
		"a = `text ${b + `in ${ {c: 1}.c } side` + d} text \\` text`; e":   "a = b +  {c: 1}.c  + d; e",
		`a = b / c / d; e = /text["'/*]\/more/; f = g[0] / h; i = (j) / k`: "a = b / c / d; e = ; f = g[0] / h; i = (j) / k",
		"function f() { return /[\"]/.test }":                              "function f() { return .test }",
		"a = 'not closed\nb = /not closed\nc":                              "a = b = /not closed\nc",
		"a = `${i++ / 2}px`; b = `${--i / 2 / c--/d}`":                     "a = i++ / 2; b = --i / 2 / c--/d",
		"a = b + /text/ + ++c / d / e":                                     "a = b +  + ++c / d / e",
		"a = {}\n/text\"/.b":                                               "a = {}\n.b",
		"a = /[/]text/.b / c":                                              "a = .b / c",
		"// text":                                                          "",
		"/* text":                                                          "",
		"`text":                                                            "",
	} {
		got := ""
		code, _ := jsCode(source)
		for i, isCode := range code {
			if isCode {
				got += source[i : i+1]
			}
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", source, got, want)
		}
	}
}

// After a ) it takes a parser to know what a / is. Exports after that count in any
// case, because a missing one is worse than one too many.
func TestJSExportsAfterUnclearCode(t *testing.T) {
	for source, want := range map[string]string{
		"export function a(n) { if (n) /`/.test(n); }\nexport function b(n) { return n; }\n": "a b",
		"export function a(n) { return (n + 1) / 2; }\n/*\nexport function b(n)\n*/\n":       "a",
		"export const a = (b) / c / d;\nexport const e = 1;\n":                               "a e",
		"export const a = `\nexport const b = 1`;\nexport const c = 1;\n":                    "a c",
	} {
		if got := strings.Join(JSExports(source), " "); got != want {
			t.Errorf("%q: got %s, want %s", source, got, want)
		}
		if object := asObject(source, nil); strings.Contains(object, "\nexport function b(n) {") {
			t.Errorf("%q: an export is left:\n%s", source, object)
		}
	}
}
