package typechecker

import (
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// typeVariables decides what a type variable in the syntax of a type stands for.
type typeVariables func(name string) (types.Type, error)

// anyVariable is for one signature, where a variable needs no declaration. If a signature around it has the variable
// too, both mean the same type.
func (tc *checker) anyVariable() typeVariables {
	var params []*types.Param
	return func(name string) (types.Type, error) {
		if outer := tc.aroundCalled(name); outer != nil {
			return outer.is, nil
		}
		if p := paramCalled(params, name); p != nil {
			return p, nil
		}
		p := &types.Param{Name: name}
		params = append(params, p)
		return p, nil
	}
}

// onlyVariables is for type declarations, which list their variables.
func onlyVariables(what string, params []*types.Param) typeVariables {
	return func(name string) (types.Type, error) {
		if p := paramCalled(params, name); p != nil {
			return p, nil
		}
		left := strings.Join(append([]string{what}, append(paramNames(params), name)...), " ")
		return nil, errorAt(0, "unknown type variable '%s' in the type %s. Type variables are listed left of the '=': type %s = ...", name, what, left)
	}
}

func paramCalled(params []*types.Param, name string) *types.Param {
	if i := slices.IndexFunc(params, func(p *types.Param) bool { return p.Name == name }); i >= 0 {
		return params[i]
	}
	return nil
}

func paramNames(params []*types.Param) []string {
	names := make([]string, len(params))
	for i, p := range params {
		names[i] = p.Name
	}
	return names
}

// resolveType turns the syntax of a type into the type. Every type in it must
// have the right number of arguments.
func (tc *checker) resolveType(syntax ast.TySyntax, variable typeVariables) (types.Type, error) {
	switch t := syntax.(type) {
	case ast.TyName:
		if t.Sym == nil {
			v, err := variable(t.Name)
			return v, diag.At(err, int(t.At.Line), t.At)
		}
		return tc.namedType(t.Name, t.Sym, nil, t.At)
	case ast.TyApp:
		args, err := tc.resolveTypes(t.Args, variable)
		if err != nil {
			return nil, err
		}
		return tc.namedType(t.Name, t.Sym, args, t.At)
	case ast.TyFun:
		arg, err := tc.resolveType(t.Arg, variable)
		if err != nil {
			return nil, err
		}
		ret, err := tc.resolveType(t.Ret, variable)
		if err != nil {
			return nil, err
		}
		return types.TFun(arg, ret), nil
	case ast.TyList:
		elem, err := tc.resolveType(t.Elem, variable)
		if err != nil {
			return nil, err
		}
		return types.TList(elem), nil
	case ast.TyTuple:
		elems, err := tc.resolveTypes(t.Elems, variable)
		if err != nil {
			return nil, err
		}
		return types.TTuple(elems), nil
	case ast.TyUnit:
		return types.TUnit, nil
	case ast.TyRecord:
		return nil, errorAt(0, "a record type needs a name: declare it with 'type Name = { ... }' and use the name here")
	case ast.TyConstrained:
		return nil, errorAt(0, "what a type variable needs, such as 'Ord a =>', goes at the start of a signature")
	}
	return nil, errorAt(0, "unknown type syntax %T", syntax)
}

func (tc *checker) resolveTypes(syntax []ast.TySyntax, variable typeVariables) ([]types.Type, error) {
	out := make([]types.Type, len(syntax))
	for i, s := range syntax {
		t, err := tc.resolveType(s, variable)
		if err != nil {
			return nil, err
		}
		out[i] = t
	}
	return out, nil
}

// namedType returns a declared or built-in type with its arguments. name is what
// the source calls it.
func (tc *checker) namedType(name string, s *symbol.Symbol, args []types.Type, at diag.Span) (types.Type, error) {
	info := tc.types[s]
	if len(args) != len(info.Params) {
		return nil, diag.At(errorAt(0, "%s", wrongArgumentCount(name, info, len(args))), int(at.Line), at)
	}
	if info.Kind != aliasType {
		return info.applied(args), nil
	}
	if info.Alias == nil {
		return nil, diag.At(errorAt(0, "the type alias %s is defined in terms of itself. Use 'type' with a constructor for a recursive type", name), int(at.Line), at)
	}
	return types.Substitute(info.Alias, info.Params, args), nil
}

func wrongArgumentCount(name string, info *TypeInfo, given int) string {
	example := strings.Join(append([]string{name}, paramNames(info.Params)...), " ")
	switch len(info.Params) {
	case 0:
		return name + " takes no type arguments"
	case 1:
		return name + " takes 1 type argument, but has " + count(given) + " here. Write for example: " + example
	}
	return name + " takes " + count(len(info.Params)) + " type arguments, but has " + count(given) + " here. Write for example: " + example
}
