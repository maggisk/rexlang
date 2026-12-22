package typechecker

import (
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// TestHomeOfDerivedImpls makes sure that an impl is in the module of the type or in that of the trait,
// whichever is checked later, and that it makes no difference who asks for it first. A trait of the
// standard library can be younger than a type that it has an impl for.
func TestHomeOfDerivedImpls(t *testing.T) {
	library := map[string]string{
		"Types": "import Std:Maybe (Maybe)\n\nexport type Pair a = Pair (Maybe a) (Int, a)\n",
		"A":     "import Std:Json (encode)\nimport Std:Maybe (Just)\nimport Types (Pair)\n\nexport\na = encode (Pair (Just 1) (1, 2))\n",
		"B":     "import Std:Json (encode)\nimport Std:Maybe (Just)\nimport Std:DateTime (Weekday, Monday)\n\nexport\nb = encode (Just Monday, 1)\n\nexport\nday = Weekday:decode\n",
	}
	want := []string{
		"Decode (a, b)", "Decode Maybe a", "Decode Own", "Decode Pair a", "Decode Weekday",
		"Encode (a, b)", "Encode Maybe a", "Encode Own", "Encode Pair a", "Encode Weekday",
	}
	for _, imports := range []string{"import A (a)\nimport B (b, day)\n", "import B (b, day)\nimport A (a)\n"} {
		p, err := checkWith(library, imports+"import Types (Pair)\n\ntype Own = Own (Pair Int)\n\nread = Own:decode\n\nwrite = Own:encode\n")
		if err != nil {
			t.Fatal(err)
		}
		position := map[*symbol.Module]int{}
		for i, m := range p.Program.Modules {
			position[m.ID] = i
		}
		var got []string
		for i, m := range p.Program.Modules {
			for _, step := range m.Steps {
				if step.Impl == nil || !step.Impl.Derived || step.Impl.Trait.Module.Path == "Prelude" {
					continue
				}
				name := step.Impl.Trait.Name + " " + types.TypeToString(step.Impl.Scheme.Ty)
				got = append(got, name)
				later := position[step.Impl.Trait.Module]
				if of := step.Impl.Target.Type.Module; of != nil {
					later = max(later, position[of])
				}
				if i != later {
					t.Errorf("%s is in %s", name, m.ID.Path)
				}
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if err := core.Verify(p.Program); err != nil {
			t.Error(err)
		}
	}
}

// TestDecodingOpaqueTypes checks who can use the derived decoder of an opaque type: only its module,
// whatever way it takes to other modules.
func TestDecodingOpaqueTypes(t *testing.T) {
	const why = "Email is opaque — its derived decoder would bypass the module's smart constructors. Define `impl Decode Email` in module Email to allow decoding."
	const load = "import Std:Json.Decode (Decode, DecodeError, Decoder, decodeString, decoder, field, list, map)\nimport Std:Result (Result, isOk)\nimport Std:Map as Map\nimport Std:Maybe (Maybe)\nimport Std:Random (Rng)\nimport Email (Email, Name, Person, Marked, Own)\nimport Load (load, loadAll, Codec)\nimport Std:Json (encode)\nimport Wrap (Box, Loaded, Twice, Seen, Shown)\n\n"
	library := map[string]string{
		"Email": "import Std:Json.Decode (Decode, decoder, list, string, map)\nimport Std:Result (isOk)\n\nexport opaque type Email = Email String\n\nexport opaque type Name = Name String\n\nimpl Decode Name where\n    decoder = map Name string\n\n" +
			"export type Person = { name : Name, email : Email }\n\nexport type Marked a = Marked Int\n\nexport type Own = { mails : [Email] }\n\nimpl Decode Own where\n    decoder = map Own (list decoder)\n\n" +
			"export\nworks = isOk (Person:decode \"\")\n",
		"Wrap": `import Std:Json (Encode, JNull, encode)
import Std:Json.Decode (Decode, Decoder, decoder, list, map, run, succeed)
import Std:Result (isOk)

export trait Load a where
    fetch : Decoder a

export trait Load2 a where
    fetch2 : Decoder a

export type Box a = Box a

impl Load (Box a) where
    fetch = map Box decoder

impl Load2 (List a) where
    fetch2 = list fetch

export type Loaded a = Loaded a

impl Decode (Loaded a) where
    decoder = map Loaded fetch

export type Twice a = Twice a

impl Decode (Twice a) where
    decoder = map Twice fetch2

export type Seen a = Seen a

works : Decode a => Seen a -> Bool
works seen = isOk (run (map (\x -> [x, seen]) (map Seen decoder)) JNull)

impl Show (Seen a) where
    show s = "${works s}"

impl Eq (Seen a) where
    eq a b = works a

impl Ord (Seen a) where
    compare a b = if works a then EQ else LT

impl Encode (Seen a) where
    encode s = encode (works s)

export type Shown a = Shown [a]

text : Show a => Shown a -> String
text shown =
    match shown
        when Shown all ->
            show all

impl Decode (Shown a) where
    decoder = map (\s -> if text s == "" then s else s) (succeed (Shown []))
`,
		"Load": "import Std:Json.Decode (Decode, DecodeError, Decoder, decodeString, decoder)\nimport Std:Result (Result)\n\nexport type Codec a = { read : Decoder a }\n\n" +
			"export\nload s = decodeString decoder s\n\nexport\nloadAll : Decode a => String -> Result [a] DecodeError\nloadAll s = load s\n",
	}
	other := func(done, way string) string {
		return "Q cannot be " + done + " here, because that takes the decoder of Email: " + way + ". " + why
	}
	inside := func(ty, way string) string {
		return ty + " cannot be decoded here, because it contains Email: " + way + ". " + why
	}
	for _, tt := range []struct{ name, code, want string }{
		{"itself", "x = Email:decode \"\"", why},
		{"its decoder", "x = Email:decoder", why},
		{"by a signature", "x : Decoder Email\nx = decoder", why},
		{"in a list", "x : Decoder [Email]\nx = decoder", why},
		{"in a tuple", "x : Decoder (Int, Email)\nx = decoder", why},
		{"in a Map", "x : Decoder (Map.Map Email Int)\nx = decoder", why},
		{"in a Maybe", "x : Decoder (Maybe Email)\nx = decoder", why},
		{"in a record", "x = Person:decoder", inside("Person", "Person -> email -> Email")},
		{"in a Maybe field", "type T = { n : Int, mail : Maybe Email }\n\nx = T:decoder", inside("T", "T -> mail -> Email")},
		{"deep", "type T = { n : Int, all : [(Int, Maybe Person)] }\n\nx = T:decoder", inside("T", "T -> all -> email -> Email")},
		{"in a type that contains itself", "type T = E | N T T [T] Email\n\nx = T:decoder", inside("T", "T -> N -> Email")},
		{"passed on", "x : String -> Result Email DecodeError\nx s = load s", why},
		{"passed on to a function with a signature", "x : String -> Result [Email] DecodeError\nx s = loadAll s", why},
		{"in an impl", "type T = T Email\n\nimpl Decode T where\n    decoder = field \"x\" (map T decoder)\n\nx = T:decoder", why},
		{"as a type argument that the values have", "type Crate a = Crate a\n\nx : Decoder (Crate Email)\nx = decoder", why},

		// Q is derived, and a written impl in it needs the decoder of what it is for
		{"through another trait", "type Q = { mail : Loaded (Box Email) }\n\nx = Q:decoder", inside("Q", "Q -> mail -> Email")},
		{"through another trait, at a use", "x : Decoder (Loaded (Box Email))\nx = decoder", why},
		{"through two other traits", "type Q = { mail : Twice [Box Email] }\n\nx = Q:decoder", inside("Q", "Q -> mail -> Email")},
		{"through a derived impl of another trait", "type R = { mail : Seen Email }\n\ntype Q = { text : Shown R }\n\nx = Q:decoder", inside("Q", "Q -> text -> mail -> Email")},
		{"to a type that contains it", "type Q = { all : Loaded (Box Person) }\n\nx = Q:decoder", inside("Q", "Q -> all -> email -> Email")},
		{"by showing", "type Q = Q (Seen Email)\n\nx q = show (Q q)", other("shown", "Q -> Q -> Email")},
		{"by showing, in a list", "type Q = Q (Seen Email)\n\nx q = \"${[Q q]}\"", other("shown", "Q -> Q -> Email")},
		{"by comparing", "type Q = Q (Seen Email)\n\nx q = Q q == Q q", other("compared", "Q -> Q -> Email")},
		{"by sorting", "type Q = Q (Seen Email)\n\nx q = Q q < Q q", other("compared", "Q -> Q -> Email")},
		{"by encoding", "type R = R (Seen Email)\n\ntype Q = { r : Maybe R }\n\nx q = encode (Q { r = q })", other("encoded", "Q -> r -> R -> Email")},

		{"of the standard library", "x = Rng:decode", "Rng is opaque — its derived decoder would bypass the module's smart constructors. Std:Random has no impl of Decode for it, so decode something else"},

		{"for every type", "x : Decode a => String -> Result a DecodeError\nx s = load s", ""},
		{"one with an impl", "x = Name:decode \"\"", ""},
		{"a type with an impl that contains it", "x = Own:decode \"\"", ""},
		{"and one that contains that", "type T = { a : Own, b : [Name] }\n\nx = T:decode \"\"", ""},
		{"a type argument that no value has", "x : Decoder (Marked Email)\nx = decoder", ""},
		{"another trait that needs no decoder", "type Q = { mail : Shown (Shown Email) }\n\nx = Q:decoder", ""},
		{"a written impl that asks for it itself", "x : Decoder (Loaded (Box Name))\nx = decoder", ""},
		{"other traits of what contains it", "type T = T Email [Person] (Loaded (Box Email))\n\nx a b c = (show (T a b c), T a b c == T a b c)", ""},
		{"encoding", "type T = T Email\n\nx = T:encode", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := checkWith(library, load+tt.code+"\n")
			switch {
			case tt.want == "" && err != nil:
				t.Error(err)
			case tt.want == "":
				if err := core.Verify(p.Program); err != nil {
					t.Error(err)
				}
			case err == nil:
				t.Error("accepted")
			case diag.Of(err).Msg != tt.want:
				t.Errorf("got  %s\nwant %s", diag.Of(err).Msg, tt.want)
			}
		})
	}
}

// TestMethodsThatNeedThemselves checks that a method without parameters which would never be complete is an
// error, and that one that uses itself in a function is none.
func TestMethodsThatNeedThemselves(t *testing.T) {
	const waits = "type Wait a = Wait [a]\n\nimpl Decode (Wait a) where\n    decoder = Decoder (\\json -> run (map Wait (list decoder)) json)"
	const other = "trait Own a where\n    own : a -> String\n\ntrait Other a where\n    other : a -> String\n    value : Maybe a\n\n"
	const start = "import Std:Json.Decode (Decode, Decoder, andThen, decoder, field, list, map, map2, optionalField, run, succeed)\nimport Std:Json (JNull)\nimport Std:Maybe (Maybe)\nimport Std:Result (Ok)\n\ntype T = T [T]\n\n"
	for _, tt := range []struct {
		name, code string
		ends       bool
	}{
		{"directly", "impl Decode T where\n    decoder = decoder", false},
		{"in a list", "impl Decode T where\n    decoder = map T (list decoder)", false},
		{"through the impl for lists", "impl Decode T where\n    decoder = map T decoder", false},
		{"in circles", "type U = U Int [T]\n\nimpl Decode T where\n    decoder = map (\\u -> T []) U:decoder\n\nimpl Decode U where\n    decoder = map2 U (field \"n\" decoder) (field \"t\" (list decoder))", false},
		{"in a function", "impl Decode T where\n    decoder = succeed () |> andThen (\\_ -> map T (list decoder))", true},
		{"in the function of a decoder", "impl Decode T where\n    decoder = Decoder (\\json -> run (map T (list decoder)) json)", true},
		{"through a derived one", "type U = U Int [T]\n\nimpl Decode T where\n    decoder = map (\\u -> T []) U:decoder", true},
		{"through a derived one that is in the value", "type U = U Int (Maybe U)\n\nimpl Decode U where\n    decoder = map2 U (field \"n\" decoder) (field \"next\" decoder)", true},
		{"through a derived one with an argument", "type U a = U a | V\n\ntype V = W (U V)\n\nimpl Decode V where\n    decoder = map W decoder", true},
		{"through an own impl that waits", waits + "\n\nimpl Decode T where\n    decoder = map (\\w -> T []) decoderOfWait\n\ndecoderOfWait : Decoder (Wait T)\ndecoderOfWait = succeed (Wait [])", true},
		{"in an own impl that waits", waits + "\n\ntype U = U (Wait U)\n\nimpl Decode U where\n    decoder = map U decoder", true},
		{"in an own impl that does not wait", "type Box a = Box a\n\nimpl Decode (Box a) where\n    decoder = map Box decoder\n\ntype U = U (Box U)\n\nimpl Decode U where\n    decoder = map U decoder", false},
		{"two impls away", "type Box a = Box a\n\nimpl Decode (Box a) where\n    decoder = map Box decoder\n\ntype U = U (Box [Box U])\n\nimpl Decode U where\n    decoder = map U decoder", false},
		{"behind an impl that waits", waits + "\n\ntype U = U [Wait [U]]\n\nimpl Decode U where\n    decoder = map U decoder", true},
		{"through a constant for each use", "listOf : Decode a => Decoder [a]\nlistOf = list decoder\n\nimpl Decode T where\n    decoder = map T listOf", false},
		{"in one branch", "impl Decode T where\n    decoder =\n        if 1 > 2 then\n            map T (list decoder)\n        else\n            succeed (T [])", true},
		{"in both branches", "impl Decode T where\n    decoder =\n        if 1 > 2 then\n            map T (list decoder)\n        else\n            decoder", false},
		{"in both branches, through the same impl", "type Box a = Box a\n\nimpl Decode (Box a) where\n    decoder = map Box decoder\n\ntype U = U (Box U)\n\nimpl Decode U where\n    decoder =\n        if 1 > 2 then\n            map U decoder\n        else\n            map (\\b -> U b) decoder", false},
		{"in a condition", "impl Decode T where\n    decoder =\n        if run decoder JNull == Ok (T []) then\n            succeed (T [])\n        else\n            succeed (T [])", false},
		{"after and", "impl Decode T where\n    decoder =\n        if 1 > 2 && run decoder JNull == Ok (T []) then\n            succeed (T [])\n        else\n            succeed (T [])", true},
		{"a function that lacks arguments", other + "wrap f t = \"\"\n\nimpl Own T where\n    own = wrap own", true},
		{"a function that gets a value of itself", other + "pick m = m\n\nwrap f t = \"\"\n\nimpl Other T where\n    other = wrap T:other\n    value = pick value", false},
		{"functions of two impls", other + "type U = U\n\nwrap f t = \"\"\n\nimpl Own T where\n    own = wrap U:own\n\nimpl Own U where\n    own = wrap T:own", true},
		{"a function that is worked out", other + "impl Own T where\n    own =\n        let f = own\n        in f", false},
		{"itself", other + "impl Own T where\n    own = own", true},
		{"a function that has all arguments", other + "wrap f = f\n\nimpl Own T where\n    own = wrap own", false},
		{"a function that lacks arguments, but gets a value", other + "keep v t = \"\"\n\nnone f = T:value\n\nimpl Other T where\n    other = keep T:value\n    value = none T:other", false},
		{"evidence that grows", "type Nest a = End | Nest a (Nest [a])\n\nimpl Decode (Nest a) where\n    decoder = map2 Nest decoder decoder", false},
		{"the decoder of something else", "type U = U Int\n\nimpl Decode T where\n    decoder = map (\\u -> T []) (field \"u\" U:decoder)", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := checkWith(nil, start+tt.code+"\n")
			if tt.ends && err != nil {
				t.Error(err)
			}
			if !tt.ends && (err == nil || !strings.Contains(diag.Of(err).Msg, "takes no argument, so it is worked out where it is used, and that needs it again, so it would never end")) {
				t.Errorf("got %v", err)
			}
		})
	}
}

// TestAdviceForConstantsWithDecoders follows the advice for a constant that needs itself through a decoder.
func TestAdviceForConstantsWithDecoders(t *testing.T) {
	const parameter = ". Give it a parameter: helper _ = ..., and write helper () where you use it"
	const later = ". That alone would never end. For what is inside of the value, write succeed () |> andThen (\\_ -> decoder), which looks for the decoder when there is something to decode"
	program := func(ty, name, part, use string) string {
		return "import Std:Json.Decode (Decode, andThen, decoder, field, list, map, succeed)\nimport Std:Maybe (Maybe)\n\ntype F = F (" + ty + ")\n\n" +
			name + " = map F (field \"x\" (" + part + "))\n\nimpl Decode F where\n    decoder = " + use + "\n"
	}
	for _, tt := range []struct{ ty, part, advice, follow string }{
		{"List F", "list decoder", parameter + later, "list (succeed () |> andThen (\\_ -> decoder))"},
		{"Maybe F", "decoder", parameter, "decoder"}, // a derived one looks for it later
	} {
		_, err := checkWith(nil, program(tt.ty, "helper", tt.part, "helper"))
		if err == nil || !strings.HasSuffix(diag.Of(err).Msg, "not even inside a function or an impl"+tt.advice) {
			t.Errorf("%s: %v", tt.ty, err)
		}
		if _, err := checkWith(nil, program(tt.ty, "helper _", tt.follow, "helper ()")); err != nil {
			t.Errorf("%s, with the advice: %v", tt.ty, err)
		}
	}
}
