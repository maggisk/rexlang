package typechecker

import (
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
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
	if len(decls) == 0 {
		return nil
	}
	own := make([]*TypeInfo, len(decls))
	first := map[string]int{}
	for i, d := range decls {
		if line, ok := first[d.Name]; ok {
			return errorAt(d.Line, "duplicate type '%s' (first defined at line %d)", d.Name, line)
		}
		first[d.Name] = d.Line
		if tc.isBuiltinType(d.Name) {
			return errorAt(d.Line, "%s is a type of Rex itself, so a type of your own needs another name", d.Name)
		}
		for j, p := range d.Params {
			if slices.Contains(d.Params[:j], p) {
				return errorAt(d.Line, "the type %s lists the variable '%s' twice", d.Name, p)
			}
		}
		info := &TypeInfo{Name: d.Name, Params: d.Params, Line: d.Line, Opaque: d.Opaque, uses: make([]usage, len(d.Params))}
		switch {
		case d.External:
			info.Kind = externalType
		case d.AliasType != nil:
			info.Kind = aliasType
		case d.RecordFields != nil:
			info.Kind = recordType
		}
		own[i] = info
		tc.types[d.Name] = info
		tc.localTypes[d.Name] = true
	}
	tc.withField = nil

	if err := tc.resolveAliases(decls); err != nil {
		return err
	}
	ctors := map[string]*TypeInfo{}
	for i, d := range decls {
		if err := tc.declareConstructors(own[i], d, ctors); err != nil {
			return atLine(err, d.Line)
		}
	}
	tc.analyzeTypes(own)
	return nil
}

// isBuiltinType reports whether a name is taken by a type that exists without
// any import. Types are told apart by name only (plan step 2), so a second one
// would be taken for the first.
func (tc *checker) isBuiltinType(name string) bool {
	switch name {
	case "Fun", "Tuple": // what functions and tuples are called inside the compiler
		return true
	case "Maybe", "Result": // only known for the sake of the stdlib, see builtins
		return false
	}
	return tc.base.types[name] != nil
}

// resolveAliases works out what the aliases stand for, each after the aliases
// it uses. One that uses itself stays unresolved, which is reported on use.
func (tc *checker) resolveAliases(decls []ast.TypeDecl) error {
	aliases := map[string]ast.TypeDecl{}
	for _, d := range decls {
		if d.AliasType != nil {
			aliases[d.Name] = d
		}
	}
	visited := map[string]bool{}
	var resolve func(d ast.TypeDecl) error
	resolve = func(d ast.TypeDecl) error {
		if visited[d.Name] {
			return nil
		}
		visited[d.Name] = true
		var err error
		typeNames(d.AliasType, func(name string) {
			if other, ok := aliases[name]; ok && err == nil {
				err = resolve(other)
			}
		})
		if err != nil {
			return err
		}
		ty, err := tc.resolveType(d.AliasType, onlyVariables(d.Name, d.Params))
		if err != nil {
			return atLine(err, d.Line)
		}
		tc.types[d.Name].Alias = ty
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

// typeNames visits the names of the types in the syntax of a type.
func typeNames(syntax ast.TySyntax, visit func(string)) {
	switch t := syntax.(type) {
	case ast.TyName:
		visit(t.Name)
	case ast.TyApp:
		visit(t.Name)
		for _, a := range t.Args {
			typeNames(a, visit)
		}
	case ast.TyFun:
		typeNames(t.Arg, visit)
		typeNames(t.Ret, visit)
	case ast.TyList:
		typeNames(t.Elem, visit)
	case ast.TyTuple:
		for _, e := range t.Elems {
			typeNames(e, visit)
		}
	}
}

// declareConstructors declares the constructors of a type as functions. ctors
// holds those of the module so far.
func (tc *checker) declareConstructors(info *TypeInfo, d ast.TypeDecl, ctors map[string]*TypeInfo) error {
	variable := onlyVariables(d.Name, d.Params)
	add := func(name string, args []ast.TySyntax, fields []string) error {
		if other, ok := ctors[name]; ok {
			if other == info {
				return errorAt(0, "the type %s has two constructors called '%s'", info.Name, name)
			}
			return errorAt(0, "the types %s and %s both have a constructor called '%s'", other.Name, info.Name, name)
		}
		ctors[name] = info
		argTypes, err := tc.resolveTypes(args, variable)
		if err != nil {
			return err
		}
		ctor := &Ctor{Name: name, Type: info, Args: argTypes, Fields: fields}
		info.Ctors = append(info.Ctors, ctor)
		tc.globals[name] = &binding{scheme: ctor.scheme(), ctor: ctor}
		return nil
	}
	for _, c := range d.Ctors {
		if err := add(c.Name, c.ArgTypes, nil); err != nil {
			return err
		}
	}
	if info.isRecord() {
		args := make([]ast.TySyntax, len(d.RecordFields))
		fields := make([]string, len(d.RecordFields))
		for i, f := range d.RecordFields {
			if slices.Contains(fields[:i], f.Name) {
				return errorAt(0, "the type %s has two fields called '%s'", info.Name, f.Name)
			}
			args[i], fields[i] = f.Type, f.Name
		}
		return add(info.Name, args, fields)
	}
	return nil
}

// scheme returns the type of the constructor as a function.
func (c *Ctor) scheme() types.Scheme {
	params := make([]types.Type, len(c.Type.Params))
	for i, p := range c.Type.Params {
		params[i] = types.TVar{Name: p}
	}
	ty := c.Type.applied(params)
	for i := len(c.Args) - 1; i >= 0; i-- {
		ty = types.TFun(c.Args[i], ty)
	}
	return types.Scheme{Vars: c.Type.Params, Ty: ty}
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
	ty, err := tc.resolveType(syntax, anyVariable)
	if err != nil {
		return types.Scheme{}, err
	}
	scheme := types.Scheme{Vars: namedVariables(ty), Ty: ty}
	for _, c := range constraints {
		if tc.traits[c.Trait] == nil {
			return types.Scheme{}, errorAt(0, "unknown trait '%s'%s", c.Trait, didYouMean(c.Trait, slices.Collect(maps.Keys(tc.traits))))
		}
		if !slices.Contains(scheme.Vars, c.Var) {
			return types.Scheme{}, errorAt(0, "the signature asks for %s %s, but there is no %s in the type %s", c.Trait, c.Var, c.Var, types.TypeToString(ty))
		}
		constraint := types.Constraint{Trait: c.Trait, Var: c.Var}
		if !slices.Contains(scheme.Constraints, constraint) {
			scheme.Constraints = append(scheme.Constraints, constraint)
		}
	}
	return scheme, nil
}

// namedVariables returns the type variables in a finished type, sorted.
func namedVariables(ty types.Type) []string {
	var names []string
	types.Map(ty, func(leaf types.Type) types.Type {
		if v, ok := leaf.(types.TVar); ok && !slices.Contains(names, v.Name) {
			names = append(names, v.Name)
		}
		return leaf
	})
	sort.Strings(names)
	return names
}

// declareSignatures resolves the signatures of a module and gives each to its
// definition.
func (tc *checker) declareSignatures(top *topLevel) error {
	byName := make(map[string]*definition, len(top.definitions))
	names := make([]string, 0, len(top.definitions))
	for _, d := range top.definitions {
		byName[d.name] = d
		names = append(names, d.name)
	}
	for _, s := range top.signatures {
		d := byName[s.Name]
		if d == nil {
			return errorAt(s.Line, "there is a signature for '%s', but no definition%s", s.Name, didYouMean(s.Name, names))
		}
		if d.sig != nil {
			return errorAt(s.Line, "'%s' has two signatures (the first one is at line %d)", s.Name, d.sig.line)
		}
		scheme, err := tc.resolveSignature(s.Type)
		if err != nil {
			return atLine(err, s.Line)
		}
		d.sig = &signature{scheme: scheme, line: s.Line}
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
			return atLine(err, d.Line)
		}
		// A host function has all the parameters that its type shows
		parameters := arrows(scheme.Ty)
		accepts := tc.handsOutCells(scheme.Ty, parameters)
		if accepts && parameters == 0 {
			return errorAt(d.Line, "'%s' is one value, but its type %s lets every use choose another type for what it accepts. Write a particular type, or make it a function that creates one",
				d.Name, types.SchemeToString(scheme))
		}
		tc.globals[d.Name] = &binding{scheme: scheme, makesCells: accepts}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Traits
// ---------------------------------------------------------------------------

func (tc *checker) declareTraits(decls []ast.TraitDecl) error {
	for _, d := range decls {
		if err := tc.declareTrait(d); err != nil {
			return atLine(err, d.Line)
		}
	}
	return nil
}

func (tc *checker) declareTrait(d ast.TraitDecl) error {
	if d.Name == numTrait {
		return errorAt(0, "the trait Num is built in: it stands for the number types Int and Float. Choose another name")
	}
	if tc.localTraits[d.Name] {
		return errorAt(0, "duplicate trait '%s'", d.Name)
	}
	// Impls belong to a trait by its name (plan step 2), so those of the other
	// trait would count for this one
	if tc.traits[d.Name] != nil {
		return errorAt(0, "there is already a trait called %s, so this one needs another name", d.Name)
	}
	trait := &Trait{Name: d.Name, Param: d.Param}
	// A method's type can ask for the trait itself, so it has to exist already
	tc.traits[d.Name] = trait
	tc.localTraits[d.Name] = true
	for _, m := range d.Methods {
		if _, ok := trait.method(m.Name); ok {
			return errorAt(m.Line, "the trait %s has two methods called '%s'", d.Name, m.Name)
		}
		scheme, err := tc.resolveSignature(m.Type)
		if err != nil {
			return atLine(err, m.Line)
		}
		if !slices.Contains(scheme.Vars, d.Param) {
			return errorAt(m.Line, "the type of '%s' has to mention %s: that is how Rex knows which impl of %s to use", m.Name, d.Param, d.Name)
		}
		if own := (types.Constraint{Trait: d.Name, Var: d.Param}); !slices.Contains(scheme.Constraints, own) {
			scheme.Constraints = append(scheme.Constraints, own)
		}
		returned := after(scheme.Ty, arrows(scheme.Ty))
		accepted := tc.accepted(returned)
		delete(accepted, types.TVar{Name: d.Param})
		method := traitMethod{
			name:         m.Name,
			scheme:       scheme,
			makesCells:   len(accepted) > 0,
			returnsParam: slices.Contains(namedVariables(returned), d.Param),
		}
		trait.Methods = append(trait.Methods, method)
		tc.globals[m.Name] = &binding{scheme: scheme, trait: d.Name, makesCells: method.makesCells}
	}
	return nil
}

// methodNames lists the methods of a trait, for an error message.
func (t *Trait) methodNames() string {
	names := make([]string, len(t.Methods))
	for i, m := range t.Methods {
		names[i] = m.name
	}
	return strings.Join(names, ", ")
}
