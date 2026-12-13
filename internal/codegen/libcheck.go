// Package codegen — library check support.
//
// GenerateLibRuntime and GenerateLibTypes produce Go source files that let
// library companions compile during development (before being absorbed into
// an app build). See docs/go-ffi-library-dev.md for the full design.
package codegen

import (
	"fmt"
	"strings"

	"github.com/maggisk/rexlang/internal/ir"
)

// GenerateLibRuntime returns the content of rex_runtime.go — the minimal set
// of runtime types that companion code may reference. Package name comes from
// rex.toml [package] name.
func GenerateLibRuntime(pkgName string) string {
	return fmt.Sprintf(`package %s

type RexList struct {
	Head any
	Tail *RexList
}

type Tuple2 struct{ F0, F1 any }
type Tuple3 struct{ F0, F1, F2 any }
type Tuple4 struct{ F0, F1, F2, F3 any }
`, pkgName)
}

// GenerateLibTypes returns the content of a <Module>.types.go file containing
// Go type definitions for the types of a module. It returns "" if there are none.
func GenerateLibTypes(pkgName string, types []ir.DType) string {
	if len(types) == 0 {
		return ""
	}
	return fmt.Sprintf("package %s\n\n", pkgName) + emitGoTypes(types, goTypeName)
}

// GenerateJSPrelude returns the contents of rex_prelude.mjs — runtime helpers
// for JS companions (list conversion, Maybe/Result constructors, actor bridge).
func GenerateJSPrelude() string {
	return `// rex_prelude.mjs — generated, do not edit

// -- Lists --

export function listToArray(lst) {
    const arr = [];
    while (lst !== null) {
        arr.push(lst.head);
        lst = lst.tail;
    }
    return arr;
}

export function arrayToList(arr) {
    let lst = null;
    for (let i = arr.length - 1; i >= 0; i--) {
        lst = { $tag: "Cons", head: arr[i], tail: lst };
    }
    return lst;
}

export function cons(head, tail) {
    return { $tag: "Cons", head, tail };
}

export const nil = null;

// -- Maybe --

export function just(val) {
    return { $tag: "Just", $type: "Maybe", _0: val };
}

export const nothing = { $tag: "Nothing", $type: "Maybe" };

// -- Result --

export function ok(val) {
    return { $tag: "Ok", $type: "Result", _0: val };
}

export function err(msg) {
    return { $tag: "Err", $type: "Result", _0: msg };
}

// -- Tuples --

export function tuple2(a, b) { return [a, b]; }
export function tuple3(a, b, c) { return [a, b, c]; }

// -- Unit --

export const unit = null;

// -- Actor bridge --

export function send(pid, msg) {
    if (pid._resume) {
        const fn = pid._resume;
        pid._resume = null;
        fn(msg);
    } else {
        pid.ch.push(msg);
    }
}
`
}

// GenerateJSTypes returns the contents of a <Module>.types.mjs file containing
// JS constructor functions for the types of a module. It returns "" if there are
// none.
func GenerateJSTypes(moduleName string, types []ir.DType) string {
	if len(types) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "// %s.types.mjs — generated, do not edit\n\n", moduleName)
	for _, t := range types {
		if t.Record != nil {
			continue
		}
		fmt.Fprintf(&b, "// type %s\n", t.Sym.Name)
		tag := jsString(jsTypeTag(t))
		for _, ctor := range t.Ctors {
			name := ctor.Sym.Name
			if ctor.Args == 0 {
				fmt.Fprintf(&b, "export const %s = { $tag: %q, $type: %s };\n", name, name, tag)
				continue
			}
			params := make([]string, ctor.Args)
			fields := make([]string, ctor.Args)
			for i := range ctor.Args {
				params[i] = fmt.Sprintf("a%d", i)
				fields[i] = fmt.Sprintf("_%d: a%d", i, i)
			}
			fmt.Fprintf(&b, "export function %s(%s) {\n    return { $tag: %q, $type: %s, %s };\n}\n",
				name, strings.Join(params, ", "), name, tag, strings.Join(fields, ", "))
		}
		b.WriteString("\n")
	}
	for _, t := range types {
		if t.Record == nil {
			continue
		}
		fields := strings.Join(t.Fields, ", ")
		fmt.Fprintf(&b, "// record %s\n", t.Sym.Name)
		fmt.Fprintf(&b, "export function %s(%s) {\n    return { %s };\n}\n\n", t.Sym.Name, fields, fields)
	}
	return b.String()
}
