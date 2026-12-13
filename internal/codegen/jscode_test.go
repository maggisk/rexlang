package codegen

import "testing"

func TestJSCode(t *testing.T) {
	// The second one is what is left of the first one without the rest
	for source, want := range map[string]string{
		"a = 1 // text\nb /* text\nimport */ c":                            "a = 1 b  c",
		`a("text // \" 'text'", 'it\'s "', b)`:                             "a(, , b)",
		"a = `text ${b + `in ${ {c: 1}.c } side` + d} text \\` text`; e":   "a = b +  {c: 1}.c  + d; e",
		`a = b / c / d; e = /text["'/*]\/more/; f = g[0] / h; i = (j) / k`: "a = b / c / d; e = ; f = g[0] / h; i = (j) / k",
		"function f() { return /[\"]/.test }":                              "function f() { return .test }",
		"a = 'not closed\nb = /not closed\nc":                              "a = b = c",
		"// text":                                                          "",
		"/* text":                                                          "",
		"`text":                                                            "",
	} {
		got := ""
		for i, isCode := range jsCode(source) {
			if isCode {
				got += source[i : i+1]
			}
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", source, got, want)
		}
	}
}
