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
		for i, kind := range jsKinds(source) {
			if kind == jsCodeByte {
				got += source[i : i+1]
			}
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", source, got, want)
		}
	}
}

// After a ) only what is in front of its ( says what a / is.
func TestJSExportsAfterParentheses(t *testing.T) {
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

// What a file exports. An external counts as missing if it is not among that, so this must know every kind of export, and what is in comments,
// texts and other statements must not change it.
func TestJSExportNames(t *testing.T) {
	const all = `// export function inComment() {}
const text = "export function inText() {}", template = ` + "`export const inTemplate = ${text + `export const inner`}`" + `;
export function plain() {}
export async function later() {}
export function* many() {}
export class Thing {}
export const a = 1, b = 2
export let { c, d: e } = thing, [f = 1, ...g] = list, h;
export { x as i, j,
  k };
export * as all from "./all.mjs";
x.export = { export: 1 };
function private_() {}
`
	for _, tt := range []struct{ name, source, exported, not string }{
		{"each kind", all, "plain later many Thing a b c e f g h i j k all", "inComment inText inTemplate inner x text private_ export"},
		{"another file", `export * from "./other.mjs";`, "anything", ""},
		// The files of the review
		{"a line that somebody has commented out", "// export const scale = 2\nexport function draw(n) {\n    return n + 1\n}\n", "draw", "scale n"},
		{"prose", "// Host.mjs: we export const tables and a function\nexport function draw(n) { return n + 1; }\n", "draw", "tables"},
		{"a forgotten export without semicolons", "export const helper = (n) => n + 1\nfunction draw(n) {\n    return helper(n)\n}\n", "helper", "draw n"},
		{"a ; in a text", "export const one = (n) => { const s = \";\"; return n + 1; }, two = (n) => n + 2;\n", "one two", "s n"},
		{"a comment after export", "export /* the sixth */ const six = (n) => n + 6;\nexport // b\n  let /* c */ seven = 7, /* eight */ nine\n", "six seven nine", "eight the b c"},

		{"the end of a statement", "export const a = b\n  .c(d, e), f = g +\n  h\nk(l, m)\nexport let n\nlet o = 1, p = 2\n", "a f n", "b c d e g h k l m o p"},
		{"functions and classes as values", "export const a = async () => {\n  x, y\n}\nclass B { c = 1 }\nexport const d = class E { f() { return 1, 2 } }, g = function h() {}\n", "a d g", "x y B c E f h"},
		{"templates", "export const a = `${b, c}`, d = `${`${e}`}`\nf, g\n", "a d", "b c e f g"},
		{"divisions and regular expressions", "const x = (a) / 2 / 3; // it's\nif (x) /[`\"]/.test(y)\nexport const b = (c) / d, e = /, f/ // , g\n", "b e", "x c d f g"},
		{"a template in a comment", "// `\nexport const a = 1; // `\n/* ` */ export function b() {}\n", "a b", ""},
		{"a text as a name", "export { a as \"b c\" };\n", "a anything", ""},
		{"default", "export default function a() {}\nexport { b as default, default as c } from \"./x.mjs\"\n", "c", "a b"},
	} {
		has := JSExportNames(tt.source)
		for _, name := range strings.Fields(tt.exported) {
			if !has(name) {
				t.Errorf("%s: %s is exported", tt.name, name)
			}
		}
		for _, name := range strings.Fields(tt.not) {
			if has(name) {
				t.Errorf("%s: %s is not exported", tt.name, name)
			}
		}
	}
}
