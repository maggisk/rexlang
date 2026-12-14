package conformance

import (
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestRandomJSON reads random JSON documents on both targets, also ones with a mistake in them, and writes them again. Both targets have to
// say the same, and Go's own package says which documents are right and what is in them. REX_SEEDS=5-5 tries others.
func TestRandomJSON(t *testing.T) {
	t.Parallel()
	seed := int64(1)
	if from, _, ok := strings.Cut(os.Getenv("REX_SEEDS"), "-"); ok {
		seed, _ = strconv.ParseInt(from, 10, 64)
	}
	g := &jsonGen{rand.New(rand.NewSource(seed))}
	var docs []string
	for range 600 {
		doc := g.value(4)
		docs = append(docs, doc, g.broken(doc))
	}
	docs = append(docs, strings.Repeat("[", 1000)+strings.Repeat("]", 1000), strings.Repeat("[", 1001)+strings.Repeat("]", 1001),
		strings.Repeat(`{"a":`, 1000)+"1"+strings.Repeat("}", 1000), strings.Repeat("\n[", 1001), strings.Repeat("[", 200000),
		// What is wrong in a value that another one replaces
		`{"a": 1e400, "a": 1}`, `{"a": `+strings.Repeat("[", 1001)+strings.Repeat("]", 1001)+`, "a": 1}`, `{"a" : "x\":", "a": 1}`)

	dir := t.TempDir()
	var b strings.Builder
	b.WriteString(`import Std:IO (println)
import Std:Json (parse, stringify)
import Std:Result (Ok, Err)

check doc =
    match parse doc
        when Err e ->
            println "wrong: ${e}"
        when Ok json ->
            let text = stringify json
            in println (if parse text == Ok json then text else "reads ${text} in another way")

export
main _ =
    let
`)
	for _, doc := range docs {
		fmt.Fprintf(&b, "        _ = check %s\n", quoted(doc))
	}
	b.WriteString("    in 0\n")
	writeFile(t, filepath.Join(dir, "main.rex"), b.String())
	var lines [2][]string
	for i, target := range targets {
		compiled, program := compile(t, dir, target, "main.rex")
		if compiled.exit != 0 {
			t.Fatal(compiled)
		}
		r := run(t, dir, time.Minute, program[0], program[1:]...)
		if lines[i] = strings.Split(r.stdout, "\n"); r.exit != 0 || len(lines[i]) != len(docs)+1 {
			t.Fatalf("%s: %d lines for %d documents: %s", target, len(lines[i]), len(docs), r)
		}
	}
	wrong, problems := 0, 0
	for i, doc := range docs {
		native, browser := lines[0][i], lines[1][i]
		want, isRight := canonical(doc)
		if isRight && native != want || !isRight && !strings.HasPrefix(native, "wrong: line ") || native != browser {
			if problems++; problems < 10 {
				t.Errorf("%.300q\nwant    %.300s\nnative  %.300s\nbrowser %.300s", doc, want, native, browser)
			}
		}
		if !isRight {
			wrong++
		}
	}
	if wrong < len(docs)/5 || wrong > len(docs)*2/3 {
		t.Errorf("%d of %d documents are wrong", wrong, len(docs))
	}
}

// canonical returns what stringify should make of a document, or says that it is wrong.
func canonical(doc string) (string, bool) {
	if !json.Valid([]byte(doc)) {
		return "wrong", false
	}
	d := json.NewDecoder(strings.NewReader(doc))
	d.UseNumber()
	isRight, depth := true, 0
	var value func() string
	value = func() string {
		token, err := d.Token()
		if err != nil {
			panic(err)
		}
		switch v := token.(type) {
		case json.Delim:
			if depth++; depth > 1000 {
				isRight = false
			}
			defer func() { depth-- }()
			var keys, parts []string
			for d.More() {
				if v == '[' {
					parts = append(parts, value())
					continue
				}
				key := value()
				if i := slices.Index(keys, key); i >= 0 {
					parts[i] = key + ": " + value()
				} else {
					keys, parts = append(keys, key), append(parts, key+": "+value())
				}
			}
			d.Token()
			return string(v) + strings.Join(parts, ", ") + map[json.Delim]string{'[': "]", '{': "}"}[v]
		case json.Number:
			x, err := strconv.ParseFloat(v.String(), 64)
			isRight = isRight && err == nil
			text := strconv.FormatFloat(x, 'f', -1, 64)
			if x != 0 && (x >= 1e21 || x <= -1e21 || x < 1e-6 && x > -1e-6) {
				text = strings.Replace(strings.Replace(strconv.FormatFloat(x, 'e', -1, 64), "e-0", "e-", 1), "e+0", "e+", 1)
			}
			return text
		case string:
			var b strings.Builder
			for _, c := range v {
				switch {
				case c == '"' || c == '\\':
					b.WriteString("\\" + string(c))
				case c == '\n', c == '\r', c == '\t':
					b.WriteString(map[rune]string{'\n': "\\n", '\r': "\\r", '\t': "\\t"}[c])
				case c < ' ':
					fmt.Fprintf(&b, "\\u%04x", c)
				default:
					b.WriteRune(c)
				}
			}
			return `"` + b.String() + `"`
		case nil:
			return "null"
		default:
			return fmt.Sprint(v)
		}
	}
	text := value()
	if _, err := d.Token(); err != io.EOF {
		return "wrong", false
	}
	return text, isRight
}

type jsonGen struct{ *rand.Rand }

func (g *jsonGen) pick(choices ...string) string { return choices[g.Intn(len(choices))] }

func (g *jsonGen) space() string { return g.pick("", "", "", "", " ", "\n", "\t", "\r\n", "  ") }

func (g *jsonGen) str() string {
	var b strings.Builder
	for range g.Intn(6) {
		b.WriteString(g.pick("a", "b", "1", "é", "日本", "😀", " ", "/", `\n`, `\"`, `\\`, `\/`, `\b\f\r\t`, `\u0000`, `\u001F`, `\u00e9`, `\ud83d\ude00`, `\uD83D`, `\ude00`, `\ud83d\n`, `\ud83d\u0041`,
			`\ud83d\ud83d\ude00`, "\x7f", "\u2028", "__proto__", "\ufeff", "'", "{", "]"))
	}
	return `"` + b.String() + `"`
}

func (g *jsonGen) value(depth int) string {
	value := ""
	switch k := g.Intn(10); {
	case depth > 0 && k < 3:
		items := make([]string, g.Intn(5))
		for i := range items {
			items[i] = g.value(depth - 1)
		}
		value = "[" + g.space() + strings.Join(items, ",") + "]"
	case depth > 0 && k < 7:
		pairs := make([]string, g.Intn(7))
		if g.Intn(20) == 0 {
			pairs = make([]string, 40)
		}
		for i := range pairs {
			key := g.pick(`"a"`, `"b"`, `"1"`, `"2"`, `"10"`, `"01"`, `"-1"`, `"__proto__"`, `"constructor"`, `"toString"`, `""`, `"\u0061"`, g.str(), strconv.Quote(strconv.Itoa(g.Intn(30))))
			pairs[i] = g.space() + key + g.space() + ":" + g.value(depth-1)
		}
		value = "{" + g.space() + strings.Join(pairs, ",") + "}"
	case k == 7:
		value = g.pick("true", "false", "null")
	case k == 8:
		value = g.str()
	default:
		value = g.pick("0", "-0", "-0.0", "1", "-17", "1.5", "0.1", "1e5", "1E+5", "2e-7", "1e21", "123456789012345678901234567890", "1e-400", "9007199254740993", "0.000001", "5e-324", "1.7976931348623157e308",
			strconv.FormatFloat(g.NormFloat64()*1000, 'g', -1, 64), strconv.Itoa(g.Intn(1000)))
		if g.Intn(60) == 0 {
			value = g.pick("1e400", "-1e309", strings.Repeat("9", 400))
		}
	}
	return g.space() + value + g.space()
}

// broken changes a document somewhere.
func (g *jsonGen) broken(doc string) string {
	runes := []rune(doc)
	for range 1 + g.Intn(2) {
		i := g.Intn(len(runes) + 1)
		rest := slices.Clone(runes[i:])
		if len(rest) > 0 && g.Intn(3) > 0 {
			rest = rest[1:]
		}
		if g.Intn(8) == 0 {
			rest = nil
		}
		runes = append(runes[:i], []rune(g.pick("", "", ",", ":", "\"", "{", "}", "[", "]", "\\", "\\u12", "0", "-", "+", ".", "e", "x", "nul", "NaN", "undefined_and_much_more_than_that", "'", "é", "😀", "\n", "\x00", "\u00a0", "//"))...)
		runes = append(runes, rest...)
	}
	return string(runes)
}
