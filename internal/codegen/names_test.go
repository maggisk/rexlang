package codegen

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
)

func TestNames(t *testing.T) {
	module := func(pkg, path string, own bool) *symbol.Module {
		return &symbol.Module{Package: pkg, Path: path, Own: own}
	}
	std := module("Std", "Http.Server", false)
	app := module("my-app", "Pages.Home", true)
	script := module("", "two words", true)
	value := func(m *symbol.Module, name string) *symbol.Symbol {
		return &symbol.Symbol{Name: name, Kind: symbol.Value, Module: m}
	}
	for _, tt := range []struct {
		symbol                    *symbol.Symbol
		goName, companion, jsName string
	}{
		{value(std, "serve"), "rex_Std__Http__Server__serve", "Std_Http_Server_serve", "Std$Http$Server$serve"},
		{value(app, "view"), "rex_my_app__Pages__Home__view", "my_app_Pages_Home_view", "Pages$Home$view"},
		{value(script, "größe"), "rex_two_words__größe", "two_words_größe", "two_words$größe"},
		{value(module("", "01_intro", true), "x"), "rex__01_intro__x", "_01_intro_x", "_01_intro$x"},
	} {
		if got := goDefinitionName(tt.symbol); got != tt.goName {
			t.Errorf("Go: %s, want %s", got, tt.goName)
		}
		if got := CompanionName(tt.symbol); got != tt.companion {
			t.Errorf("companion file: %s, want %s", got, tt.companion)
		}
		if got := jsDefinitionName(tt.symbol); got != tt.jsName {
			t.Errorf("JavaScript: %s, want %s", got, tt.jsName)
		}
	}
	msg := ir.DType{Sym: value(app, "Msg"), Ctors: []ir.CtorDef{{Sym: value(app, "Clicked")}}}
	private, public := newNamer().privateGoNames(msg), publicGoNames(msg)
	for got, want := range map[string]string{
		private.name: "Rex_my_app__Pages__Home__Msg", private.ctors[0]: "Rex_my_app__Pages__Home__Msg__Clicked",
		public.name: "Rex_Msg", public.ctors[0]: "Rex_Msg_Clicked",
	} {
		if got != want {
			t.Errorf("type: %s, want %s", got, want)
		}
	}
	if got := jsTypeTag(msg); got != "my-app:Pages.Home.Msg" {
		t.Errorf("$type: %s", got)
	}
	msg.Public = true
	if got := jsTypeTag(msg); got != "Msg" {
		t.Errorf("$type: %s", got)
	}
}

// What the names of a type and a constructor are put together from can be read in
// two ways. Companion files fix some of those names, others give way.
func TestNamesOfConstructors(t *testing.T) {
	module := func(path string) *symbol.Module { return &symbol.Module{Path: path} }
	typ := func(m *symbol.Module, public bool, name string, ctors ...string) ir.DType {
		d := ir.DType{Sym: &symbol.Symbol{Name: name, Module: m}, Public: public}
		for _, c := range ctors {
			d.Ctors = append(d.Ctors, ir.CtorDef{Sym: &symbol.Symbol{Name: c, Module: m}})
		}
		return d
	}
	program := func(types ...ir.DType) *ir.Program {
		p := &ir.Program{}
		for _, t := range types {
			p.Decls = append(p.Decls, t)
		}
		return p
	}

	a, b := module("A"), module("B")
	prog := program(
		typ(a, false, "S", "_C", "C"), typ(a, false, "S__", "C"), typ(a, false, "S__C", "D"), typ(a, false, "S_", "C"),
		typ(b, true, "A__S", "C"), typ(b, true, "Msg", "Clicked"),
	)
	g := newGoGen(false)
	g.analyze(prog)
	seen := map[string]bool{}
	for _, t2 := range Types(prog) {
		names := g.typeNames[t2.Sym]
		for _, name := range append([]string{names.name}, names.ctors...) {
			if seen[name] {
				t.Errorf("two things are called %s", name)
			}
			seen[name] = true
		}
	}
	if !seen["Rex_A__S"] || !seen["Rex_Msg_Clicked"] {
		t.Errorf("companion files do not find their types: %v", seen)
	}

	for _, tt := range []struct {
		types    []ir.DType
		goError  string
		jsErrors bool
	}{
		{[]ir.DType{typ(a, true, "Shape", "Circle"), typ(b, true, "Shape_Circle")},
			"the constructor Circle of Shape in A and a type called Shape_Circle in B are both called Rex_Shape_Circle", false},
		{[]ir.DType{typ(a, true, "A", "B_C"), typ(a, true, "A_B", "C")},
			"the constructor B_C of A in A and the constructor C of A_B in A are both called Rex_A_B_C", false},
		{[]ir.DType{typ(a, true, "Row"), typ(b, true, "Row")}, "the modules A and B both have a type called Row", true},
		{[]ir.DType{typ(a, true, "Row", "Row"), typ(b, true, "Column", "Row")}, "", false},
		{[]ir.DType{typ(a, true, "Row"), typ(b, false, "Row")}, "", false},
	} {
		err := checkPublicTypes(tt.types, "Go")
		if tt.goError == "" && err != nil || tt.goError != "" && (err == nil || !strings.Contains(err.Error(), tt.goError)) {
			t.Errorf("Go: want %q, got %v", tt.goError, err)
		}
		if err := checkPublicTypes(tt.types, "JavaScript"); (err != nil) != tt.jsErrors {
			t.Errorf("JavaScript: %v", err)
		}
	}
}

func TestNamerKeepsNamesApart(t *testing.T) {
	n := newNamer()
	// Modules that look the same once - and _ do
	a := &symbol.Symbol{Name: "x", Module: &symbol.Module{Path: "a-b"}}
	b := &symbol.Symbol{Name: "x", Module: &symbol.Module{Path: "a_b"}}
	n.global(a, goDefinitionName(a))
	n.global(b, goDefinitionName(b))
	if n.names[a] == n.names[b] {
		t.Errorf("both are called %s", n.names[a])
	}

	n.startFunction()
	seen := map[string]bool{}
	for _, name := range []string{"x", "x", "x_2", "x_1", "type", "rex_Main__x", "impl_Show_T_show", "_", "_"} {
		got := n.local(symbol.NewLocal(name, diag.Span{}))
		if got != "_" && seen[got] {
			t.Errorf("two variables are called %s", got)
		}
		if got == "type" || len(got) > 4 && (got[:4] == "rex_" || got[:5] == "impl_") {
			t.Errorf("%s is called %s", name, got)
		}
		seen[got] = true
	}
	s := symbol.NewLocal("y", diag.Span{})
	if n.local(s) != n.local(s) {
		t.Error("the name of a variable changes")
	}
}

func TestFieldNames(t *testing.T) {
	seen := map[string]string{}
	for name, want := range map[string]string{
		"path": "Path", "x": "X", "type": "Type", "größe": "Größe", "über": "Über",
		"Path": "X0Path", "_path": "X0_path", "x0Path": "X0x0Path", "漢字": "X0漢字",
	} {
		got := goFieldName(name)
		if got != want {
			t.Errorf("%s is called %s, want %s", name, got, want)
		}
		if other, ok := seen[got]; ok {
			t.Errorf("%s and %s are both called %s", name, other, got)
		}
		seen[got] = name
	}
}

func TestJSTypesOfRecordWithReservedNames(t *testing.T) {
	record := &symbol.Symbol{Name: "Attr", Module: &symbol.Module{Path: "Html"}}
	got := GenerateJSTypes("Html", []ir.DType{{Sym: record, Record: record, Fields: []string{"class", "id", "class_", "new"}}})
	if want := "export function Attr(class__, id, class_, new_) {\n    return { class: class__, id, class_, new: new_ };\n}\n"; !strings.Contains(got, want) {
		t.Errorf("got %s", got)
	}
}

// A package can have a - in its name, but not a package of Go.
func TestGoPackageOfCompanionFiles(t *testing.T) {
	types := []ir.DType{{Sym: &symbol.Symbol{Name: "T", Module: &symbol.Module{Path: "A"}}, Public: true}}
	files, err := GenerateLibTypes("lib-a", [][]ir.DType{types})
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{GenerateLibRuntime("lib-a"), files[0]} {
		if !strings.HasPrefix(text, "package lib_a\n") {
			t.Errorf("starts with %.20q", text)
		}
	}
}
