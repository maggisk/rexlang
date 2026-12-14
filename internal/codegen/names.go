package codegen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file decides what things are called in the generated code.
//
// Names have a structure that keeps the kinds apart:
//
//	                 Go                            JavaScript
//	runtime          rex_showInt, RexList, Tuple2  $showInt
//	definitions      rex_Std__List__map            Std$List$map
//	types            Rex_Pages__Home__Msg          nowhere
//	constructors     Rex_Pages__Home__Msg__Clicked only in $tag: "Clicked". One without
//	                                               arguments is the value Std$Maybe$Nothing
//	impls            rexImpl_Show_Msg_show         $impl_Show_Msg_show
//	dictionaries     rexTrait_Show,                $dict_Show_Msg
//	                 rexDict_Show_Msg
//	local variables  count_3                       count_3
//
// A local variable always ends with a number, which no keyword does, and which
// no other variable of the same function has. One that starts like something
// else in this table gets a prefix. A namer also remembers every name that it gave
// away. Should two definitions still get the same one, as those of a module A_B
// and of a module A-B, then the later one gets a number.
//
// # Companion files
//
// Files that implement externals are written by hand, so the names they see are
// fixed. In Go, the external rawOpen of the module Db in the package db is the
// function db_Db_rawOpen. A type of such a module, and of those that every
// companion file knows (the Prelude, Std:Maybe and Std:Result), is called after
// itself only: Rex_SqlValue, with constructors Rex_SqlValue_SqlText. In
// JavaScript an external is called what it is called in Rex, and types have no name.
//
// All Go files of a program are one package. So whatever the runtime, the generated code and the companion
// files of the standard library declare or import starts with rex, Rex, Std_ or Tuple, and other companion files can
// use every other name but main and those in namesOfGo. goname_test.go checks it.

// namesOfGo has the types, functions and values that Go always has and that the runtime or a program uses. If a companion file
// declares one of them, that is the one in the whole package, and the code of Rex does not work.
var namesOfGo = []string{
	"any", "bool", "byte", "error", "float64", "int", "int64", "rune", "string", "uint", "uint8", "uint16", "uintptr",
	"append", "len", "make", "panic", "recover",
	"false", "nil", "true",
}

// CheckNamesInGo requires that a companion file declares nothing that only Rex or Go can declare. Go would say something
// about code that its author has never seen, and rex check would not notice it.
func CheckNamesInGo(file, text string) error {
	places := token.NewFileSet()
	parsed, _ := parser.ParseFile(places, "", text, parser.SkipObjectResolution)
	if parsed == nil {
		return nil // go build says what is wrong
	}
	for _, name := range GoDeclarations(parsed) {
		line := places.Position(name.Pos()).Line
		switch {
		case name.Name == "main":
			return fmt.Errorf("%s, line %d: a companion file cannot declare main. All Go files of a program are one package, and Rex writes the main function. Call it something else", file, line)
		case slices.Contains(namesOfGo, name.Name):
			return fmt.Errorf("%s, line %d: a companion file cannot declare %s. All Go files of a program are one package, and what Rex writes there needs the %[3]s that Go has. Call it something else", file, line, name.Name)
		}
	}
	return nil
}

// GoDeclarations returns the names that a Go file declares at package level, without methods and imports.
func GoDeclarations(file *ast.File) []*ast.Ident {
	var names []*ast.Ident
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				names = append(names, d.Name)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					names = append(names, s.Name)
				case *ast.ValueSpec:
					names = append(names, s.Names...)
				}
			}
		}
	}
	return names
}

// namer gives symbols the names that they have in the generated code. No two
// symbols get the same one.
type namer struct {
	taken  map[string]bool
	names  map[*symbol.Symbol]string
	locals int // how many the current function has
}

func newNamer() *namer {
	return &namer{taken: map[string]bool{}, names: map[*symbol.Symbol]string{}}
}

// unique returns a name that nothing has yet, and takes it.
func (n *namer) unique(want string) string {
	name := want
	for i := 2; n.taken[name]; i++ {
		name = fmt.Sprintf("%s_%d", want, i)
	}
	n.taken[name] = true
	return name
}

// global names a definition. want says what it should be called.
func (n *namer) global(s *symbol.Symbol, want string) { n.names[s] = n.unique(want) }

// startFunction starts counting local variables again. Functions do not see
// each other's.
func (n *namer) startFunction() { n.locals = 0 }

// local returns the name of a local variable.
func (n *namer) local(s *symbol.Symbol) string {
	if s.Name == "_" {
		return "_"
	}
	name, ok := n.names[s]
	if !ok {
		n.locals++
		name = fmt.Sprintf("%s_%d", identifier(s.Name), n.locals)
		for _, start := range []string{"rex", "Rex", "loop_"} {
			if strings.HasPrefix(name, start) {
				name = "v_" + name
			}
		}
		n.names[s] = name
	}
	return name
}

// identifier replaces what cannot be in a name in Go or JavaScript. Names of Rex
// only consist of letters, digits and _, but those of packages and files can
// contain other characters.
func identifier(name string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			return c
		}
		return '_'
	}, name)
}

// modulePath returns the parts that a module is named after in the generated
// code, joined by a separator. The result can start a name: a file can be called
// 01_intro.rex, but no name starts with a digit.
func modulePath(m *symbol.Module, separator string, withPackage bool) string {
	parts := strings.Split(m.Path, ".")
	if m.Package != "" && withPackage {
		parts = append([]string{m.Package}, parts...)
	}
	for i, p := range parts {
		parts[i] = identifier(p)
	}
	path := strings.Join(parts, separator)
	if first, _ := utf8.DecodeRuneInString(path); unicode.IsDigit(first) {
		path = "_" + path
	}
	return path
}

// CompanionName returns the name of the Go function that implements an external.
func CompanionName(s *symbol.Symbol) string {
	return modulePath(s.Module, "_", true) + "_" + identifier(s.Name)
}

// goDefinitionName returns what a definition or external is called in Go.
func goDefinitionName(s *symbol.Symbol) string {
	return "rex_" + modulePath(s.Module, "__", true) + "__" + identifier(s.Name)
}

// goTypeNames holds what Go calls a type, and the struct for each constructor. A
// record has one struct, which is called like the type.
type goTypeNames struct {
	name  string
	ctors []string
}

// publicGoNames returns the names that companion files use for a type.
func publicGoNames(t ir.DType) goTypeNames {
	names := goTypeNames{name: "Rex_" + identifier(t.Sym.Name)}
	for _, c := range t.Ctors {
		names.ctors = append(names.ctors, names.name+"_"+identifier(c.Sym.Name))
	}
	return names
}

// goTypeNames returns the names of all types of a program or library. Those that
// companion files use come first, and the others give way.
func (n *namer) goTypeNames(types []ir.DType) map[*symbol.Symbol]goTypeNames {
	names := map[*symbol.Symbol]goTypeNames{}
	for _, t := range types {
		if t.Public {
			names[t.Sym] = publicGoNames(t)
			n.taken[names[t.Sym].name] = true
			for _, name := range names[t.Sym].ctors {
				n.taken[name] = true
			}
		}
	}
	for _, t := range types {
		if !t.Public {
			names[t.Sym] = n.privateGoNames(t)
		}
	}
	return names
}

// privateGoNames makes up names for a type that companion files do not see.
func (n *namer) privateGoNames(t ir.DType) goTypeNames {
	names := goTypeNames{name: n.unique("Rex_" + modulePath(t.Sym.Module, "__", true) + "__" + identifier(t.Sym.Name))}
	for _, c := range t.Ctors {
		names.ctors = append(names.ctors, n.unique(names.name+"__"+identifier(c.Sym.Name)))
	}
	return names
}

// jsDefinitionName returns what a definition or external is called in
// JavaScript.
func jsDefinitionName(s *symbol.Symbol) string {
	return modulePath(s.Module, "$", !s.Module.Own) + "$" + identifier(s.Name)
}

// goFieldName returns what a field of a record is called in Go. Companion files use
// these names, and Go likes those of fields to start with an uppercase letter: path becomes
// Path.
func goFieldName(name string) string {
	runes := []rune(name)
	if first := unicode.ToUpper(runes[0]); first != runes[0] && !strings.HasPrefix(name, "x0") {
		return string(first) + string(runes[1:])
	}
	// Does not start with a lowercase letter, or would look like it
	return "X0" + name
}

// checkPublicTypes makes sure that the types which Go companion files know by name
// have different names. A type and the constructor of another one can clash too:
// Shape_Circle, and the Circle of Shape. So can two fields of a record, such as id and ıd.
func checkPublicTypes(types []ir.DType) error {
	type named struct{ what, module string }
	first := map[string]named{}
	var err error
	add := func(goName string, n named) {
		other, ok := first[goName]
		first[goName] = n
		switch {
		case !ok || err != nil:
		case other.what == n.what:
			err = fmt.Errorf("the modules %s and %s both have %s. Companion files in Go know a type by that name alone, so a program cannot have both. Rename one of them",
				other.module, n.module, n.what)
		default:
			err = fmt.Errorf("%s in %s and %s in %s are both called %s in Go companion files. Rename one of them", other.what, other.module, n.what, n.module, goName)
		}
	}
	for _, t := range types {
		if !t.Public {
			continue
		}
		module := t.Sym.Module.String()
		names := publicGoNames(t)
		add(names.name, named{"a type called " + t.Sym.Name, module})
		for i, c := range t.Ctors {
			add(names.ctors[i], named{fmt.Sprintf("the constructor %s of %s", c.Sym.Name, t.Sym.Name), module})
		}
		fields := map[string]string{}
		for _, f := range t.Fields {
			goName := goFieldName(f)
			if other := fields[goName]; other != "" && err == nil {
				err = fmt.Errorf("the fields %s and %s of %s in %s are both called %s in Go companion files. Rename one of them", other, f, t.Sym.Name, module, goName)
			}
			fields[goName] = f
		}
	}
	return err
}

// implName returns what the function for a method of an impl is named after.
func implName(trait *symbol.Symbol, target types.Target, method *symbol.Symbol) string {
	return identifier(trait.Name + "_" + target.String() + "_" + method.Name)
}
