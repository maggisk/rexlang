package conformance

import (
	"fmt"
	"hash/fnv"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	compiler "github.com/maggisk/rexlang/internal/compile"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// TestLibraryOnBothTargets calls every export of the standard library with random arguments on both targets, and compares what
// they return. The arguments are ordinary ones, empty ones, negative ones, very large ones and texts that are not ASCII. They
// are made from the types of the exports, so a new export is called without a change here. If one has a type that this does
// not know, the test says so. And those of one call have to do with each other, since split or lookup say little about a text or a key that is
// not there. The test also says so if nearly all calls of an export gave the same. A new export does not change the calls of the others.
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
	var lock sync.Mutex
	results := map[string]map[string]int{} // how often the calls of each export gave what
	compare := func(t *testing.T, exports []libraryExport, seed, more int) {
		calls, output := compareLibrary(t, exports, seed, more)
		lock.Lock()
		defer lock.Unlock()
		for i, c := range calls {
			if results[c.of.String()] == nil {
				results[c.of.String()] = map[string]int{}
			}
			results[c.of.String()][output[i]]++
		}
	}
	t.Run("seeds", func(t *testing.T) {
		for seed := first; seed < last; seed++ {
			t.Run(fmt.Sprint(seed), func(t *testing.T) {
				t.Parallel()
				compare(t, exports, seed, 0)
			})
		}
	})

	// A call that looks for something that is not there compares next to nothing. So a tenth of the calls at least has to give something else than
	// the rest
	mostOf := func(e libraryExport) (most, all int, result string) {
		for text, n := range results[e.String()] {
			if all += n; n > most {
				most, result = n, text
			}
		}
		return most, all, result
	}
	var inDoubt []libraryExport
	for _, e := range exports {
		most, all, _ := mostOf(e)
		why, isException := alwaysTheSame[e.String()]
		switch {
		case byHand[e.String()] != nil:
		case isException && most < all:
			t.Errorf("not all calls of %s gave the same, although alwaysTheSame says so: %s", e, why)
		case !isException && most*10 > all*9:
			inDoubt = append(inDoubt, e)
		}
	}
	if len(inDoubt) == 0 {
		return
	}
	// With as few calls as these, that can be chance: nobody has to look at 19 of 20 for a function that gives the same in 8 of 10. 500 more calls decide it
	t.Run("in doubt", func(t *testing.T) { compare(t, inDoubt, last, 500) })
	for _, e := range inDoubt {
		if most, all, result := mostOf(e); most*10 > all*9 {
			t.Errorf("%d of %d calls of %s gave the same, so they compare next to nothing: %s\nTeach callGen to make arguments that have to do with each other", most, all, e, result)
		}
	}
}

// alwaysTheSame has the exports that can only give one result, and why that is so.
var alwaysTheSame = map[string]string{
	"Json.encodeNull": "a constant",
	"Map.empty":       "a constant",
	"Set.empty":       "a constant",
	"Math.pi":         "a constant",
	"Math.e":          "a constant",
}

// libraryExport is a value that a module of the standard library exports.
type libraryExport struct {
	module, name string
	scheme       types.Scheme
	isExternal   bool // each target has a version of its own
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
	// These need a server, see http_client_test.go. Without one, both targets have to say that there is none
	"Http.Client.fetch":    {`show (Client.fetch (Client.withBody "é" (Client.request "head" "/")))`, `show (Client.fetch (Client.withTimeout (-1) (Client.request "GET" "/")))`},
	"Http.Client.getJson":  {`show (Client.getJson "ß" |> Result.map (\n -> n + 1) |> Result.mapErr (\e -> e == Client.TimedOut))`},
	"Http.Client.postJson": {`show (Client.postJson "http://" [1] |> Result.map (\n -> n + 1) |> Result.mapErr (\e -> e == Client.TimedOut))`},
	"Http.Client.readJson": {`show (Result.map (\n -> n + 1) (Client.readJson (Client.Response { status = 201, headers = [], body = "41" })))`,
		`show (Result.map (\n -> n + 1) (Client.readJson (Client.Response { status = 200, headers = [], body = "{\"é\": 1}" })))`},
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
	// The hosts take an angle modulo pi, and differ in its last digits then. Next to a zero or a pole these are more than the last digits of the result
	ofAngles = []string{"Math.sin", "Math.cos", "Math.tan"}
	// Ints beyond 2^53 are the number nearest to the native one
	nearest = []string{"Bitwise", "Math.round", "Math.floor", "Math.ceiling", "Math.truncate"}
	// These take large numbers, and all others get numbers with which they cannot go beyond 2^53 or take all memory
	takesLarge = []string{"Bitwise", "Math", "String.fromCharCode", "Random.rngMake", "DateTime.fromMillis", "Json.encodeNum"}
	// These get the smallest Int there is, and the first ones also the largest. With the others that would take all memory
	takesAll      = []string{"String.take", "String.drop", "String.charAt", "String.substring", "List.take", "List.drop", "List.nth", "Stream.take", "Stream.drop"}
	takesSmallest = []string{"String.padLeft", "String.padRight", "String.repeat", "List.repeat", "Parallel.pmapN"}
)

const ( // Ints
	smallest = "(Math.round (-1.0 / 0.0))"
	largest  = "(Math.round (1.0 / 0.0))"
)

func isIn(list []string, e libraryExport) bool {
	return slices.Contains(list, e.module) || slices.Contains(list, e.String())
}

// compareLibrary returns the calls that it made, and what they gave. more is how many calls each export gets in addition to the usual ones.
func compareLibrary(t *testing.T, exports []libraryExport, seed, more int) ([]libraryCall, []string) {
	g := &callGen{aliases: map[string]string{}}
	var calls []libraryCall
	for _, e := range exports {
		g.Rand = randomFor(e, seed)
		if hand, ok := byHand[e.String()]; ok {
			for _, code := range hand {
				calls = append(calls, libraryCall{e, code})
			}
			continue
		}
		count := 10
		if e.isExternal {
			count = 40
		}
		for range count + more {
			code, err := g.call(e)
			if err != nil {
				t.Fatalf("%s: %v. Teach callGen how to make a value of this type, or write a call by hand", e, err)
			}
			calls = append(calls, libraryCall{e, code})
		}
	}
	return calls, g.compare(t, calls, fmt.Sprintf("library%d.rex", seed), "println text")
}

// randomFor returns the random numbers for the calls of an export. They depend on nothing but its name and the seed.
func randomFor(e libraryExport, seed int) *rand.Rand {
	h := fnv.New64a()
	fmt.Fprintf(h, "%s %d", e, seed)
	return rand.New(rand.NewSource(int64(h.Sum64())))
}

// libraryCall is an expression for the text of what an export returns.
type libraryCall struct {
	of   libraryExport
	code string
}

// compare runs calls on both targets and compares the results. show prints the text of each. It returns what they gave natively.
func (g *callGen) compare(t *testing.T, calls []libraryCall, file, show string) []string {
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

	if keep := os.Getenv("REX_KEEP"); keep != "" {
		writeFile(t, filepath.Join(keep, file), b.String())
	}
	outputs, errors := runCalls(t, b.String(), len(calls))
	// Other tests run at the same time, so a call can also be slow because the computer is busy
	for try := 0; try < 3 && anySlow(outputs); try++ {
		again, _ := runCalls(t, b.String(), len(calls))
		for i := range outputs {
			for k, output := range again[i] {
				if tooSlow.MatchString(outputs[i][k]) {
					outputs[i][k] = output
				}
			}
		}
	}
	wrong := map[string]int{}
	for i, c := range calls {
		a, b := outputs[0][i], outputs[1][i]
		if byHand[c.of.String()] != nil && strings.HasSuffix(a, "\nfalse\n") {
			t.Errorf("%s is false", c.code)
		}
		if tooSlow.MatchString(a) || tooSlow.MatchString(b) {
			t.Errorf("%s is too slow, also when it was measured again\nnative:  %q\nbrowser: %q", c.code, a, b)
			continue
		}
		if a == b || isIn(nearly, c.of) && sameNumbers(a, b, false) || isIn(ofAngles, c.of) && ofSameAngle(a, b) || isIn(nearest, c.of) && sameNumbers(a, b, true) || isBeyond(c.of, a, b) {
			continue
		}
		if wrong[c.of.String()]++; wrong[c.of.String()] <= 3 {
			t.Errorf("%s\nnative:  %q\nbrowser: %q", c.code, a, b)
		}
	}
	if len(wrong) == 0 && !slices.Equal(errors[0], errors[1]) {
		t.Errorf("other failures:\nnative: %s\nbrowser: %s", indent(strings.Join(errors[0], "\n")), indent(strings.Join(errors[1], "\n")))
	}
	results := make([]string, len(calls))
	for i, output := range outputs[0] {
		_, results[i], _ = strings.Cut(output, "\n") // without the number of the call
	}
	return results
}

// runCalls runs a program that makes some calls on both targets. It returns what each call printed, and the lines of all errors.
func runCalls(t *testing.T, program string, calls int) (outputs, errors [2][]string) {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "main.rex"), program)
	for i, target := range targets {
		compiled, command := compile(t, dir, target, "main.rex")
		if compiled.exit != 0 {
			t.Fatal(compiled)
		}
		r := run(t, dir, time.Minute, "env", append([]string{"TZ=America/New_York"}, command...)...)
		if r.exit != 0 || r.timedOut {
			t.Fatalf("%s: %s", target, r)
		}
		outputs[i] = strings.Split(r.stdout, "@@")[1:]
		errors[i] = strings.Split(r.stderr, "\n")
		if len(outputs[i]) != calls {
			t.Fatalf("%s: %d results for %d calls", target, len(outputs[i]), calls)
		}
	}
	return outputs, errors
}

// tooSlow matches the output of a call that took too long. TestLongInputs prints that.
var tooSlow = regexp.MustCompile(` after \d+ ms\n$`)

func anySlow(outputs [2][]string) bool {
	return slices.ContainsFunc(append(slices.Clip(outputs[0]), outputs[1]...), tooSlow.MatchString)
}

// isBeyond reports whether parseInt has found an Int that JavaScript does not have.
func isBeyond(of libraryExport, native, browser string) bool {
	_, native, _ = strings.Cut(native, "\n")
	digits, isInt := strings.CutPrefix(strings.TrimSpace(native), "Just ")
	n, err := strconv.ParseInt(digits, 10, 64)
	return of.String() == "String.parseInt" && isInt && err == nil && (n > 1<<53 || n < -1<<53) && strings.HasSuffix(browser, "\nNothing\n")
}

// sameNumbers compares the last lines of two results as numbers. With integers, the first one is an Int, and the other one the
// nearest number that JavaScript has. Otherwise they can differ in the last digits.
func sameNumbers(native, browser string, integers bool) bool {
	a, errA := strconv.ParseFloat(lastLine(native), 64)
	b, errB := strconv.ParseFloat(lastLine(browser), 64)
	if errA != nil || errB != nil {
		return false
	}
	if integers {
		n, err := strconv.ParseInt(lastLine(native), 10, 64)
		return err == nil && float64(n) == b
	}
	return a == b || math.Abs(a-b) <= 1e-13*max(math.Abs(a), math.Abs(b)) || max(math.Abs(a), math.Abs(b)) < 1e-15
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	return lines[len(lines)-1]
}

// ofSameAngle reports whether two results of sin, cos or tan are those of two angles that differ by at most 1e-15, however large the angle is. tan changes
// by 1 + tan^2 times as much as the angle, and the others by less than that.
func ofSameAngle(native, browser string) bool {
	a, errA := strconv.ParseFloat(lastLine(native), 64)
	b, errB := strconv.ParseFloat(lastLine(browser), 64)
	return errA == nil && errB == nil && math.Abs(a-b) <= 1e-15*(1+a*a)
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
					list = append(list, libraryExport{module, e.name, r.Types.Program.SchemeOf(s), s.Kind == symbol.External})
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

	// What the call that is being made has already, so that its arguments have to do with each other: one text is a part of another, and a key
	// is in a Map
	texts   []string
	scalars map[string][]string // expressions by their type: Int, Float and String
}

// call returns an expression for the text of what an export returns for random arguments.
func (g *callGen) call(e libraryExport) (code string, err error) {
	defer func() {
		if problem, ok := recover().(error); ok {
			err = problem
		}
	}()
	g.of, g.large = e, isIn(takesLarge, e)
	g.texts, g.scalars = nil, map[string][]string{}
	args := make([]types.Type, len(e.scheme.Params))
	for i, p := range e.scheme.Params {
		choices := []types.Type{types.TInt, types.TString, types.TFloat, types.TBool, types.TTuple([]types.Type{types.TInt, types.TString}), types.TList(types.TInt), types.TList(types.TString)}
		for _, c := range e.scheme.Constraints {
			if c.Param == p && c.Trait == symbol.Num {
				choices = []types.Type{types.TInt, types.TFloat}
			}
			if c.Param == p && c.Trait.Name == "Encode" {
				choices = append(choices, types.TList(types.TFloat), types.TTuple([]types.Type{types.TString, types.TList(types.TTuple([]types.Type{types.TBool, types.TFloat})), types.TUnit}))
			}
		}
		args[i] = choices[g.Intn(len(choices))]
	}
	ty := types.Substitute(e.scheme.Ty, e.scheme.Params, args)
	code = aliasOf(e.module) + "." + e.name
	if fits := g.thatFits(e, ty); fits != "" {
		return g.show(code+fits, resultOf(ty)), nil
	}
	general := e.scheme.Ty
	for {
		arg, result, ok := types.SplitFun(ty)
		if !ok {
			return g.show(code, ty), nil
		}
		declared, rest, _ := types.SplitFun(general)
		general = rest
		number, _ := declared.(types.TCon) // and no type parameter that stands for one here
		isInt := number.Sym == symbol.Int
		switch {
		case isInt && g.Intn(8) == 0 && (isIn(takesAll, e) || isIn(takesSmallest, e)):
			code += " " + smallest
		case isInt && g.Intn(8) == 0 && isIn(takesAll, e):
			code += " " + largest
		default:
			code += " " + g.value(arg, nil, 0)
		}
		ty = result
	}
}

func resultOf(ty types.Type) types.Type {
	for _, result, ok := types.SplitFun(ty); ok; _, result, ok = types.SplitFun(ty) {
		ty = result
	}
	return ty
}

// thatFits returns the arguments of functions that only accept certain texts, in most cases ones that they do accept. Otherwise it returns "".
func (g *callGen) thatFits(e libraryExport, ty types.Type) string {
	if g.Intn(4) == 0 {
		return ""
	}
	switch e.String() {
	case "Json.Decode.decodeString":
		decoder, doc := g.decoderAndDocument(resultOf(ty).(types.TCon).Args[0])
		return " " + decoder + " " + quoted(g.mistake(doc))
	case "DateTime.parse":
		format := dateFormats[g.Intn(len(dateFormats))]
		return " " + quoted(format) + " " + quoted(g.mistake(g.date(format)))
	case "String.parseInt", "String.parseFloat":
		digits := func() string { return strconv.Itoa(g.Intn(1 << g.Intn(40))) }
		number := g.pick("", "", "+", "-") + digits()
		if e.name == "parseFloat" {
			number += g.pick("", ".", "."+digits()) + g.pick("", "", "e", "E-", "e+") // without a number after the e it is none
			if last := number[len(number)-1]; last != '.' && (last < '0' || last > '9') {
				number += strconv.Itoa(g.Intn(330))
			}
		}
		return " " + quoted(g.mistake(g.pick("", "", " ", "\n", "\u2003")+number+g.pick("", "", "\t", "\u00a0")))
	case "String.substring":
		start := g.Intn(5) - 1
		end := fmt.Sprintf("(%d)", start+g.Intn(7))
		if g.Intn(6) == 0 {
			end = g.pick(smallest, largest)
		}
		return fmt.Sprintf(" (%d) %s %s", start, end, quoted(g.newText()+g.newText()))
	}
	return ""
}

// mistake changes one character of some texts.
func (g *callGen) mistake(text string) string {
	if runes := []rune(text); len(runes) > 0 && g.Intn(4) == 0 {
		runes[g.Intn(len(runes))] = []rune("x1 ,é")[g.Intn(5)]
		return string(runes)
	}
	return text
}

var dateToken = regexp.MustCompile("YYYY|SSS|MM|DD|HH|mm|ss")

// date returns a date in a format of Std:DateTime.
func (g *callGen) date(format string) string {
	return dateToken.ReplaceAllStringFunc(format, func(token string) string {
		limit := map[string]int{"YYYY": 10000, "SSS": 1000, "MM": 12, "DD": 28, "HH": 24, "mm": 60, "ss": 60}[token]
		if g.Intn(8) == 0 {
			limit = map[int]int{4: 10000, 3: 1000, 2: 100}[len(token)] // so that some do not exist
		}
		n := g.Intn(limit)
		if (token == "MM" || token == "DD") && n < 99 {
			n++
		}
		return fmt.Sprintf("%0*d", len(token), n)
	})
}

// decoderAndDocument returns a decoder for a type, and a JSON text that it accepts.
func (g *callGen) decoderAndDocument(ty types.Type) (decoder, doc string) {
	con := ty.(types.TCon)
	switch nameOf(con.Sym) {
	case "Int":
		decoder, doc = g.pick("Decode.int", "Int:decoder"), g.pick("5", "-12", "1e3", "0", "-0", "2.0", "9007199254740991", "9007199254740992", "9007199254740993", "-9007199254740991", "-9007199254740992")
	case "Float":
		decoder, doc = g.pick("Decode.float", "Float:decoder"), g.pick("5", "-1.25", "1e-7", "1E+21")
	case "Bool":
		decoder, doc = g.pick("Decode.bool", "Bool:decoder"), g.pick("true", "false")
	case "String":
		decoder, doc = g.pick("Decode.string", "String:decoder"), g.pick(`""`, `"é"`, `"a\nb"`, `"\ud83d\ude00"`, `"\u0041"`, `"__proto__"`)
	case "List":
		decoder, _ = g.decoderAndDocument(con.Args[0])
		items := make([]string, g.Intn(4))
		for i := range items {
			_, items[i] = g.decoderAndDocument(con.Args[0])
		}
		decoder, doc = "(Decode.list "+decoder+")", "["+strings.Join(items, ",")+"]"
	case "Tuple":
		decoder = "(Decode.decode (\\a b -> (a, b))"
		fields := []string{`"c": null`, "", ""}
		for i, key := range []string{"b", "1"} {
			part, text := g.decoderAndDocument(con.Args[i])
			decoder += fmt.Sprintf(" |> Decode.with (Decode.field %q %s)", key, part)
			fields[2-i] = fmt.Sprintf("%q:%s", key, text)
		}
		decoder, doc = decoder+")", "{"+strings.Join(fields, ",")+"}"
	default:
		panic(fmt.Errorf("there is no document for %s", nameOf(con.Sym)))
	}
	space := g.pick("", "", " ", "\n")
	return decoder, space + doc + space
}

// ---------------------------------------------------------------------------
// Long arguments
// ---------------------------------------------------------------------------

// TestLongInputs calls every export that takes a list, a Map, a Stream, a String or a number of elements with 100,000 of them. That must not use up the
// stack, and not take time with the square of the length. That would be many seconds, and now none takes more than a fifth of one.
func TestLongInputs(t *testing.T) {
	t.Parallel()
	g := &callGen{aliases: map[string]string{}, isSteady: true}
	var calls []libraryCall
	for _, e := range libraryValues(t) {
		g.Rand = randomFor(e, 1)
		if code := longByHand[e.String()]; code != "" {
			calls = append(calls, libraryCall{e, code})
			continue
		}
		if byHand[e.String()] != nil {
			continue
		}
		for i := range g.longParams(e) {
			variants := []int{g.Intn(3)}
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
			case "List", "String", "Map.Map", "Set.Set", "Stream.Stream":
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
	g.of, g.large, g.texts, g.scalars = e, false, nil, map[string][]string{}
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
	case "Set.Set":
		return g.as(ty, "Set.fromList "+list(g.element(con.Args[0])))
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
		docs := []string{g.json(2), g.json(1), g.json(3), "Json.JNull", "Json.JNum 5.0", `Json.JStr "é"`, "Json.JArr [Json.JNum 1.0, Json.JNum (-2.0)]", `Json.JArr [Json.JStr "a", Json.JStr "b"]`, "Json.JBool true"}
		// Objects with the keys that it looks for, also inside each other
		for _, value := range []string{"Json.JNum 3.0", `Json.JStr "x"`, "Json.JBool false", "Json.JArr [Json.JNum 4.0]", "Json.JNull"} {
			var fields []string
			inner := value
			for _, text := range slices.Backward(g.texts) {
				fields = append(fields, fmt.Sprintf("(%s, %s)", quoted(text), value))
				inner = fmt.Sprintf("Json.JObj [(%s, %s)]", quoted(text), inner)
			}
			if len(fields) > 0 {
				docs = append(docs, "Json.JObj ["+strings.Join(fields, ", ")+"]", inner)
			}
		}
		return fmt.Sprintf("show (List.map (\\json -> show (Decode.run (%s) json)) [%s])", g.as(ty, code), strings.Join(docs, ", "))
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
		n := g.pick("0", "0", "1", "2", "3", "5", "9")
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
	case "Int", "Float", "String":
		known := g.scalars[name]
		if len(known) > 0 && g.Intn(4) == 0 {
			return known[g.Intn(len(known))]
		}
		code := ""
		switch name {
		case "Int":
			code = g.integer()
		case "Float":
			code = g.float()
		default:
			code = quoted(g.text())
		}
		g.scalars[name] = append(known, code)
		return code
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
	case "Set.Set":
		return g.as(ty, "Set.fromList "+several(func() string { return arg(0) }))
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
	case "Client.Request":
		return fmt.Sprintf("(Client.Request { method = \"PUT\", url = %s, headers = %s, body = %s, timeout = %s })", quoted(g.text()), g.headers(), quoted(g.text()), g.integer())
	case "Client.Response":
		return g.httpResponse()
	case "Client.HttpError":
		return g.pick("Client.TimedOut", "(Client.NoAnswer "+quoted(g.text())+")", "(Client.BadBody "+quoted(g.text())+")", "(Client.BadStatus "+g.httpResponse()+")")
	default:
		panic(fmt.Errorf("there is no value for %s", name))
	}
}

// headers returns some for Std:Http.Client.
func (g *callGen) headers() string {
	return g.value(types.TList(types.TTuple([]types.Type{types.TString, types.TString})), nil, 1)
}

func (g *callGen) httpResponse() string {
	return fmt.Sprintf("(Client.Response { status = %d, headers = %s, body = %s })", 100+g.Intn(500), g.headers(), quoted(g.text()))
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
	"12", "-7", "+3", "+3.5e2", "0x10", "1_000", " 42 ", "\u00a042\u2003", "４２", "9007199254740992", "9007199254740993", "-9007199254740992", "9223372036854775807", "9223372036854775808",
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
	text := g.newText()
	if len(g.texts) > 0 && g.Intn(3) > 0 {
		text = g.related(g.texts[g.Intn(len(g.texts))], text)
	}
	g.texts = append(g.texts, text)
	return text
}

func (g *callGen) newText() string {
	text := libraryTexts[g.Intn(len(libraryTexts))]
	switch k := g.Intn(12); {
	case k < 2:
		return ""
	case k < 5:
		return text + libraryTexts[g.Intn(len(libraryTexts))]
	case k < 7: // what has a meaning for some functions of JavaScript
		return g.pick("$&", "$1$$", "$`", "$'", "a$&b", ".", "[a]", "*", "|")
	}
	return text
}

// related returns a text that has to do with an earlier one of the same call. other is any text.
func (g *callGen) related(earlier, other string) string {
	runes := []rune(earlier)
	switch g.Intn(15) {
	case 0, 1:
		return earlier
	case 2:
		return earlier + other
	case 3:
		return other + earlier
	case 4:
		return other + earlier + libraryTexts[g.Intn(len(libraryTexts))]
	case 5:
		return earlier + other + earlier
	case 6:
		return earlier + earlier
	case 7: // a piece of it
		from := g.Intn(len(runes) + 1)
		return string(runes[from : from+g.Intn(len(runes)-from+1)])
	case 8: // the start or the end
		i := g.Intn(len(runes) + 1)
		return g.pick(string(runes[:i]), string(runes[i:]))
	case 9, 10, 11: // after what counts differently in code points, UTF-16 and UTF-8
		return g.pick("😀", "a𐐨b", "👍🏽", "é\u0301") + earlier + g.pick("", other)
	}
	// the same letters in upper or lower case
	if upper := strings.ToUpper(earlier); upper != earlier {
		return upper + other
	}
	return strings.ToLower(earlier) + other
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
			key := g.pick("a", "b", "é", "1", "10", "__proto__", "")
			if len(g.texts) > 0 && g.Intn(2) == 0 { // what a decoder looks for
				key = g.texts[g.Intn(len(g.texts))]
			}
			items[i] = "(" + quoted(key) + ", " + g.json(depth-1) + ")"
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
