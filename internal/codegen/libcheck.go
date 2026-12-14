// Package codegen — library check support.
//
// GenerateLibRuntime and GenerateLibTypes produce Go source files that let
// library companions compile during development (before being absorbed into
// an app build). See docs/go-ffi-library-dev.md for the full design.
package codegen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/ir"
)

// GenerateLibRuntime returns the content of rex_runtime.go — what companion code may
// reference that the library does not declare. Package name comes from rex.toml [package] name,
// and modules are those of the library. known are the types that all companion files know: those
// of the Prelude, and of Std:Maybe and Std:Result if the library uses them.
func GenerateLibRuntime(pkgName string, modules []*core.Module, known []ir.DType) string {
	text := fmt.Sprintf(`package %s

type RexList struct {
	Head any
	Tail *RexList
}

// rex__apply applies a function of Rex to one argument.
func rex__apply(f any, arg any) any { return f.(func(any) any)(arg) }

// rex_fail returns what a function panics with that fails like error does in Rex: panic(rex_fail("no such row")).
func rex_fail(msg string) error { return rexFailure(msg) }

type rexFailure string

func (f rexFailure) Error() string { return string(f) }

`, identifier(pkgName))
	text += newGoTypes(known, newNamer().goTypeNames(known)).emit(known)
	sizes := tupleSizes(modules)
	sizes[2], sizes[3], sizes[4] = true, true, true // the runtime always has these
	for _, size := range slices.Sorted(maps.Keys(sizes)) {
		text += fmt.Sprintf("type Tuple%d struct{ %s any }\n", size, strings.Join(tupleFields(size), ", "))
	}
	return text
}

// GenerateLibTypes returns the contents of a <Module>.types.go file for each
// module of a library, given its types, or "" for one without any. They have the names and the
// form that companion files find in a program. known is as in GenerateLibRuntime.
//
// Only a module with a companion file needs its file. The types of others are not made for companion
// files: their fields have the types that the compiler likes best. These can be in another Go package,
// because each directory of the library is one.
func GenerateLibTypes(pkgName string, modules [][]ir.DType, known []ir.DType) ([]string, error) {
	all := append(slices.Concat(modules...), known...)
	if err := checkPublicTypes(all); err != nil {
		return nil, err
	}
	form := newGoTypes(all, newNamer().goTypeNames(all))
	files := make([]string, len(modules))
	for i, types := range modules {
		if len(types) > 0 {
			files[i] = fmt.Sprintf("package %s\n\n", identifier(pkgName)) + form.emit(types)
		}
	}
	return files, nil
}

// IsLibTypes reports whether a file is one that GenerateLibTypes made, now or in an earlier version. It is
// if there is nothing else in it than types and numbers that are called Rex_..., the methods that say which
// constructor a type is for, and no comment.
func IsLibTypes(text string) bool {
	file, err := parser.ParseFile(token.NewFileSet(), "", text, parser.ParseComments)
	if err != nil || len(file.Comments) > 0 || len(file.Decls) == 0 {
		return false
	}
	isOurs := func(name *ast.Ident) bool { return strings.HasPrefix(name.Name, "Rex_") }
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil || !strings.HasPrefix(d.Name.Name, "tagRex_") {
				return false
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					if !isOurs(s.Name) {
						return false
					}
				case *ast.ValueSpec:
					if d.Tok != token.CONST || slices.ContainsFunc(s.Names, func(n *ast.Ident) bool { return !isOurs(n) }) {
						return false
					}
				default: // an import
					return false
				}
			}
		}
	}
	return true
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
    return { $tag: "Just", _0: val };
}

export const nothing = { $tag: "Nothing" };

// -- Result --

export function ok(val) {
    return { $tag: "Ok", _0: val };
}

export function err(msg) {
    return { $tag: "Err", _0: msg };
}

// -- Tuples --

export function tuple2(a, b) { return [a, b]; }
export function tuple3(a, b, c) { return [a, b, c]; }

// -- Unit --

// () is undefined, so a function that returns nothing returns ().
export const unit = undefined;

// -- Failures --

// fail stops what is running, like error in Rex.
export function fail(message) {
    throw Object.assign(new Error("error: " + message), { isRexFailure: true });
}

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
		for _, ctor := range t.Ctors {
			name := ctor.Sym.Name
			if ctor.Args == 0 {
				fmt.Fprintf(&b, "export const %s = { $tag: %q };\n", name, name)
				continue
			}
			params := make([]string, ctor.Args)
			fields := make([]string, ctor.Args)
			for i := range ctor.Args {
				params[i] = fmt.Sprintf("a%d", i)
				fields[i] = fmt.Sprintf("_%d: a%d", i, i)
			}
			fmt.Fprintf(&b, "export function %s(%s) {\n    return { $tag: %q, %s };\n}\n",
				name, strings.Join(params, ", "), name, strings.Join(fields, ", "))
		}
		b.WriteString("\n")
	}
	for _, t := range types {
		if t.Record == nil {
			continue
		}
		params, fields := make([]string, len(t.Fields)), make([]string, len(t.Fields))
		for i, name := range t.Fields {
			params[i], fields[i] = name, name
			if jsReserved[name] { // a field can be called class, a parameter cannot
				for params[i] == name || slices.Contains(t.Fields, params[i]) {
					params[i] += "_"
				}
				fields[i] = name + ": " + params[i]
			}
		}
		fmt.Fprintf(&b, "// record %s\n", t.Sym.Name)
		fmt.Fprintf(&b, "export function %s(%s) {\n    return { %s };\n}\n\n", t.Sym.Name, strings.Join(params, ", "), strings.Join(fields, ", "))
	}
	return b.String()
}

// jsReserved holds the words that cannot be the name of a parameter.
var jsReserved = map[string]bool{
	"arguments": true, "await": true, "break": true, "case": true, "catch": true, "class": true, "const": true,
	"continue": true, "debugger": true, "default": true, "delete": true, "do": true, "else": true, "enum": true,
	"eval": true, "export": true, "extends": true, "false": true, "finally": true, "for": true, "function": true,
	"if": true, "implements": true, "import": true, "in": true, "instanceof": true, "interface": true, "let": true,
	"new": true, "null": true, "package": true, "private": true, "protected": true, "public": true, "return": true,
	"static": true, "super": true, "switch": true, "this": true, "throw": true, "true": true, "try": true,
	"typeof": true, "var": true, "void": true, "while": true, "with": true, "yield": true,
}
