package stdlib

import (
	"slices"
	"strings"
	"testing"
)

func TestReadFile(t *testing.T) {
	for path, want := range map[string]string{
		"List.rex":        "map",
		"Http/Server.rex": "httpServe",
		"Js.browser.rex":  "JsRef",
		"http.server.go":  "Std_Http_Server_httpServe",
		"String.mjs":      "export function",
	} {
		if text, ok := ReadFile(path); !ok || !strings.Contains(text, want) {
			t.Errorf("%s: found %v, should contain %q", path, ok, want)
		}
	}
	if _, ok := ReadFile("NonExistent.rex"); ok {
		t.Error("found a module that does not exist")
	}
}

func TestModules(t *testing.T) {
	modules := Modules()
	for _, want := range []string{"Prelude", "List", "Http.Server", "Json.Decode", "Js"} {
		if !slices.Contains(modules, want) {
			t.Errorf("%v does not contain %s", modules, want)
		}
	}
}
