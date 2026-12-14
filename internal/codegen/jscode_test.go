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
		kinds, _ := jsKinds(source)
		for i, kind := range kinds {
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
		// The files of the second review
		{"a text at the end of a ${}", "export const px = (n) => `${n}px`,\n    visible = (on) => `${on ? \"block\" : \"none\"}`,\n    draw = (n) => n + 1;\n", "px visible draw", "on n"},
		{"a text at its start", "export const px = (n) => `${\"x\" + n}`, draw = 1;\nlet a = `${'b'}`, c = 1;\n", "px draw", "n a c"},
		{"a byte order mark", "\ufeffexport function draw(n) { return n + 1; }\n", "draw", "n"},
		{"other white space", "export\u00a0const a = 1, b\u3000=\u2003`voilà`, voilà = 2\u2028let c = 1, d = 2\n// e\u2029export let\ufeffdraw = 3\n", "a b voilà draw", "c d e let"},
		{"line ends of Windows", "export const a = 'b\\\r\n, c = `', draw = 1\r\nlet d, e\r\n", "a draw", "b c d e"},
		{"a regular expression after default", "export default /`/\nexport const draw = 1\n", "draw", "default"},
		{"a variable called of", "const of = 4, a = of / 2; b = `c/`\nfor (const x of /`,/[Symbol.split](b)) of / 2\nexport const d = of / 2, draw = `/` / of\n", "d draw", "of a b x"},
		{"properties that are called like keywords", "const a = b.in / 2, c = `/`; d = b?.of / 2, e = `/`\nexport const name = a.class\nlet e, f\nexport const draw = a.if(1) / 2, g = `/`\n", "name draw g", "a b c d e f"},
		{"a regular expression after for await ()", "for await (const a of b) /`/.test(a)\nexport const draw = 1\nfor await (const c of d) /`/.test(c)\n", "draw", "a b c d"},
		{"async and of at the end of a line", "export const a = async\nlet b = 1, c = 2\nexport const d = of\nlet e, f\n", "a d", "b c e f async of"},

		// What only a parser can read. The answer is yes then, and the engine says what is wrong, if something is
		{"a division after a }", "export const a = { valueOf() { return 4; } } / 2, draw = 1 / 2;\n", "a draw", ""},
		{"a template without an end", "export const a = `${b}`; `\n", "draw", ""},
		{"a text without an end", "export const a = 'b\n", "draw", ""},
		{"a comment without an end", "/* export const a = 1;\n", "draw", ""},
		{"a bracket without an end", "export const a = (1;\n", "draw", ""},
		{"a bracket too many", "export const a = 1);\n", "draw", ""},
		{"a bracket that another one closes", "export const a = [1);\n", "draw", ""},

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
