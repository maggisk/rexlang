package typechecker

import (
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/types"
)

// lowercaseTypes are other names for built-in types.
var lowercaseTypes = map[string]string{"int": "Int", "float": "Float", "string": "String", "bool": "Bool"}

// typeVariables decides what a type variable in the syntax of a type stands for.
type typeVariables func(name string) (types.Type, error)

// anyVariable is for signatures, where a variable needs no declaration.
func anyVariable(name string) (types.Type, error) {
	return types.TVar{Name: name}, nil
}

// onlyVariables is for type declarations, which list their variables.
func onlyVariables(what string, params []string) typeVariables {
	return func(name string) (types.Type, error) {
		if slices.Contains(params, name) {
			return types.TVar{Name: name}, nil
		}
		left := strings.Join(append([]string{what}, append(slices.Clone(params), name)...), " ")
		return nil, errorAt(0, "unknown type variable '%s' in the type %s. Type variables are listed left of the '=': type %s = ...", name, what, left)
	}
}

// resolveType turns the syntax of a type into the type. Every name in it must
// be a known type with the right number of arguments.
func (tc *checker) resolveType(syntax ast.TySyntax, variable typeVariables) (types.Type, error) {
	switch t := syntax.(type) {
	case ast.TyName:
		if name, ok := lowercaseTypes[t.Name]; ok {
			return types.TCon{Name: name}, nil
		}
		if c := t.Name[0]; c >= 'a' && c <= 'z' || c == '_' {
			return variable(t.Name)
		}
		return tc.namedType(t.Name, nil)
	case ast.TyApp:
		args, err := tc.resolveTypes(t.Args, variable)
		if err != nil {
			return nil, err
		}
		return tc.namedType(t.Name, args)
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

// namedType returns a declared or built-in type with its arguments.
func (tc *checker) namedType(name string, args []types.Type) (types.Type, error) {
	info, err := tc.findType(name)
	if err != nil {
		return nil, err
	}
	if len(args) != len(info.Params) {
		return nil, errorAt(0, "%s", wrongArgumentCount(name, info, len(args)))
	}
	if info.Kind != aliasType {
		return info.applied(args), nil
	}
	if info.Alias == nil {
		return nil, errorAt(0, "the type alias %s is defined in terms of itself. Use 'type' with a constructor for a recursive type", name)
	}
	values := info.substitution(args)
	return types.Map(info.Alias, func(leaf types.Type) types.Type {
		if v, ok := leaf.(types.TVar); ok {
			return values[v.Name]
		}
		return leaf
	}), nil
}

// findType looks up a type by the name it has in the source: Int or Alias.Int.
func (tc *checker) findType(name string) (*TypeInfo, error) {
	bare := name
	if alias, rest, ok := strings.Cut(name, "."); ok {
		if tc.modules[alias] == nil {
			return nil, errorAt(0, "unknown type '%s': no module is imported as %s", name, alias)
		}
		bare = rest
	}
	if info, ok := tc.types[bare]; ok {
		return info, nil
	}
	known := make([]string, 0, len(tc.types))
	for t := range tc.types {
		known = append(known, t)
	}
	return nil, errorAt(0, "unknown type '%s'%s", name, didYouMean(bare, known))
}

func wrongArgumentCount(name string, info *TypeInfo, given int) string {
	example := strings.Join(append([]string{name}, info.Params...), " ")
	switch len(info.Params) {
	case 0:
		return name + " takes no type arguments"
	case 1:
		return name + " takes 1 type argument, but has " + count(given) + " here. Write for example: " + example
	}
	return name + " takes " + count(len(info.Params)) + " type arguments, but has " + count(given) + " here. Write for example: " + example
}
