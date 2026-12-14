package codegen

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestJSRuntime checks that the runtime is in a form that runtimeFor can take apart: every name that something in it
// mentions is defined, and once.
func TestJSRuntime(t *testing.T) {
	var defined []string
	for _, d := range jsRuntime {
		if d.name == "" {
			t.Errorf("this does not say what it defines:\n%s", d.text)
		}
		if slices.Contains(defined, d.name) {
			t.Errorf("%s is defined twice", d.name)
		}
		defined = append(defined, d.name)
	}
	for _, d := range jsRuntime {
		for _, name := range d.mentions {
			if !slices.Contains(defined, name) && name != "$tag" && name != "$gen" {
				t.Errorf("%s mentions %s, which is not defined", d.name, name)
			}
		}
	}
	if code := regexp.MustCompile(`"[^"\n]*//[^"\n]*"`).FindString(jsCore + jsActors); code != "" {
		t.Errorf("%s would be taken for a comment", code)
	}
	builtins := map[string]string{}
	for s, name := range jsBuiltins {
		builtins[s.Name] = name
	}
	for _, names := range []map[string]string{builtins, jsStdlib["Process"], jsStdlib["Js"], jsStdlib["IO"], jsStdlib["Result"]} {
		for external, name := range names {
			if strings.HasPrefix(name, "$") && !slices.Contains(defined, name) {
				t.Errorf("%s should be %s, which is not defined", external, name)
			}
		}
	}
}

// TestRuntimeFor checks that a program gets what it needs of the runtime, and no more.
func TestRuntimeFor(t *testing.T) {
	for code, want := range map[string]string{
		"Main$div(1, 2)":           "",
		"$not(x)":                  "$not",
		"f($mod(a, b)) + Main$not": "$failure $fail $mod",
		"$intNum.add(1, 2)":        "$failure $fail $div $intNum",
	} {
		var got []string
		for _, m := range regexp.MustCompile(`(?m)^(?:function|const|let) (\$\w+)`).FindAllStringSubmatch(runtimeFor(code), -1) {
			got = append(got, m[1])
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: got %s, want %s", code, got, want)
		}
	}
}
