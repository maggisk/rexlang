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
		if len(d.names) != 1 {
			t.Errorf("this defines %v:\n%s", d.names, d.text)
		}
		if slices.Contains(defined, d.names[0]) {
			t.Errorf("%s is defined twice", d.names[0])
		}
		defined = append(defined, d.names...)
	}
	for _, d := range jsRuntime {
		for _, name := range d.mentions {
			if !slices.Contains(defined, name) && name != "$tag" && name != "$gen" {
				t.Errorf("%s mentions %s, which is not defined", d.names[0], name)
			}
		}
	}
	if code := regexp.MustCompile(`"[^"\n]*//[^"\n]*"`).FindString(jsCore + jsActors); code != "" {
		t.Errorf("%s would be taken for a comment", code)
	}
	for _, names := range []map[string]string{jsBuiltins2(), jsStdlib["Process"], jsStdlib["Js"], jsStdlib["IO"], jsStdlib["Result"]} {
		for external, name := range names {
			if strings.HasPrefix(name, "$") && !slices.Contains(defined, name) {
				t.Errorf("%s should be %s, which is not defined", external, name)
			}
		}
	}
}

func jsBuiltins2() map[string]string {
	names := map[string]string{}
	for s, name := range jsBuiltins {
		names[s.Name] = name
	}
	return names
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
