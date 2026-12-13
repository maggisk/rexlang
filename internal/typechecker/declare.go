package typechecker

import (
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// signature is what is written above a definition: name : Type.
type signature struct {
	scheme types.Scheme
	line   int
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// declareTypes declares the types of a module. They can refer to each other
// whatever their order.
func (tc *checker) declareTypes(decls []ast.TypeDecl) error {
	own := make([]*TypeInfo, len(decls))
	for i, d := range decls {
		for j, p := range d.Params {
			if slices.Contains(d.Params[:j], p) {
				return errorAt(d.Line, "the type %s lists the variable '%s' twice", d.Name, p)
			}
		}
		info := &TypeInfo{Sym: d.Sym, Params: make([]*types.Param, len(d.Params)), Opaque: d.Opaque, line: d.Line, uses: make([]usage, len(d.Params))}
		for j, p := range d.Params {
			info.Params[j] = &types.Param{Name: p}
		}
		switch {
		case d.External:
			info.Kind = externalType
		case d.AliasType != nil:
			info.Kind = aliasType
		case d.RecordFields != nil:
			info.Kind = recordType
		}
		own[i] = info
		tc.types[d.Sym] = info
	}
	if err := tc.resolveAliases(decls); err != nil {
		return err
	}
	for i, d := range decls {
		if err := tc.declareConstructors(own[i], d); err != nil {
			return diag.AtLine(err, d.Line)
		}
	}
	tc.analyzeTypes(own)
	return nil
}

// resolveAliases works out what the aliases stand for, each after the aliases
// it uses. One that uses itself stays unresolved, which is reported on use.
func (tc *checker) resolveAliases(decls []ast.TypeDecl) error {
	aliases := map[*symbol.Symbol]ast.TypeDecl{}
	for _, d := range decls {
		if d.AliasType != nil {
			aliases[d.Sym] = d
		}
	}
	visited := map[*symbol.Symbol]bool{}
	var resolve func(d ast.TypeDecl) error
	resolve = func(d ast.TypeDecl) error {
		if visited[d.Sym] {
			return nil
		}
		visited[d.Sym] = true
		var err error
		typesIn(d.AliasType, func(s *symbol.Symbol) {
			if other, ok := aliases[s]; ok && err == nil {
				err = resolve(other)
			}
		})
		if err != nil {
			return err
		}
		ty, err := tc.resolveType(d.AliasType, onlyVariables(d.Name, tc.types[d.Sym].Params))
		if err != nil {
			return diag.AtLine(err, d.Line)
		}
		tc.types[d.Sym].Alias = ty
		return nil
	}
	for _, d := range decls {
		if d.AliasType != nil {
			if err := resolve(d); err != nil {
				return err
			}
		}
	}
	return nil
}

// typesIn visits the types in the syntax of a type.
func typesIn(syntax ast.TySyntax, visit func(*symbol.Symbol)) {
	switch t := syntax.(type) {
	case ast.TyName:
		visit(t.Sym)
	case ast.TyApp:
		visit(t.Sym)
		for _, a := range t.Args {
			typesIn(a, visit)
		}
	case ast.TyFun:
		typesIn(t.Arg, visit)
		typesIn(t.Ret, visit)
	case ast.TyList:
		typesIn(t.Elem, visit)
	case ast.TyTuple:
		for _, e := range t.Elems {
			typesIn(e, visit)
		}
	}
}

// declareConstructors declares the constructors of a type as functions.
func (tc *checker) declareConstructors(info *TypeInfo, d ast.TypeDecl) error {
	variable := onlyVariables(d.Name, info.Params)
	add := func(s *symbol.Symbol, args []ast.TySyntax, fields []string) error {
		argTypes, err := tc.resolveTypes(args, variable)
		if err != nil {
			return err
		}
		ctor := &Ctor{Name: s.Name, sym: s, Type: info, Args: argTypes, Fields: fields}
		info.Ctors = append(info.Ctors, ctor)
		tc.bindings[s] = &binding{scheme: ctor.scheme(), ctor: ctor}
		return nil
	}
	for _, c := range d.Ctors {
		if err := add(c.Sym, c.ArgTypes, nil); err != nil {
			return err
		}
	}
	if info.isRecord() {
		args := make([]ast.TySyntax, len(d.RecordFields))
		fields := make([]string, len(d.RecordFields))
		for i, f := range d.RecordFields {
			if slices.Contains(fields[:i], f.Name) {
				return errorAt(0, "the type %s has two fields called '%s'", d.Name, f.Name)
			}
			args[i], fields[i] = f.Type, f.Name
		}
		return add(d.RecordCtor, args, fields)
	}
	return nil
}

// scheme returns the type of the constructor as a function.
func (c *Ctor) scheme() types.Scheme {
	params := make([]types.Type, len(c.Type.Params))
	for i, p := range c.Type.Params {
		params[i] = p
	}
	ty := c.Type.applied(params)
	for i := len(c.Args) - 1; i >= 0; i-- {
		ty = types.TFun(c.Args[i], ty)
	}
	return types.Scheme{Params: c.Type.Params, Ty: ty}
}

// ---------------------------------------------------------------------------
// Signatures
// ---------------------------------------------------------------------------

// resolveSignature turns the syntax of a signature into a type that holds for
// every choice of its variables.
func (tc *checker) resolveSignature(syntax ast.TySyntax) (types.Scheme, error) {
	var constraints []ast.TyConstraint
	for {
		c, ok := syntax.(ast.TyConstrained)
		if !ok {
			break
		}
		constraints = append(constraints, c.Constraints...)
		syntax = c.Inner
	}
	ty, err := tc.resolveType(syntax, anyVariable())
	if err != nil {
		return types.Scheme{}, err
	}
	scheme := types.Scheme{Params: paramsIn(ty), Ty: ty}
	for _, c := range constraints {
		p := paramCalled(scheme.Params, c.Var)
		if p == nil {
			return types.Scheme{}, errorAt(0, "the signature asks for %s %s, but there is no %s in the type %s", c.Trait, c.Var, c.Var, tc.print.Type(ty))
		}
		constraint := types.Constraint{Trait: c.Sym, Param: p}
		if !slices.Contains(scheme.Constraints, constraint) {
			scheme.Constraints = append(scheme.Constraints, constraint)
		}
	}
	return scheme, nil
}

// paramsIn returns the type parameters in a type, in the order in which they
// first occur.
func paramsIn(ty types.Type) []*types.Param {
	var params []*types.Param
	types.Map(ty, func(leaf types.Type) types.Type {
		if p, ok := leaf.(*types.Param); ok && !slices.Contains(params, p) {
			params = append(params, p)
		}
		return leaf
	})
	return params
}

// declareSignatures resolves the signatures of the definitions in a module.
func (tc *checker) declareSignatures(defs []*resolve.Definition) error {
	for _, def := range defs {
		d := &definition{sym: def.Sym, number: len(tc.definitions), pattern: def.Pattern, body: def.Body, line: def.Line, exported: def.Exported}
		if s := def.Signature; s != nil {
			scheme, err := tc.resolveSignature(s.Type)
			if err != nil {
				return diag.AtLine(err, s.Line)
			}
			d.sig = &signature{scheme: scheme, line: s.Line}
		}
		tc.definitions = append(tc.definitions, d)
		tc.definitionOf[d.sym] = d
	}
	return nil
}

// ---------------------------------------------------------------------------
// Externals
// ---------------------------------------------------------------------------

func (tc *checker) declareExternals(decls []ast.ExternalDecl) error {
	for _, d := range decls {
		scheme, err := tc.resolveSignature(d.Type)
		if err != nil {
			return diag.AtLine(err, d.Line)
		}
		if _, _, isFunction := types.SplitFun(scheme.Ty); !isFunction && len(tc.accepted(scheme.Ty)) > 0 {
			return errorAt(d.Line, "'%s' is one value, but its type %s lets every use choose another type for what it accepts. Write a particular type, or make it a function that creates one",
				d.Name, tc.print.Scheme(scheme))
		}
		tc.bindings[d.Sym] = &binding{scheme: scheme, makesCells: tc.cellsByType(scheme.Ty)}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Traits
// ---------------------------------------------------------------------------

func (tc *checker) declareTraits(decls []ast.TraitDecl) error {
	for _, d := range decls {
		if err := tc.declareTrait(d); err != nil {
			return diag.AtLine(err, d.Line)
		}
	}
	return nil
}

func (tc *checker) declareTrait(d ast.TraitDecl) error {
	trait := &Trait{Sym: d.Sym}
	tc.traits[d.Sym] = trait
	for _, m := range d.Methods {
		scheme, err := tc.resolveSignature(m.Type)
		if err != nil {
			return diag.AtLine(err, m.Line)
		}
		self := paramCalled(scheme.Params, d.Param)
		if self == nil {
			return errorAt(m.Line, "the type of '%s' has to mention %s: that is how Rex knows which impl of %s to use", m.Name, d.Param, d.Name)
		}
		own := types.Constraint{Trait: d.Sym, Param: self}
		scheme.Params = moveToFront(scheme.Params, self)
		scheme.Constraints = moveToFront(scheme.Constraints, own)
		trait.Methods = append(trait.Methods, traitMethod{sym: m.Sym, scheme: scheme})
		// For impls that nobody has seen yet, see cells.go
		others := types.Substitute(scheme.Ty, scheme.Params[:1], []types.Type{types.TUnit})
		tc.bindings[m.Sym] = &binding{scheme: scheme, makesCells: tc.cellsByType(others)}
	}
	return nil
}

// moveToFront returns a list that starts with the given element, followed by the
// others.
func moveToFront[T comparable](list []T, first T) []T {
	return append([]T{first}, slices.DeleteFunc(slices.Clone(list), func(other T) bool { return other == first })...)
}

// methodNames lists the methods of a trait, for an error message.
func (t *Trait) methodNames() string {
	names := make([]string, len(t.Methods))
	for i, m := range t.Methods {
		names[i] = m.sym.Name
	}
	return strings.Join(names, ", ")
}
