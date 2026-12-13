package codegen

import (
	"strings"
	"testing"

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
		if got := companionName(tt.symbol); got != tt.companion {
			t.Errorf("companion file: %s, want %s", got, tt.companion)
		}
		if got := jsDefinitionName(tt.symbol); got != tt.jsName {
			t.Errorf("JavaScript: %s, want %s", got, tt.jsName)
		}
	}
	for _, tt := range []struct {
		public     bool
		goName, js string
	}{
		{true, "Rex_Msg", "Msg"},
		{false, "Rex_my_app__Pages__Home__Msg", "my-app:Pages.Home.Msg"},
	} {
		d := ir.DType{Sym: value(app, "Msg"), Public: tt.public}
		if got := goTypeName(d); got != tt.goName {
			t.Errorf("type: %s, want %s", got, tt.goName)
		}
		if got := jsTypeTag(d); got != tt.js {
			t.Errorf("$type: %s, want %s", got, tt.js)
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
		got := n.local(symbol.NewLocal(name, 0))
		if got != "_" && seen[got] {
			t.Errorf("two variables are called %s", got)
		}
		if got == "type" || len(got) > 4 && (got[:4] == "rex_" || got[:5] == "impl_") {
			t.Errorf("%s is called %s", name, got)
		}
		seen[got] = true
	}
	s := symbol.NewLocal("y", 0)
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
	got := GenerateJSTypes("Html", []ir.DType{{Sym: record, Record: record, Fields: []string{"class", "id"}}})
	if want := "export function Attr(class_, id) {\n    return { class: class_, id };\n}\n"; !strings.Contains(got, want) {
		t.Errorf("got %s", got)
	}
}

// A package can have a - in its name, but not a package of Go.
func TestGoPackageOfCompanionFiles(t *testing.T) {
	types := []ir.DType{{Sym: &symbol.Symbol{Name: "T", Module: &symbol.Module{Path: "A"}}, Public: true}}
	for _, text := range []string{GenerateLibRuntime("lib-a"), GenerateLibTypes("lib-a", types)} {
		if !strings.HasPrefix(text, "package lib_a\n") {
			t.Errorf("starts with %.20q", text)
		}
	}
}
