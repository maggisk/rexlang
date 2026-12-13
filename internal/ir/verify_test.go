package ir_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

const manyThings = `
type User = { name : String, age : Int, home : Place }

type Place = { city : String, size : Float }

type Tree a = Leaf | Node (Tree a) a (Tree a)

trait Parse a where
    parse : String -> a

impl Parse Int where
    parse _ = 1

impl Show (Tree a) where
    show t =
        match t
            when Leaf ->
                "."
            when Node l x r ->
                show l ++ show x ++ show r

older user = { user | age = -(user.age + 1) % 3, home.size = user.home.size * 2.0 }

first pair =
    let (a, _) = pair
    in a

steps x =
    let
        f y = show (x, y)
        order =
            let none = []
            in if compare none none == EQ then [none] else none :: []
        rec_ = parse "1"
    in
    let rec go n = if n == rec_ && true then f n else go (n - 1)
    in go 3 ++ "${first (1, "a")} ${[1, 2]}" ++ show (order == [[]])

make name = User { name = name, age = 1, home = Place "x" 1.5 }

kind x =
    match x
        when [(User { age = 1 }, "")] ->
            1
        when [_|_] ->
            2
        when [] ->
            3

main args = kind [(make (steps args), ""), (older (make ""), "x")]
`

func TestVerifyLowered(t *testing.T) {
	for _, tests := range []bool{false, true} {
		prog := ir.Lower(checked(t, map[string]string{"Main": manyThings}), tests)
		if err := ir.Verify(prog); err != nil {
			t.Error(err)
		}
		if err := ir.Verify(ir.Shake(prog)); err != nil {
			t.Error(err)
		}
	}
}

// TestVerifyCatchesEveryChange changes one thing at a time in a program that is
// right: a type, a name, evidence or an operator. The result is never right.
func TestVerifyCatchesEveryChange(t *testing.T) {
	prog := ir.Lower(checked(t, map[string]string{"Main": manyThings}), false)
	own := slices.IndexFunc(prog.Decls, func(d ir.Decl) bool {
		t, ok := d.(ir.DType)
		return ok && t.Sym.Name == "User"
	})
	rest := prog.Decls[own:]
	stranger := symbol.NewLocal("stranger", diag.Span{})

	// change returns a copy of the program with the n-th thing changed, and what
	// that was. It is "" if there is no such thing.
	change := func(n int) (*ir.Program, string) {
		what := ""
		replace := func(of, with any) reflect.Value {
			if n--; n != -1 {
				return reflect.ValueOf(of)
			}
			what = fmt.Sprintf("%T %v", of, of)
			return reflect.ValueOf(with)
		}
		var copyOf func(v reflect.Value) reflect.Value
		copyOf = func(v reflect.Value) reflect.Value {
			out := reflect.New(v.Type()).Elem()
			out.Set(v)
			switch x := v.Interface().(type) {
			case *core.Type, *core.Impl, []*types.Param, types.Constraint, types.Target, *types.Param:
				return out
			case types.Type:
				out.Set(replace(x, types.TList(x)))
				return out
			case []core.Evidence:
				if len(x) > 0 {
					out.Set(replace(x, x[1:]))
				}
				return out
			case core.Evidence:
				out.Set(replace(x, core.NoValue{Trait: symbol.Num}))
				return out
			case *symbol.Symbol:
				// Nobody minds another name for something that is not used
				if x != nil && x.Name != "_" && (x.Kind != symbol.Local || strings.HasPrefix(x.Name, "_t")) && v.CanInterface() {
					out.Set(replace(x, stranger))
				}
				return out
			}
			switch v.Kind() {
			case reflect.Interface:
				if !v.IsNil() {
					out.Set(copyOf(v.Elem()))
				}
			case reflect.Slice:
				out.Set(reflect.MakeSlice(v.Type(), v.Len(), v.Len()))
				for i := range v.Len() {
					out.Index(i).Set(copyOf(v.Index(i)))
				}
			case reflect.Struct:
				for i := range v.NumField() {
					if name := v.Type().Field(i).Name; name == "Op" {
						out.Field(i).Set(replace(v.Field(i).String(), "Nothing"))
					} else {
						out.Field(i).Set(copyOf(v.Field(i)))
					}
				}
			}
			return out
		}
		changed := *prog
		changed.Decls = slices.Clone(prog.Decls)
		for i, d := range rest {
			if _, isType := d.(ir.DType); !isType {
				changed.Decls[own+i] = copyOf(reflect.ValueOf(&d).Elem()).Interface().(ir.Decl)
			}
		}
		return &changed, what
	}
	n := 0
	for ; ; n++ {
		changed, what := change(n)
		if what == "" {
			break
		}
		if ir.Verify(changed) == nil {
			t.Errorf("change %d was not noticed: %s", n, what)
		}
	}
	if n < 300 {
		t.Errorf("only %d changes", n)
	}
	if err := ir.Verify(prog); err != nil {
		t.Errorf("the program itself was changed: %v", err)
	}
}
