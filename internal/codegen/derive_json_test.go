package codegen_test

import (
	"fmt"
	"math/rand"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestRandomDerivedJSON makes types and values like TestRandomDerivedImpls, and compares the JSON of
// each value with what docs/derive-spec.md, section 5, says, on both targets. The programs also have
// to read
//
//   - this JSON,
//   - the same with other spaces, another order of the fields, fields that no type has, null for a
//     Maybe that is Nothing, and the other form of constructors without arguments,
//   - and one with a mistake in it, for which the error has to say where that is.
//
// What a program has to say is worked out by json, written and spoiled below, which know the spec
// and nothing about package derive.
func TestRandomDerivedJSON(t *testing.T) {
	testRandomDerivedJSON(t, 0, 120)
}

func testRandomDerivedJSON(t *testing.T, first, programs int64) {
	var code, calls strings.Builder
	var want []string
	types, paths := 0, map[string]bool{}
	for seed := first; seed < first+programs; seed++ {
		g := newDeriveGen(seed, true)
		code.WriteString(g.declarations())
		for i := range 4 {
			ty := g.concrete(2)
			if hasFunction(ty, nil) {
				continue
			}
			types++
			name := fmt.Sprintf("p%dv%d", seed, i)
			fmt.Fprintf(&calls, "        _ = println \"%s\"\n", name)
			want = append(want, name)
			fmt.Fprintf(&code, "%sread : String -> Result %s DecodeError\n%sread s = decodeString decoder s\n\n", name, ty.atom(), name)
			var codes, documents []string
			for _, v := range g.pool(ty) {
				text := v.json().text(nil)
				codes = append(codes, v.code())
				documents = append(documents, rexString(v.json().text(g.Rand)))
				want = append(want, text, text, text)
				doc, path := v.spoiled(g.Rand)
				documents = append(documents, rexString(doc.text(g.Rand)))
				want = append(want, "at "+path)
				paths[path] = true
			}
			fmt.Fprintf(&code, "%s : [%s]\n%s =\n    [ %s\n    ]\n\n", name, ty.rex(), name, strings.Join(codes, "\n    , "))
			fmt.Fprintf(&code, "%sdocs =\n    [ %s\n    ]\n\n", name, strings.Join(documents, "\n    , "))
			fmt.Fprintf(&calls, "        _ = results %sread %s %sdocs\n", name, name, name)
		}
	}
	if types < int(programs) || len(paths) < 50 {
		t.Errorf("only %d types and %d places of mistakes", types, len(paths))
	}
	program := deriveJSONPrelude + code.String() + "export\nmain _ =\n    let\n" + calls.String() + "    in 0\n"
	for target, run := range map[string]func(*testing.T, string) (int, string){"native": runGo, "browser": runJS} {
		t.Run(target, func(t *testing.T) {
			exit, out := run(t, program)
			got := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
			name := ""
			for i, line := range want {
				if strings.HasPrefix(line, "p") {
					name = line
				}
				if i >= len(got) || got[i] != line {
					t.Fatalf("%s, line %d: want\n%s\ngot exit code %d and\n%s\n%s", name, i, line, exit, strings.Join(got[min(i, len(got)):min(i+1, len(got))], "\n"), aboutProgram(code.String(), name))
				}
			}
		})
	}
}

const deriveJSONPrelude = `import Std:IO (println)
import Std:Json (Encode, JObj, encode, encodeString)
import Std:Json.Decode (Decode, DecodeError, decodeString, decoder, field, map2)
import Std:Map as Map
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err)
import Std:String (join)

type Noted a = Noted Int a

impl Encode (Noted a) where
    encode noted =
        match noted
            when Noted n x ->
                JObj [("n", encode n), ("x", encode x)]

impl Decode (Noted a) where
    decoder = map2 Noted (field "n" decoder) (field "x" decoder)

results : Encode a => (String -> Result a DecodeError) -> [a] -> [String] -> ()
results read values docs =
    match (values, docs)
        when ([value|others], [same|[wrong|rest]]) ->
            let
                text = encodeString value
                _ = println text
                _ = println (again (read text))
                _ = println (again (read same))
                _ = println (again (read wrong))
            in results read others rest
        when _ ->
            ()

again : Encode a => Result a DecodeError -> String
again result =
    match result
        when Ok value ->
            encodeString value
        when Err e ->
            "at " ++ join "." e.path

`

func rexString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`).Replace(s) + `"`
}

// hasFunction reports whether a value of the type can contain a function.
func hasFunction(ty deriveType, seen []*deriveDecl) bool {
	if ty.name == "->" || slices.ContainsFunc(ty.args, func(arg deriveType) bool { return hasFunction(arg, seen) }) {
		return true
	}
	if ty.decl == nil || slices.Contains(seen, ty.decl) {
		return false
	}
	seen = append(slices.Clone(seen), ty.decl)
	return slices.ContainsFunc(ty.decl.ctors, func(c *deriveCtor) bool {
		return slices.ContainsFunc(c.args, func(arg deriveType) bool { return hasFunction(arg, seen) })
	})
}

// jsonDoc is a JSON document that knows what else would be read as the same.
type jsonDoc struct {
	atom     string // of everything but arrays and objects
	isArray  bool
	keys     []string // of an object
	parts    []*jsonDoc
	bare     string   // the other form of a constructor without arguments
	nothings []string // the fields that are left out, and can be null as well
}

// json returns the document that encode has to give for a value.
func (v *deriveValue) json() *jsonDoc {
	switch v.ty.name {
	case "Int":
		return &jsonDoc{atom: strconv.Itoa(int(v.number))}
	case "Float":
		return &jsonDoc{atom: strings.TrimSuffix(v.text(), ".0")}
	case "Bool":
		return &jsonDoc{atom: v.text()}
	case "String":
		return &jsonDoc{atom: strconv.Quote(v.str)}
	case "()":
		return &jsonDoc{atom: "null"}
	case "[]", "(,)", "Map.Map":
		doc := &jsonDoc{isArray: true}
		for _, arg := range v.args {
			doc.parts = append(doc.parts, arg.json())
		}
		return doc
	}
	c := v.ty.decl.ctors[v.ctor]
	doc := &jsonDoc{}
	if !v.ty.decl.record {
		tagged := &jsonDoc{keys: []string{"$tag"}, parts: []*jsonDoc{{atom: strconv.Quote(c.name)}}}
		if !slices.ContainsFunc(v.ty.decl.ctors, func(c *deriveCtor) bool { return len(c.args) > 0 }) {
			return &jsonDoc{atom: strconv.Quote(c.name), bare: tagged.text(nil)}
		}
		if doc = tagged; len(c.args) == 0 {
			doc.bare = strconv.Quote(c.name)
		}
	}
	for i, arg := range v.args {
		key := strconv.Itoa(i)
		if v.ty.decl.record {
			key = c.fields[i]
			if c.args[i].decl == deriveMaybe { // as declared: a type parameter is none, whatever it stands for
				if arg.ctor == 0 {
					if arg.ty.args[0].name != "()" { // which reads null as Just ()
						doc.nothings = append(doc.nothings, key)
					}
					continue
				}
				arg = arg.args[0]
			}
		}
		doc.keys, doc.parts = append(doc.keys, key), append(doc.parts, arg.json())
	}
	return doc
}

// text returns the document the way encodeString writes it. With random numbers it is one that has to
// be read as the same value.
func (d *jsonDoc) text(g *rand.Rand) string {
	space := func() string {
		if g == nil {
			return ""
		}
		return []string{"", "", "", " ", "  "}[g.Intn(5)]
	}
	comma := func() string {
		if g == nil {
			return ", "
		}
		return space() + "," + space()
	}
	if g != nil && d.bare != "" && g.Intn(2) == 0 {
		return d.bare
	}
	if d.atom != "" {
		return d.atom
	}
	var texts []string
	for i, part := range d.parts {
		text := part.text(g)
		if !d.isArray {
			colon := ": "
			if g != nil {
				colon = space() + ":" + space()
			}
			text = strconv.Quote(d.keys[i]) + colon + text
		}
		texts = append(texts, text)
	}
	if d.isArray {
		return "[" + space() + strings.Join(texts, comma()) + space() + "]"
	}
	if g != nil {
		for _, key := range d.nothings {
			if g.Intn(2) == 0 {
				texts = append(texts, strconv.Quote(key)+":null")
			}
		}
		if g.Intn(3) == 0 {
			texts = append(texts, `"new": {"$tag": [1, null]}`, `"9": 1`)
		}
		g.Shuffle(len(texts), func(i, j int) { texts[i], texts[j] = texts[j], texts[i] })
	}
	return "{" + space() + strings.Join(texts, comma()) + space() + "}"
}

// spoiled returns the document of a value with one mistake, and the path to that.
func (v *deriveValue) spoiled(g *rand.Rand) (doc *jsonDoc, path string) {
	doc = v.json()
	var keys []string
	for at, parent := v, (*jsonDoc)(nil); ; {
		here := at.json()
		index := -1
		if parent != nil {
			index = slices.IndexFunc(parent.parts, func(p *jsonDoc) bool { return p.atom == "?" })
			parent.parts[index] = here
		} else {
			doc = here
		}
		// go on into a part, if there is one
		type step struct {
			value *deriveValue
			key   string // in the path
			part  int
		}
		var steps []step
		isRecord := at.ty.decl != nil && at.ty.decl.record
		for i, arg := range at.args {
			s := step{arg, strconv.Itoa(i), i}
			switch {
			case at.ty.decl == nil:
				s.key = "[" + s.key + "]"
			case isRecord:
				c := at.ty.decl.ctors[0]
				s.key = c.fields[i]
				if c.args[i].decl == deriveMaybe {
					if arg.ctor == 0 {
						continue
					}
					s.value = arg.args[0]
				}
				fallthrough
			default:
				s.part = slices.Index(here.keys, s.key)
			}
			steps = append(steps, s)
		}
		if len(steps) > 0 && g.Intn(4) > 0 {
			s := steps[g.Intn(len(steps))]
			keys = append(keys, s.key)
			here.parts[s.part] = &jsonDoc{atom: "?"}
			at, parent = s.value, here
			continue
		}
		// a mistake here: a part is missing, or this is something else
		if at.ty.name == "(,)" && g.Intn(2) == 0 {
			here.parts = here.parts[1:]
			return doc, strings.Join(keys, ".")
		}
		if at.ty.decl != nil && len(here.keys) > 0 && g.Intn(2) == 0 {
			i := g.Intn(len(here.keys))
			key, isMaybe := here.keys[i], false
			if isRecord {
				c := at.ty.decl.ctors[0]
				isMaybe = c.args[slices.Index(c.fields, key)].decl == deriveMaybe
			}
			if !isMaybe {
				here.keys, here.parts, here.bare = slices.Delete(here.keys, i, i+1), slices.Delete(here.parts, i, i+1), ""
				if key != "$tag" { // an unknown constructor is a mistake of the whole
					keys = append(keys, key)
				}
				return doc, strings.Join(keys, ".")
			}
		}
		wrong := []string{`"?"`, "1.5", "true", "[1, 2, 3, 4, 5, 6, 7, 8, 9]", `{"$tag": "?"}`, "null"}
		wrong = slices.DeleteFunc(wrong, func(w string) bool {
			switch at.ty.name {
			case "Float":
				return w == "1.5"
			case "String":
				return w == `"?"`
			case "Bool":
				return w == "true"
			case "()":
				return w == "null"
			case "[]", "Map.Map": // of which the elements would be read
				return w[0] == '['
			}
			// An object can lack only Maybe fields, and null can be the same as no field
			return isRecord && w[0] == '{' || w == "null"
		})
		if parent != nil {
			wrong = slices.DeleteFunc(wrong, func(w string) bool { return w == "null" })
		}
		*here = jsonDoc{atom: wrong[g.Intn(len(wrong))]}
		return doc, strings.Join(keys, ".")
	}
}

// TestJSONOfLargeTypes has types with much in them, whose values are 500 levels deep. In JavaScript every
// variable of a function takes stack, so it matters how the work is spread over functions.
// conformance/cases/derive/json-limits.rex has the ordinary types.
func TestJSONOfLargeTypes(t *testing.T) {
	list := func(n int, sep, format string) string {
		items := make([]string, n)
		for i := range items {
			items[i] = strings.ReplaceAll(format, "#", strconv.Itoa(i))
		}
		return strings.Join(items, sep)
	}
	var code, calls strings.Builder
	want := ""
	for _, tt := range []struct{ name, decl, start, next string }{
		{"Fields", "Fields = { next : Maybe Fields, " + list(300, ", ", "f# : Int") + " }",
			"Fields Nothing " + list(300, " ", "#"), "Fields (Just t) " + list(300, " ", "#")},
		{"Maybes", "Maybes = { next : Maybe Maybes, " + list(200, ", ", "f# : Maybe Int") + " }",
			"Maybes Nothing " + list(200, " ", "Nothing"), "Maybes (Just t) " + list(200, " ", "(Just #)")},
		{"Ctors", "Ctors = End | " + list(200, " | ", "C# Ctors Int String"), "End", `C199 t 1 "x"`},
		{"Args", "Args = Stop | More Args" + strings.Repeat(" Int", 60), "Stop", "More t " + list(60, " ", "#")},
	} {
		fmt.Fprintf(&code, "type %s\n\nnext%s : %s -> %s\nnext%s t = %s\n\n", tt.decl, tt.name, tt.name, tt.name, tt.name, tt.next)
		fmt.Fprintf(&calls, "        _ = println \"%s ${same (times 499 next%s (%s))}\"\n", tt.name, tt.name, tt.start)
		want += tt.name + " true\n"
	}
	program := "import Std:IO (println)\nimport Std:Json (Encode, encodeString)\nimport Std:Json.Decode (Decode, decodeString, decoder)\nimport Std:Maybe (Maybe, Just, Nothing)\nimport Std:Result (Result, Ok, Err)\n\n" +
		"times n f x =\n    if n == 0 then\n        x\n    else\n        times (n - 1) f (f x)\n\n" +
		"same : (Encode a, Decode a) => a -> Bool\nsame x =\n    let text = encodeString x\n    in\n    match decodeString decoder text |> andSame x\n        when Ok y ->\n            encodeString y == text\n        when Err _ ->\n            false\n\nandSame : a -> Result a b -> Result a b\nandSame _ result = result\n\n" +
		code.String() + "export\nmain _ =\n    let\n" + calls.String() + "    in 0\n"
	for target, run := range map[string]func(*testing.T, string) (int, string){"native": runGo, "browser": runJS} {
		t.Run(target, func(t *testing.T) {
			if exit, out := run(t, program); exit != 0 || out != want {
				t.Errorf("exit code %d, got\n%s\nwant\n%s", exit, out, want)
			}
		})
	}
}

// A function value for many arguments can be used again after each of them.
func TestManyArgumentsOneByOne(t *testing.T) {
	program := "import Std:IO (println)\n\ntype Many = Many" + strings.Repeat(" Int", 40) + "\n\n" +
		"export\nmain _ =\n    let\n        from n = Many n 1\n        from2 = from 2\n        from7 = from 7\n        rest f = f" + strings.Repeat(" 0", 37) +
		"\n        _ = println (rest (from2 3))\n        _ = println (rest (from7 4))\n        _ = println (rest (from2 5))\n    in 0\n"
	zeros := strings.Repeat(" 0", 37) + "\n"
	want := "Many 2 1 3" + zeros + "Many 7 1 4" + zeros + "Many 2 1 5" + zeros
	for target, run := range map[string]func(*testing.T, string) (int, string){"native": runGo, "browser": runJS} {
		if exit, out := run(t, program); exit != 0 || out != want {
			t.Errorf("%s: exit code %d, got\n%s\nwant\n%s", target, exit, out, want)
		}
	}
}
