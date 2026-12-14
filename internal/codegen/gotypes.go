package codegen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file decides what the types and values of Rex are in Go.
//
// # Types
//
//	Int, Float, String, Bool   int64, float64, string, bool
//	a list                     *RexList, whose elements are any. nil is []
//	a tuple                    Tuple2 and so on, with fields of type any
//	a function                 func(any) any, which takes one argument. What it returns can be
//	                           the function for the next one
//	a type parameter           any
//	(), external types         any. The value of () is nil
//
// The types that a program declares depend on who can see them. Those that companion files know
// (ir.DType.Public) have the form that is documented for them. All fields have the type any:
//
//	a record                   struct
//	another type               an interface, with a struct for each constructor
//
// All others are made to be fast, and their fields have the types that the declaration says, but for some
// that are an any in the end (see goflow.go):
//
//	a record                   a pointer to a struct
//	without any arguments      a number: that of the constructor
//	with one constructor       a pointer to the struct of it
//	another type               an interface, with a pointer to a struct for each constructor, or
//	                           an empty struct if it has no arguments
//
// Structs with many fields are not passed around as they are, but as any (see mostFields). So the
// Go type of a value depends only on the outside of its Rex type, and not on the arguments. This
// is why there are no conversions inside of values.
//
// # Conversions
//
// A value has another Go type in one place than in another only if one of the two does not know
// its Rex type: where a type parameter stands in one of them. Then one is any, and what is in
// there has the type of the other. So all that is ever needed is putting a value into an any,
// which Go does by itself, and taking it out again (goValue.as). That happens
//
//   - at calls and jumps, constructors, fields and patterns, if the declaration has a type
//     parameter there,
//   - at mentions of a general value, such as let none = error "none" in ...,
//   - at the edges of function values, which get and return any: where a known function becomes
//     a value (partial), in lambdas, and where a function value is applied,
//   - in the methods of dictionaries,
//   - for what is in lists, tuples and types that companion files know.
//
// Putting a value into an any can take as long as everything else that a function does: Go allocates
// memory for it, except for pointers, functions and small numbers. So what came out of an any goes into
// another one as that same any, and not as the value that was taken out (goGen.define). For the same
// reason, a parameter, a result, a variable or a field can be an any although its type is known, if all
// it does is to pass values on. goflow.go finds these.

const (
	goAny      = "any"
	goFunction = "func(any) any"
	goList     = "*RexList"
)

// mostFields is how many fields a struct has at most that is passed around as it is. Larger ones
// are in an any, which is a pointer to them. Only types that companion files know are structs.
const mostFields = 4

// goKind is the form that a declared type has in Go.
type goKind int

const (
	goBasic     goKind = iota // not declared by the program
	goStruct                  // a record that companion files know
	goPointer                 // another record, or a type with one constructor
	goNumber                  // a type of which no constructor has arguments
	goInterface               // with a type for each constructor
)

// goType is a declared type in Go.
type goType struct {
	name  string
	kind  goKind
	decl  *core.Type
	ctors []*goCtor // of a record the only one
}

// goCtor is a constructor, or the one of a record.
type goCtor struct {
	of     *goType
	number int
	// name is the struct, or the constant if the type is a number. value is the type that the values
	// have when the constructor is known: the struct, or a pointer to it
	name, value string
	fields      []goField
}

// goField is a field of a struct.
type goField struct {
	rex, name string // in Rex only those of records have a name
	ty        string
}

// goTypes has all declared types of a program or library.
type goTypes struct {
	of    map[*symbol.Symbol]*goType
	ctors map[*symbol.Symbol]*goCtor // also those of records
	kinds map[string]goKind          // by the names of the types
}

// newGoTypes decides the form of types. names says what to call them.
func newGoTypes(declared []ir.DType, names map[*symbol.Symbol]goTypeNames) *goTypes {
	g := &goTypes{of: map[*symbol.Symbol]*goType{}, ctors: map[*symbol.Symbol]*goCtor{}, kinds: map[string]goKind{}}
	for _, d := range declared {
		t := &goType{name: names[d.Sym].name, kind: goInterface, decl: d.Decl}
		switch {
		case d.Record != nil && d.Public:
			t.kind = goStruct
		case d.Record != nil || !d.Public && len(d.Ctors) == 1 && d.Ctors[0].Args > 0:
			t.kind = goPointer
		case !d.Public && len(d.Ctors) > 0 && !slices.ContainsFunc(d.Ctors, func(c ir.CtorDef) bool { return c.Args > 0 }):
			t.kind = goNumber
		}
		g.kinds[t.name] = t.kind
		for i, c := range d.Decl.Ctors {
			ctor := &goCtor{of: t, number: i, name: t.name, fields: make([]goField, len(c.Args))}
			if d.Record == nil {
				ctor.name = names[d.Sym].ctors[i]
			}
			if ctor.value = ctor.name; !d.Public && len(c.Args) > 0 {
				ctor.value = "*" + ctor.name
			}
			t.ctors = append(t.ctors, ctor)
			g.ctors[c.Sym] = ctor
		}
		g.of[d.Sym] = t
	}
	for _, d := range declared { // now that the form of all types is known
		for _, c := range d.Decl.Ctors {
			for i, arg := range c.Args {
				f := goField{name: fmt.Sprintf("F%d", i), ty: goAny}
				if !d.Public {
					f.ty = g.goType(arg)
				}
				if d.Record != nil {
					if f.rex = c.Fields[i]; d.Public {
						f.name = goFieldName(f.rex)
					} else {
						f.name = fmt.Sprintf("%s_%d", identifier(f.rex), i)
					}
				}
				g.ctors[c.Sym].fields[i] = f
			}
		}
	}
	return g
}

// goType returns the Go type of the values of a Rex type.
func (g *goTypes) goType(ty types.Type) string {
	con, ok := ty.(types.TCon)
	if !ok {
		return goAny
	}
	switch con.Sym {
	case symbol.Int:
		return "int64"
	case symbol.Float:
		return "float64"
	case symbol.String:
		return "string"
	case symbol.Bool:
		return "bool"
	case symbol.List:
		return goList
	case symbol.Fun:
		return goFunction
	case symbol.Tuple:
		if len(con.Args) > mostFields {
			return goAny
		}
		return goTupleName(len(con.Args))
	}
	if t := g.of[con.Sym]; t != nil {
		return t.ty()
	}
	return goAny // (), Never, and what only host code understands
}

// ty returns the Go type of the values of the type.
func (t *goType) ty() string {
	switch {
	case t.kind == goPointer:
		return t.ctors[0].value
	case t.kind == goStruct && len(t.ctors[0].fields) > mostFields:
		return goAny
	}
	return t.name
}

// isBoxed reports whether it takes time to put a value of a Go type into an any, or to take it out: Go
// allocates memory, or has to look for the methods of an interface.
func (g *goTypes) isBoxed(ty string) bool {
	return ty != "bool" && ty != goAny && ty != goFunction && ty[0] != '*' && g.kinds[ty] != goNumber
}

// isStruct reports whether the values of a Go type are structs.
func (g *goTypes) isStruct(ty string) bool {
	return g.kinds[ty] == goStruct || strings.HasPrefix(ty, "Tuple")
}

// field returns a field of a record.
func (c *goCtor) field(name string) *goField {
	return &c.fields[slices.IndexFunc(c.fields, func(f goField) bool { return f.rex == name })]
}

// make returns a value made with the constructor, given what is between the braces of the struct.
func (c *goCtor) make(fields []string) goValue {
	if c.of.kind == goNumber {
		return goValue{c.name, c.of.name}
	}
	code := c.name + "{" + strings.Join(fields, ", ") + "}"
	if c.value[0] == '*' {
		code = "&" + code
	}
	if c.of.kind == goInterface {
		return goValue{code, c.of.name}
	}
	return goValue{code, c.value}
}

// zero returns the zero value of a Go type.
func (g *goTypes) zero(ty string) string {
	switch {
	case ty == "int64" || ty == "float64":
		return "0"
	case ty == "string":
		return `""`
	case ty == "bool":
		return "false"
	case g.isStruct(ty):
		return ty + "{}"
	case g.kinds[ty] == goNumber:
		return "0"
	}
	return "nil"
}

func goTupleName(size int) string { return fmt.Sprintf("Tuple%d", size) }

// goNumberType returns the type of the numbers that stand for n constructors. Go puts numbers of one
// byte into an any without allocating memory.
func goNumberType(n int) string {
	switch {
	case n <= 1<<8:
		return "uint8"
	case n <= 1<<16:
		return "uint16"
	}
	return "int"
}

// emit returns the declarations of some types.
func (g *goTypes) emit(declared []ir.DType) string {
	var b strings.Builder
	for _, d := range declared {
		t := g.of[d.Sym]
		switch t.kind {
		case goInterface:
			fmt.Fprintf(&b, "type %s interface{ tag%s() int }\n\n", t.name, t.name)
		case goNumber:
			fmt.Fprintf(&b, "type %s %s\n\nconst (\n", t.name, goNumberType(len(t.ctors)))
			for _, c := range t.ctors {
				fmt.Fprintf(&b, "\t%s %s = %d\n", c.name, t.name, c.number)
			}
			b.WriteString(")\n\n")
			continue
		}
		for _, c := range t.ctors {
			if len(c.fields) == 0 {
				fmt.Fprintf(&b, "type %s struct{}\n", c.name)
			} else {
				fmt.Fprintf(&b, "type %s struct {\n", c.name)
				for _, f := range c.fields {
					fmt.Fprintf(&b, "\t%s %s\n", f.name, f.ty)
				}
				b.WriteString("}\n")
			}
			if t.kind == goInterface {
				fmt.Fprintf(&b, "func (%s) tag%s() int { return %d }\n", c.value, t.name, c.number)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// Values
// ---------------------------------------------------------------------------

// goValue is an expression in Go, and its type. If that is the interface of a declared type, the
// expression can also be of the type of one of its constructors. Go converts it wherever a value has
// to have a certain type: in calls, for variables, fields and results.
type goValue struct{ code, ty string }

// as returns a value as one of a certain type. There are no conversions but into an any and out of it.
func (v goValue) as(ty string) string {
	switch {
	case v.ty == ty || ty == goAny:
		return v.code
	case v.ty != goAny:
		panic(fmt.Sprintf("%s has the type %s, and not %s", v.code, v.ty, ty))
	case ty == goList:
		return "rexList(" + v.code + ")"
	case ty == "float64": // it can be a product that a companion function put there, see binop
		return "float64(" + v.code + ".(float64))"
	}
	return v.code + ".(" + ty + ")"
}
