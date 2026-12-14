package codegen

import (
	_ "embed"
	"regexp"
	"slices"
	"strings"
)

// This file puts the runtime of the JavaScript backend into programs. Its names start with $, and no definition of Rex
// is called like that.

//go:embed jsruntime/core.mjs
var jsCore string

//go:embed jsruntime/actors.mjs
var jsActors string

// jsDefinition is a definition of the runtime, or several in one statement.
type jsDefinition struct {
	names    []string // what it defines
	mentions []string
	text     string
}

var (
	jsComment     = regexp.MustCompile(`(?m)^ *//.*\n| +//.*$`)
	jsStatement   = regexp.MustCompile(`(?m)^[a-z]`)
	jsDefinedName = regexp.MustCompile(`^(?:function\*?|class|const|let) (\$\w+)`)
	// jsRuntimeName matches the names of the runtime, but not the ends of those of a program, as in Main$run
	jsRuntimeName = regexp.MustCompile(`(?:^|[^\w$])(\$\w+)`)
)

var jsRuntime = func() []jsDefinition {
	var list []jsDefinition
	text := jsComment.ReplaceAllString(jsCore+jsActors, "")
	starts := jsStatement.FindAllStringIndex(text, -1)
	for i, at := range starts {
		end := len(text)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		d := jsDefinition{text: strings.TrimSpace(text[at[0]:end]) + "\n"}
		for _, m := range jsDefinedName.FindAllStringSubmatch(d.text, 1) {
			d.names = append(d.names, m[1])
		}
		d.mentions = jsRuntimeNames(d.text)
		list = append(list, d)
	}
	return list
}()

// jsRuntimeNames returns the names in some code that can be ones of the runtime.
func jsRuntimeNames(code string) []string {
	var names []string
	for _, m := range jsRuntimeName.FindAllStringSubmatch(code, -1) {
		names = append(names, m[1])
	}
	return names
}

// runtimeFor returns the definitions of the runtime that some code needs.
func runtimeFor(code string) string {
	needed := map[string]bool{}
	for queue := jsRuntimeNames(code); len(queue) > 0; {
		name := queue[0]
		if queue = queue[1:]; needed[name] {
			continue
		}
		needed[name] = true
		for _, d := range jsRuntime {
			if slices.Contains(d.names, name) {
				queue = append(queue, d.mentions...)
			}
		}
	}
	var b strings.Builder
	for _, d := range jsRuntime {
		if slices.ContainsFunc(d.names, func(name string) bool { return needed[name] }) {
			b.WriteString(d.text)
		}
	}
	return b.String()
}
