package conformance

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	compiler "github.com/maggisk/rexlang/internal/compile"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// TestLibraryOnBothTargets calls every export of the standard library with random arguments on both targets, and compares what
// they return. The arguments are ordinary ones, empty ones, negative ones, very large ones and texts that are not ASCII. They
// are made from the types of the exports, so a new export is called without a change here. If one has a type that this does
// not know, the test says so.
//
// REX_SEEDS=10-20 tries other programs, REX_ONLY=Math,List.map only calls these, and REX_KEEP=dir writes the programs there.
func TestLibraryOnBothTargets(t *testing.T) {
	first, last := 1, 3
	if from, to, ok := strings.Cut(os.Getenv("REX_SEEDS"), "-"); ok {
		first, _ = strconv.Atoi(from)
		last, _ = strconv.Atoi(to)
	}
	exports := libraryValues(t)
	if only := os.Getenv("REX_ONLY"); only != "" {
		exports = slices.DeleteFunc(exports, func(e libraryExport) bool { return !isIn(strings.Split(only, ","), e) })
	}
	for seed := first; seed < last; seed++ {
		t.Run(fmt.Sprintf("seed %d", seed), func(t *testing.T) {
			t.Parallel()
			compareLibrary(t, exports, int64(seed))
		})
	}
}

// libraryExport is a value that a module of the standard library exports.
type libraryExport struct {
	module, name string
	scheme       types.Scheme
}

func (e libraryExport) String() string { return e.module + "." + e.name }

// byHand has calls for what random arguments say nothing about. None of them may be false.
var byHand = map[string][]string{
	// What is random or the time of now only has a form
	"Random.rngFromSystem": {`show (let (n, _) = Random.rngInt 1 6 (Random.rngFromSystem ()) in n >= 1 && n <= 6)`,
		`show (List.unique (List.map (\_ -> Random.rngFromSystem ()) (List.range 0 20)) |> List.length > 10)`},
	"Random.randomInt":   {`show (let n = Random.randomInt (-3) 3 in n >= -3 && n <= 3)`},
	"Random.randomFloat": {`show (let x = Random.randomFloat () in x >= 0.0 && x < 1.0)`},
	"Random.randomBool":  {`show (let b = Random.randomBool () in b || not b)`},
	"Random.shuffle": {`show (List.sort (Random.shuffle ["é", "b", "", "b", "a"]))`, `show (List.sort (Random.shuffle (List.range (-5) 5)))`,
		`show (Random.shuffle (List.range 0 100) != List.range 0 100)`},
	"DateTime.now":    {`show (DateTime.toMillis (DateTime.now ()) > 1700000000000)`},
	"Parallel.numCPU": {`show (Parallel.numCPU > 0)`},
	// What has to do with actors. The cases in actors/ have the rest
	"Process.spawn":          {`show (Process.call (Process.spawn \me -> Process.send (Process.receive me) "ß") (\reply -> reply))`},
	"Process.send":           {`show (Process.send (Process.spawn (\me -> ())) "")`},
	"Process.receive":        {`show (Process.call (Process.spawn \me -> Process.send (Process.receive me) (-1)) (\reply -> reply))`},
	"Process.receiveTimeout": {`show (Process.call (Process.spawn \me -> let reply = Process.receive me in Process.send reply (Maybe.isNothing (Process.receiveTimeout me (-5)))) (\reply -> reply))`},
	"Process.call":           {`show (Process.call (Process.spawn \me -> ()) (\reply -> reply) + 1)`},
	"Process.tryCall":        {`show (Result.map (\n -> n + 1) (Process.tryCall (Process.spawn \me -> ()) (\reply -> reply)))`},
	"Process.monitor":        {`show (Process.monitor (Process.spawn (\me -> ())) (Process.spawn (\me -> ())) "")`},
}

// How to compare what an export returns, where it is not simply the same text.
var (
	// These come from the host, and the last digits can differ
	nearly = []string{"Math.sin", "Math.cos", "Math.tan", "Math.asin", "Math.acos", "Math.atan", "Math.atan2", "Math.log", "Math.exp", "Math.pow", "Math.logBase"}
	// Ints beyond 2^53 are the number nearest to the native one
	nearest = []string{"Bitwise", "Math.round", "Math.floor", "Math.ceiling", "Math.truncate"}
	// These take large numbers, and all others get numbers with which they cannot go beyond 2^53 or take all memory
	takesLarge = []string{"Bitwise", "Math", "String.fromCharCode", "Random.rngMake", "DateTime.fromMillis", "Json.encodeNum"}
)

func isIn(list []string, e libraryExport) bool {
	return slices.Contains(list, e.module) || slices.Contains(list, e.String())
}

func compareLibrary(t *testing.T, exports []libraryExport, seed int64) {
	g := &callGen{Rand: rand.New(rand.NewSource(seed)), aliases: map[string]string{}}
	var calls []libraryCall
	for _, e := range exports {
		if hand, ok := byHand[e.String()]; ok {
			for _, code := range hand {
				calls = append(calls, libraryCall{e, code})
			}
			continue
		}
		for range 12 {
			code, err := g.call(e)
			if err != nil {
				t.Fatalf("%s: %v. Teach callGen how to make a value of this type, or write a call by hand", e, err)
			}
			calls = append(calls, libraryCall{e, code})
		}
	}
	g.compare(t, calls, fmt.Sprintf("library%d.rex", seed), "println text")
}

// libraryCall is an expression for the text of what an export returns.
type libraryCall struct {
	of   libraryExport
	code string
}

// compare runs calls on both targets and compares the results. show prints the text of each.
func (g *callGen) compare(t *testing.T, calls []libraryCall, file, show string) {
	var b strings.Builder
	for _, m := range stdlibModules(t) {
		if m != "Js" {
			fmt.Fprintf(&b, "import Std:%s as %s\n", m, aliasOf(m))
		}
	}
	b.WriteString(`import Std:IO (println)

run n f =
    let
        _ = println "@@${n}"
        start = DateTime.toMillis (DateTime.now ())
        worker = Process.spawn \me ->
            let reply = Process.receive me
            in Process.send reply (f ())
    in
    match Process.tryCall worker (\reply -> reply)
        when Result.Ok text ->
            ` + show + `
        when Result.Err _ ->
            println "failed"

`)
	for _, name := range g.order {
		fmt.Fprintf(&b, "%s : %s -> %s\n%s x = x\n\n", g.aliases[name], name, name, g.aliases[name])
	}
	for i, c := range calls {
		fmt.Fprintf(&b, "call%d _ =\n    %s\n\n", i, c.code)
	}
	b.WriteString("export\nmain _ =\n    let\n")
	for i := range calls {
		fmt.Fprintf(&b, "        _ = run %d call%d\n", i, i)
	}
	b.WriteString("    in 0\n")

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "main.rex"), b.String())
	if keep := os.Getenv("REX_KEEP"); keep != "" {
		writeFile(t, filepath.Join(keep, file), b.String())
	}
	var outputs, errors [2][]string
	for i, target := range targets {
		compiled, program := compile(t, dir, target, "main.rex")
		if compiled.exit != 0 {
			t.Fatal(compiled)
		}
		r := run(t, dir, time.Minute, "env", append([]string{"TZ=America/New_York"}, program...)...)
		if r.exit != 0 || r.timedOut {
			t.Fatalf("%s: %s", target, r)
		}
		outputs[i] = strings.Split(r.stdout, "@@")[1:]
		errors[i] = strings.Split(r.stderr, "\n")
		if len(outputs[i]) != len(calls) {
			t.Fatalf("%s: %d results for %d calls", target, len(outputs[i]), len(calls))
		}
	}
	wrong := map[string]int{}
	for i, c := range calls {
		a, b := outputs[0][i], outputs[1][i]
		if byHand[c.of.String()] != nil && strings.HasSuffix(a, "\nfalse\n") {
			t.Errorf("%s is false", c.code)
		}
		if a == b || isIn(nearly, c.of) && sameNumbers(a, b, false) || isIn(nearest, c.of) && sameNumbers(a, b, true) {
			continue
		}
		if wrong[c.of.String()]++; wrong[c.of.String()] <= 3 {
			t.Errorf("%s\nnative:  %q\nbrowser: %q", c.code, a, b)
		}
	}
	if len(wrong) == 0 && !slices.Equal(errors[0], errors[1]) {
		t.Errorf("other failures:\nnative: %s\nbrowser: %s", indent(strings.Join(errors[0], "\n")), indent(strings.Join(errors[1], "\n")))
	}
}

// sameNumbers compares the last lines of two results as numbers. With integers, the first one is an Int, and the other one the
// nearest number that JavaScript has. Otherwise they can differ in the last digits.
func sameNumbers(native, browser string, integers bool) bool {
	last := func(s string) string {
		lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
		return lines[len(lines)-1]
	}
	a, errA := strconv.ParseFloat(last(native), 64)
	b, errB := strconv.ParseFloat(last(browser), 64)
	if errA != nil || errB != nil {
		return false
	}
	if integers {
		n, err := strconv.ParseInt(last(native), 10, 64)
		return err == nil && float64(n) == b
	}
	return a == b || math.Abs(a-b) <= 1e-13*max(math.Abs(a), math.Abs(b)) || max(math.Abs(a), math.Abs(b)) < 1e-15
}

// ---------------------------------------------------------------------------
// What there is
// ---------------------------------------------------------------------------

// libraryValues returns everything that the modules of the standard library export and that both targets have, but types,
// constructors and the methods of traits.
func libraryValues(t *testing.T) []libraryExport {
	var list []libraryExport
	for _, module := range stdlibModules(t) {
		source := sourceFor(module, "native")
		if source == "" || module == "Js" {
			continue
		}
		path := filepath.Join(stdlibDir, filepath.FromSlash(strings.ReplaceAll(module, ".", "/"))+".rex")
		r, err := compiler.Check(compiler.Options{Path: path, Target: "native", For: compiler.Library})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range exportsOf(t, source) {
			if nativeOnly[module+"."+e.name] {
				continue
			}
			for _, s := range r.Entry.Exports(e.name) {
				if s.Kind == symbol.Value || s.Kind == symbol.External {
					list = append(list, libraryExport{module, e.name, r.Types.Program.SchemeOf(s)})
				}
			}
		}
	}
	if len(list) < 200 {
		t.Fatalf("found only %d exports", len(list))
	}
	return list
}

func aliasOf(module string) string { return module[strings.LastIndex(module, ".")+1:] }

// ---------------------------------------------------------------------------
// Calls
// ---------------------------------------------------------------------------

// callGen makes expressions of given types.
type callGen struct {
	*rand.Rand
	large bool
	// isSteady says that a function which gets its own result again and again must not make it larger each time
	isSteady bool
	of       libraryExport
	aliases  map[string]string // functions that only have a type, by that type
	order    []string
}

// call returns an expression for the text of what an export returns for random arguments.
func (g *callGen) call(e libraryExport) (code string, err error) {
	defer func() {
		if problem, ok := recover().(error); ok {
			err = problem
		}
	}()
	g.of, g.large = e, isIn(takesLarge, e)
	args := make([]types.Type, len(e.scheme.Params))
	for i, p := range e.scheme.Params {
		choices := []types.Type{types.TInt, types.TString, types.TFloat, types.TBool, types.TTuple([]types.Type{types.TInt, types.TString}), types.TList(types.TInt), types.TList(types.TString)}
		for _, c := range e.scheme.Constraints {
			if c.Param == p && c.Trait == symbol.Num {
				choices = []types.Type{types.TInt, types.TFloat}
			}
		}
		args[i] = choices[g.Intn(len(choices))]
	}
	ty := types.Substitute(e.scheme.Ty, e.scheme.Params, args)
	code = aliasOf(e.module) + "." + e.name
	for {
		arg, result, ok := types.SplitFun(ty)
		if !ok {
			return g.show(code, ty), nil
		}
		code += " " + g.value(arg, nil, 0)
		ty = result
	}
}

// ---------------------------------------------------------------------------
// Long arguments
// ---------------------------------------------------------------------------

// TestLongInputs calls every export that takes a list, a Map, a Stream, a String or a number of elements with 100,000 of them. That must not use up the
// stack, and not take time with the square of the length. That would be many seconds, and now none takes more than a fifth of one.
func TestLongInputs(t *testing.T) {
	t.Parallel()
	g := &callGen{Rand: rand.New(rand.NewSource(1)), aliases: map[string]string{}, isSteady: true}
	var calls []libraryCall
	for _, e := range libraryValues(t) {
		if code := longByHand[e.String()]; code != "" {
			calls = append(calls, libraryCall{e, code})
			continue
		}
		if byHand[e.String()] != nil {
			continue
		}
		for i := range g.longParams(e) {
			variants := []int{len(calls) % 3}
			if g.isText(e, i) { // what a text is made of matters
				variants = []int{0, 1, 2}
			}
			for _, variant := range variants {
				calls = append(calls, libraryCall{e, g.longCall(e, i, variant)})
			}
		}
	}
	g.compare(t, calls, "long.rex", `let time = DateTime.toMillis (DateTime.now ()) - start
            in println "${String.length text} ${String.take 60 text} ... ${String.drop (String.length text - 60) text}${if time > 3000 then " after ${time} ms" else ""}"`)
}

var longByHand = map[string]string{
	// These compare each element with all different ones before it, as they say, because they only ask for Eq
	"List.unique":   `show (List.unique (List.map (\n -> n % 10) (List.range 0 100000)))`,
	"List.uniqueBy": `show (List.uniqueBy (\n -> n % 10) (List.range 0 100000))`,
	// It has to go through many streams that are empty for one that is not
	"Stream.flatMap": `show (Stream.toList (Stream.flatMap (\n -> if n == 50000 then Stream.fromList [n, n] else Stream.Empty) (Stream.range 0 100000)))`,
	// The result is random
	"Random.shuffle": `show (List.sort (Random.shuffle (List.range 0 100000)) == List.range 0 100000)`,
}

// longParams returns which parameters of an export can be long.
func (g *callGen) longParams(e libraryExport) []int {
	var long []int
	ty := e.scheme.Ty
	for i := 0; ; i++ {
		arg, result, ok := types.SplitFun(ty)
		if !ok {
			return long
		}
		if con, ok := arg.(types.TCon); ok {
			switch nameOf(con.Sym) {
			case "List", "String", "Map.Map", "Stream.Stream":
				long = append(long, i)
			case "Int":
				if slices.Contains([]string{"List", "Stream", "String", "Random", "Parallel"}, e.module) && e.name != "fromCharCode" {
					long = append(long, i)
				}
			}
		}
		ty = result
	}
}

// isText reports whether one of the parameters that can be long is a String.
func (g *callGen) isText(e libraryExport, which int) bool {
	ty := e.scheme.Ty
	for range g.longParams(e)[which] {
		_, ty, _ = types.SplitFun(ty)
	}
	arg, _, _ := types.SplitFun(ty)
	return nameOf(arg.(types.TCon).Sym) == "String"
}

const longLength = 100000

// longCall returns a call in which one of the long parameters has a long argument. variant is a number from 0 on.
func (g *callGen) longCall(e libraryExport, which, variant int) string {
	g.of, g.large = e, false
	args := make([]types.Type, len(e.scheme.Params))
	for i, p := range e.scheme.Params {
		args[i] = []types.Type{types.TInt, types.TString, types.TTuple([]types.Type{types.TInt, types.TString})}[variant]
		for _, c := range e.scheme.Constraints {
			if c.Param == p && c.Trait == symbol.Num {
				args[i] = types.TInt
			}
		}
	}
	ty := types.Substitute(e.scheme.Ty, e.scheme.Params, args)
	code := aliasOf(e.module) + "." + e.name
	long := g.longParams(e)[which]
	for i := 0; ; i++ {
		arg, result, ok := types.SplitFun(ty)
		if !ok {
			return g.show(code, ty)
		}
		switch {
		case i == long:
			code += " " + g.longValue(arg, variant)
		case e.String() == "String.repeat" && g.typ(arg) == "Int":
			code += " 3" // not 40,000 times 100,000
		case g.typ(arg) == "Int":
			code += " (" + g.pick("3", "0", "40000") + ")"
		default:
			code += " " + g.value(arg, nil, 2)
		}
		ty = result
	}
}

func (g *callGen) longValue(ty types.Type, variant int) string {
	con := ty.(types.TCon)
	list := func(item string) string {
		return fmt.Sprintf("(List.map (\\n -> %s) (List.range 0 %d))", item, longLength)
	}
	switch nameOf(con.Sym) {
	case "Int":
		return strconv.Itoa(longLength)
	case "List":
		return g.as(ty, list(g.element(con.Args[0])))
	case "Stream.Stream":
		return g.as(ty, "Stream.fromList "+list(g.element(con.Args[0])))
	case "Map.Map":
		return g.as(ty, fmt.Sprintf("Map.fromList %s", list("("+g.element(con.Args[0])+", "+g.element(con.Args[1])+")")))
	}
	switch g.of.String() {
	case "Json.parse", "Json.Decode.decodeString":
		return []string{`("[" ++ String.repeat 100000 "1, " ++ "1]")`, `(Json.stringify (Json.JObj (List.map (\n -> ("${n * 7919 % 100003}", Json.JStr "é")) (List.range 0 100000))))`, `("\"" ++ String.repeat 100000 "\\n" ++ "\"")`}[variant]
	case "DateTime.format", "DateTime.formatLocal", "DateTime.parse":
		return fmt.Sprintf(`(String.repeat 20000 %s)`, []string{`"YYYY-"`, `"2024-"`, `"é"`}[variant])
	}
	return fmt.Sprintf(`(String.repeat %d %s)`, longLength, []string{`"ab, "`, `" "`, `"é😀\n"`}[variant])
}

// element returns an expression for an element of a long list, where n is its number.
func (g *callGen) element(ty types.Type) string {
	con := ty.(types.TCon)
	switch nameOf(con.Sym) {
	case "Int":
		return "n * 7919 % 100003"
	case "String":
		return `"é${n * 7919 % 100003}"`
	case "Tuple":
		items := make([]string, len(con.Args))
		for i, a := range con.Args {
			items[i] = g.element(a)
		}
		return "(" + strings.Join(items, ", ") + ")"
	case "List":
		return "[" + g.element(con.Args[0]) + "]"
	case "Json.Json":
		return "Json.JNum (Math.toFloat n)"
	}
	return g.value(ty, nil, 2)
}

// as returns an expression that has a certain type, also where nothing else would say which.
func (g *callGen) as(ty types.Type, code string) string {
	name := g.typ(ty)
	if g.aliases[name] == "" {
		g.aliases[name] = fmt.Sprintf("type%d", len(g.aliases))
		g.order = append(g.order, name)
	}
	return fmt.Sprintf("(%s (%s))", g.aliases[name], code)
}

func nameOf(s *symbol.Symbol) string {
	if s.Module == nil || s.Module.Path == symbol.PreludePath {
		return s.Name
	}
	return aliasOf(s.Module.Path) + "." + s.Name
}

func (g *callGen) typ(ty types.Type) string {
	con := ty.(types.TCon)
	args := make([]string, len(con.Args))
	for i, a := range con.Args {
		args[i] = g.typ(a)
	}
	switch con.Sym {
	case symbol.List:
		return "[" + args[0] + "]"
	case symbol.Tuple:
		return "(" + strings.Join(args, ", ") + ")"
	case symbol.Fun:
		return "(" + args[0] + " -> " + args[1] + ")"
	case symbol.Unit:
		return "()"
	}
	if len(args) == 0 {
		return nameOf(con.Sym)
	}
	return "(" + nameOf(con.Sym) + " " + strings.Join(args, " ") + ")"
}

// show returns an expression for the text of a value.
func (g *callGen) show(code string, ty types.Type) string {
	con := ty.(types.TCon)
	switch nameOf(con.Sym) {
	case "Stream.Stream":
		return fmt.Sprintf("show (Stream.take 12 (%s))", code)
	case "DateTime.Instant":
		return fmt.Sprintf("show (DateTime.toMillis (%s))", code)
	case "DateTime.Duration":
		return fmt.Sprintf("show (DateTime.toMilliseconds (%s))", code)
	case "Decode.Decoder":
		return fmt.Sprintf("show (List.map (\\json -> show (Decode.run (%s) json)) [%s, %s, %s, Json.JArr [Json.JNum 1.0, Json.JNum (-2.0)], Json.JStr \"é\", Json.JNum 5.0])", g.as(ty, code), g.json(2), g.json(1), g.json(3))
	case "Fun":
		return g.show(code+" "+g.value(con.Args[0], nil, 0), con.Args[1])
	}
	return "show " + g.as(ty, code)
}

// A variable that a function has as a parameter.
type parameter struct {
	name string
	ty   types.Type
}

func (g *callGen) pick(choices ...string) string { return choices[g.Intn(len(choices))] }

// value returns an expression of a type.
func (g *callGen) value(ty types.Type, scope []parameter, depth int) string {
	con, ok := ty.(types.TCon)
	if !ok {
		panic(fmt.Errorf("there is no value for %T", ty))
	}
	if len(scope) > 0 && g.Intn(4) > 0 {
		if code := g.fromScope(ty, scope); code != "" {
			return code
		}
	}
	arg := func(i int) string { return g.value(con.Args[i], scope, depth+1) }
	several := func(item func() string) string {
		n := g.pick("0", "1", "2", "3", "5", "9")
		count, _ := strconv.Atoi(n)
		if depth > 1 {
			count = min(count, 2)
		}
		items := make([]string, count)
		for i := range items {
			items[i] = item()
		}
		return "[" + strings.Join(items, ", ") + "]"
	}
	switch name := nameOf(con.Sym); name {
	case "Int":
		return g.integer()
	case "Float":
		return g.float()
	case "String":
		return quoted(g.text())
	case "Bool":
		return g.pick("true", "false")
	case "Unit":
		return "()"
	case "List":
		return g.as(ty, several(func() string { return arg(0) }))
	case "Tuple":
		items := make([]string, len(con.Args))
		for i := range items {
			items[i] = arg(i)
		}
		return "(" + strings.Join(items, ", ") + ")"
	case "Fun":
		p := parameter{fmt.Sprintf("x%d", len(scope)), con.Args[0]}
		return fmt.Sprintf("(\\%s -> %s)", p.name, g.value(con.Args[1], append(slices.Clone(scope), p), depth+1))
	case "Ordering":
		return g.pick("LT", "EQ", "GT")
	case "Maybe.Maybe":
		if g.Intn(3) == 0 {
			return g.as(ty, "Maybe.Nothing")
		}
		return fmt.Sprintf("(Maybe.Just %s)", arg(0))
	case "Result.Result":
		if g.Intn(2) == 0 {
			return g.as(ty, "Result.Err "+arg(1))
		}
		return g.as(ty, "Result.Ok "+arg(0))
	case "Map.Map":
		return g.as(ty, "Map.fromList "+several(func() string { return "(" + arg(0) + ", " + arg(1) + ")" }))
	case "Stream.Stream":
		return g.as(ty, "Stream.fromList "+several(func() string { return arg(0) }))
	case "Json.Json":
		return g.json(3 - min(depth, 2))
	case "Decode.Decoder":
		return g.decoder(con.Args[0], scope, depth)
	case "Decode.DecodeError":
		return fmt.Sprintf("(Decode.DecodeError { path = %s, message = %s, value = %s })", g.value(types.TList(types.TString), nil, 2), quoted(g.text()), g.json(1))
	case "DateTime.Instant":
		if strings.Contains(g.of.name, "Local") { // the targets know the same time zones, but maybe not for all times
			return fmt.Sprintf("(DateTime.fromMillis %d)", g.Int63n(2e12))
		}
		return fmt.Sprintf("(DateTime.fromMillis (%d))", g.Int63n(8e14)-4e14)
	case "DateTime.Duration":
		return fmt.Sprintf("(DateTime.milliseconds (%d))", g.Int63n(8e12)-4e12)
	case "DateTime.DateTimeParts":
		n := func(limit int) int { // mostly one that exists
			if g.Intn(10) == 0 {
				return g.Intn(200) - 100
			}
			return g.Intn(limit)
		}
		year := g.Intn(15000) - 5000
		if strings.Contains(g.of.name, "Local") {
			year = 1975 + g.Intn(60)
		}
		return fmt.Sprintf("(DateTime.DateTimeParts { year = %d, month = %d, day = %d, hour = %d, minute = %d, second = %d, millisecond = %d })",
			year, g.Intn(12)+1, n(28)+1, n(24), n(60), n(60), n(1000))
	case "DateTime.Weekday":
		return "DateTime." + g.pick("Monday", "Wednesday", "Sunday")
	case "Random.Rng":
		return fmt.Sprintf("(Random.rngMake %s)", g.integer())
	case "Server.Request":
		return fmt.Sprintf("(Server.Request { method = \"GET\", path = %s, headers = %s, body = %s, query = %[2]s })", quoted(g.text()), g.value(types.TList(types.TTuple([]types.Type{types.TString, types.TString})), nil, 1), quoted(g.text()))
	case "Server.Response":
		return fmt.Sprintf("(Server.Response { status = 200, headers = %s, body = %s })", g.value(types.TList(types.TTuple([]types.Type{types.TString, types.TString})), nil, 1), quoted(g.text()))
	default:
		panic(fmt.Errorf("there is no value for %s", name))
	}
}

// fromScope returns an expression that uses a parameter, or "".
func (g *callGen) fromScope(ty types.Type, scope []parameter) string {
	p := scope[g.Intn(len(scope))]
	same := g.typ(p.ty) == g.typ(ty)
	switch nameOf(ty.(types.TCon).Sym) {
	case "Bool":
		if _, _, isFunction := types.SplitFun(p.ty); !isFunction && !strings.Contains(g.typ(p.ty), "Decoder") && !strings.Contains(g.typ(p.ty), "Stream") {
			return fmt.Sprintf("(%s %s %s)", p.name, g.pick("<", "==", "!=", ">="), g.value(p.ty, nil, 2))
		}
	case "Int":
		if same {
			if g.isSteady {
				return fmt.Sprintf("(%s)", g.pick(p.name, p.name+" + 1", "0 - "+p.name))
			}
			return fmt.Sprintf("(%s)", g.pick(p.name, p.name+" + 1", "0 - "+p.name, p.name+" * 2", p.name+" % 3"))
		}
		if g.typ(p.ty) == "String" {
			return fmt.Sprintf("(String.length %s)", p.name)
		}
	case "Ordering":
		for _, other := range scope {
			if g.typ(other.ty) == g.typ(p.ty) && other.name != p.name {
				return fmt.Sprintf("(compare %s)", g.pick(p.name+" "+other.name, other.name+" "+p.name))
			}
		}
	case "String":
		if same && !g.isSteady {
			return g.pick(p.name, "("+p.name+" ++ \"é\")")
		}
		if name := g.typ(p.ty); name == "Int" || name == "Float" || name == "Bool" {
			return fmt.Sprintf("(show %s)", p.name)
		}
	}
	if same {
		return p.name
	}
	return ""
}

func (g *callGen) integer() string {
	n := int64(g.Intn(12) - 3)
	switch k := g.Intn(10); {
	case g.large && k < 6:
		edges := []int64{1 << 53, 1<<53 - 1, 1 << 32, 1<<32 - 1, 1 << 31, 0xD800, 0xDFFF, 0xE000, 0x1F600, 0x10FFFF, 0x110000, 64, 63, 32, 31, 65}
		if n = edges[g.Intn(len(edges))]; k < 3 {
			n = g.Int63n(1<<uint(1+g.Intn(53))) + 1
		}
		if g.Intn(2) == 0 {
			n = -n
		}
	case k < 8:
	case k == 8:
		n = int64(g.Intn(300) - 150)
	default:
		n = 0
	}
	return fmt.Sprintf("(%d)", n)
}

func (g *callGen) float() string {
	if g.large && g.Intn(8) == 0 {
		return g.pick("9223372036854775807.0", "(-9223372036854775808.0)", "9007199254740993.0")
	}
	if g.Intn(3) == 0 {
		return g.pick("0.0", "1.0", "(-1.0)", "0.5", "(-0.5)", "2.5", "(-2.5)", "(-0.0)", "1.5", "0.49999999999999994", "(0.0 / 0.0)", "(1.0 / 0.0)", "(-1.0 / 0.0)",
			"4503599627370495.5", "(1.0 * 10.0 * 10.0 / 3.0)", "0.1", "0.000001", "0.0000001")
	}
	x := (g.Float64() - 0.5) * math.Pow(10, float64(g.Intn(8)))
	if g.large && g.Intn(4) == 0 {
		x *= math.Pow(10, float64(g.Intn(30)-5))
	}
	return "(" + floatLiteral(x) + ")"
}

func floatLiteral(x float64) string {
	text := strconv.FormatFloat(x, 'f', -1, 64)
	if !strings.Contains(text, ".") {
		text += ".0"
	}
	return text
}

// The texts have what is different in UTF-8 and in UTF-16, and what JavaScript treats in a way of its own.
var libraryTexts = []string{
	"", " ", "a", "b", "é", "ß", "ŉ", "İstanbul", "Σίσυφος", "😀", "👍🏽", "～", "\ue000", "日本語", "a\u0301", "ǆ", "ᾳ", "𐐨", "𐐀", "ა",
	"hello", "Hello World", "  two  spaces ", "\t tab\v\f", "\u0085x\u0085", "\ufeffx\ufeff", "\u2028y\u2029", "\u00a0nbsp\u3000", "\u180ex",
	"a,b,,c", ",", "one\ntwo\r\nthree\n", "\n", "\r\n", "\n\n", "x\ry", "aaa", "aa", "ab", "ba", "😀a😀", "a😀", "$&", "$1$$", "\\", "\"", "\x00", "\x1f\x7f", "a b",
	"12", "-7", "+3", "+3.5e2", "0x10", "1_000", " 42 ", "\u00a042\u2003", "４２", "9007199254740992", "-9007199254740992", "9223372036854775808",
	"007", "-0", "-0.0", "NaN", "Infinity", "-inf", ".5", "5.", ".", "1e3", "1e400", "-1e400", "1e-400", "1e", "e5", "1.5.2", "0.1e-5", "- 5", "--5", "1 2", "0b1", "1e+21", "123456789012345678901234567890",
	"__proto__", "constructor", "toString", "1", "10", "2", "/a//b/", "/users/ß/", "Content-Type",
}

var (
	dateFormats = []string{"YYYY-MM-DD", "YYYY-MM-DDTHH:mm:ss.SSS", "DD/MM YYYY", "HH:mm", "é YYYY 😀", "SSS", "YYY", "", "MMM", "YYYY-MM-DD HH:mm:ss"}
	dates       = []string{"2024-02-29", "2023-02-29", "2024-06-15T12:30:45.123", "-001-01-01", "é 2024 😀", "29/02 2024", "12:30", "", "12:3", "24-06-15", "2024-06-15 01:02:03", " 123", "+024-01-01"}
	jsonTexts   = []string{"null", "[1, 2.5, \"x\"]", `{"b": 1, "a": 2, "b": 3}`, `{"2": 1, "1": 2, "__proto__": 3}`, `"\ud83d\ude00 \ud800 \u0000"`, "1e400", "-0", "[1,]", "{", `{"a" 1}`, "01", "nul", "tru", `"a`,
		"\"a\nb\"", "[1 2]", "", " ", "1 2", `"\x"`, "\"\\u12\"", "[[[]]]", `{"a": {"b": [null, true, false]}}`, "\ufeff1", "'a'", "- 1", "1.", ".5", "1e5", "1E+5", "\u00a01"}
)

func (g *callGen) text() string {
	switch g.of.String() {
	case "Json.parse", "Json.Decode.decodeString":
		return jsonTexts[g.Intn(len(jsonTexts))]
	case "DateTime.parse", "DateTime.format", "DateTime.formatLocal":
		if g.Intn(2) == 0 {
			return dateFormats[g.Intn(len(dateFormats))]
		}
		return dates[g.Intn(len(dates))]
	}
	if text := libraryTexts[g.Intn(len(libraryTexts))]; g.Intn(4) > 0 {
		return text
	}
	return libraryTexts[g.Intn(len(libraryTexts))] + libraryTexts[g.Intn(len(libraryTexts))]
}

// quoted returns a text as a literal of Rex.
func quoted(s string) string {
	return `"` + strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n", "\r", "\\r", "\t", "\\t", "$", "\\$").Replace(s) + `"`
}

func (g *callGen) json(depth int) string {
	switch k := g.Intn(8); {
	case depth > 0 && k < 3:
		items := make([]string, g.Intn(4))
		for i := range items {
			items[i] = g.json(depth - 1)
		}
		return "(Json.JArr [" + strings.Join(items, ", ") + "])"
	case depth > 0 && k < 5:
		items := make([]string, g.Intn(4))
		for i := range items {
			items[i] = "(" + quoted(g.pick("a", "b", "é", "1", "10", "__proto__", "")) + ", " + g.json(depth-1) + ")"
		}
		return "(Json.JObj [" + strings.Join(items, ", ") + "])"
	case k == 5:
		return g.pick("Json.JNull", "(Json.JBool true)", "(Json.JBool false)")
	case k == 6:
		return "(Json.JStr " + quoted(libraryTexts[g.Intn(len(libraryTexts))]) + ")"
	}
	return "(Json.JNum " + g.float() + ")"
}

func (g *callGen) decoder(of types.Type, scope []parameter, depth int) string {
	simple := map[string]string{"Int": "Decode.int", "Float": "Decode.float", "String": "Decode.string", "Bool": "Decode.bool"}
	name := nameOf(of.(types.TCon).Sym)
	switch {
	case simple[name] != "" && g.Intn(3) > 0:
		return simple[name]
	case name == "List" && g.Intn(3) > 0:
		return "(Decode.list " + g.decoder(of.(types.TCon).Args[0], scope, depth+1) + ")"
	case g.Intn(3) == 0:
		return "(Decode.fail " + quoted(g.text()) + ")"
	}
	return "(Decode.succeed " + g.value(of, scope, depth+1) + ")"
}
