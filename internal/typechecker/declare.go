package typechecker

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// signature is what is written above a definition: name : Type. What platform name : Type
// declares in the file for all targets is one too.
type signature struct {
	scheme types.Scheme
	line   int // of the definition if it only has a declaration
	// The declaration, or nil, and whether there is nothing else
	platform     *ast.PlatformDecl
	onlyDeclared bool
	// The type parameters with the names that are written above the definition, for errors in it
	written []*types.Param
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// declareTypes declares the types of a module. They can refer to each other
// whatever their order.
func (tc *checker) declareTypes(decls []ast.TypeDecl) {
	own := make([]*TypeInfo, len(decls))
	for i, d := range decls {
		for j, p := range d.Params {
			if slices.Contains(d.Params[:j], p) {
				tc.fail(errorAt(d.Line, "the type %s lists the variable '%s' twice", d.Name, p))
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
		tc.fail(err)
		return
	}
	for i, d := range decls {
		if err := tc.declareConstructors(own[i], d); err != nil {
			tc.fail(diag.AtLine(err, d.Line))
		}
	}
	if len(tc.failures) == 0 {
		tc.analyzeTypes(own)
	}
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
		ast.WalkType(d.AliasType, func(_ string, s *symbol.Symbol) {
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
	ty, err := tc.resolveType(syntax, tc.anyVariable())
	if err != nil {
		return types.Scheme{}, err
	}
	scheme := types.Scheme{Params: paramsIn(ty), Ty: ty}
	var lacks []types.Constraint // of one signature around this one
	var lacking *aroundVariable
	for _, c := range constraints {
		p := paramCalled(scheme.Params, c.Var)
		if outer := tc.aroundCalled(c.Var); p == nil && outer != nil && slices.Contains(unknowns(ty), outer.is) {
			if slices.Contains(outer.is.Traits, c.Sym) {
				continue // the signature around this one says so
			}
			if outer.of == nil {
				return types.Scheme{}, errorAt(0, "the signature asks for %s %s, but %s is a type variable of %s, where nothing says that: what %s needs follows from the methods. Leave %s %s out",
					c.Trait, c.Var, c.Var, tc.headOf(outer.impl), c.Var, c.Trait, c.Var)
			}
			if lacking == nil || lacking.of == outer.of {
				lacking, lacks = outer, append(lacks, types.Constraint{Trait: c.Sym, Param: outer.param})
			}
			continue
		}
		if p == nil {
			return types.Scheme{}, errorAt(0, "the signature asks for %s %s, but there is no %s in the type %s", c.Trait, c.Var, c.Var, tc.print.Type(ty))
		}
		constraint := types.Constraint{Trait: c.Sym, Param: p}
		if !slices.Contains(scheme.Constraints, constraint) {
			scheme.Constraints = append(scheme.Constraints, constraint)
		}
	}
	if lacking != nil {
		needs, what, advice := tc.addToSignature(lacking.of, lacks)
		return types.Scheme{}, errorAt(0, "the signature asks for %s, but %s is the same type as in the %s of '%s', which does not say so. %s",
			needs, lacking.is.Rigid, what, lacking.of.label(), advice)
	}
	return scheme, nil
}

// aroundVariable is a type variable of a signature, inside of the definition that the signature is about, or one of an impl.
type aroundVariable struct {
	is    *types.Var
	of    *definition  // or nil
	param *types.Param // what it is in the signature
	impl  *instance    // if there is no definition
}

// headOf returns how an impl starts, for an error in it.
func (tc *checker) headOf(inst *instance) string {
	code := tc.print.Code()
	return "impl " + code.Name(inst.trait.Sym) + " " + code.Argument(inst.targetType())
}

// aroundCalled returns the type variable that a name means because of a signature around this place, or nil.
func (tc *checker) aroundCalled(name string) *aroundVariable {
	for i := range slices.Backward(tc.around) {
		if tc.around[i].is.Rigid == name {
			return &tc.around[i]
		}
	}
	return nil
}

// shared says that the signature of a local definition has a type variable of one around it.
type shared struct {
	is *types.Var
	by string
}

// localSignature resolves the signature of a local definition.
func (tc *checker) localSignature(d *definition, s *ast.TypeAnnotation) error {
	scheme, err := tc.resolveSignature(s.Type)
	if err != nil {
		return diag.AtLine(err, s.Line)
	}
	d.sig = &signature{scheme: scheme, line: s.Line, written: scheme.Params}
	for _, v := range unknowns(scheme.Ty) {
		tc.shares = append(tc.shares, shared{v, d.sym.Name})
	}
	return nil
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
func (tc *checker) declareSignatures(defs []*resolve.Definition) {
	for _, def := range defs {
		if err := tc.declareSignature(def); err != nil {
			tc.fail(err)
		}
	}
}

func (tc *checker) declareSignature(def *resolve.Definition) error {
	d := &definition{sym: def.Sym, number: len(tc.definitions), pattern: def.Pattern, body: def.Body, line: def.Line, exported: def.Exported}
	if s := def.Signature; s != nil {
		scheme, err := tc.resolveSignature(s.Type)
		if err != nil {
			return diag.AtLine(err, s.Line)
		}
		d.sig = &signature{scheme: scheme, line: s.Line, written: scheme.Params}
	}
	if p := tc.module.Platforms[def.Sym]; p != nil {
		if d.sig == nil {
			d.sig = &signature{line: def.Line, onlyDeclared: true}
		}
		d.sig.platform = p
		scheme, err := tc.resolvePlatform(p)
		if err != nil {
			return err
		}
		if d.sig.onlyDeclared {
			d.sig.written = scheme.Params
		} else if !types.SameScheme(d.sig.scheme, scheme) {
			return tc.notAsDeclared("the signature of", p, d.sig.scheme, scheme, d.sig.line, "Leave the signature out, or change one of them")
		}
		d.sig.scheme = scheme // so that rex types shows the same for both targets
	}
	tc.definitions = append(tc.definitions, d)
	tc.definitionOf[d.sym] = d
	return nil
}

// resolvePlatform returns the type of a declaration.
func (tc *checker) resolvePlatform(p *ast.PlatformDecl) (types.Scheme, error) {
	scheme, err := tc.resolveSignature(p.Type)
	return scheme, diag.AtLine(err, p.Line)
}

// notAsDeclared is the error for a definition or an external that says something else than its declaration.
func (tc *checker) notAsDeclared(what string, p *ast.PlatformDecl, says, declared types.Scheme, line int, advice string) error {
	s := tc.print.Schemes(says, declared)
	return errorAt(line, "%s '%s' is %s, but %s declares it as %s (%s). They have to be the same. %s",
		what, p.Name, s[0], tc.fileOf(p), s[1], tc.module.Source.LineFrom(line, p.Line), advice)
}

// fileOf returns the name of the file that a declaration is in.
func (tc *checker) fileOf(p *ast.PlatformDecl) string {
	file, _ := tc.module.Source.Locate(p.Line)
	return file.Name
}

// whatSays returns what to call a signature that is about d.
func (tc *checker) whatSays(d *definition) string {
	if d.sig.onlyDeclared {
		return fmt.Sprintf("the declaration of '%s' (%s)", d.label(), tc.module.Source.LineFrom(d.line, d.sig.platform.Line))
	}
	return fmt.Sprintf("the signature of '%s'", d.label())
}

// writtenAs returns the start of a signature that is about d, for code to write.
func (d *definition) writtenAs() string {
	switch {
	case !d.sig.onlyDeclared:
		return d.label()
	case d.exported:
		return "export platform " + d.label()
	}
	return "platform " + d.label()
}

// ---------------------------------------------------------------------------
// Externals
// ---------------------------------------------------------------------------

func (tc *checker) declareExternals(decls []ast.ExternalDecl) {
	for _, d := range decls {
		if err := tc.declareExternal(d); err != nil {
			tc.fail(err)
		}
	}
}

func (tc *checker) declareExternal(d ast.ExternalDecl) error {
	scheme, err := tc.resolveSignature(d.Type)
	if err != nil {
		return diag.AtLine(err, d.Line)
	}
	if _, _, isFunction := types.SplitFun(scheme.Ty); !isFunction && len(tc.accepted(scheme.Ty)) > 0 {
		return errorAt(d.Line, "'%s' is one value, but its type %s lets every use choose another type for what it accepts. Write a particular type, or make it a function that creates one",
			d.Name, tc.print.Scheme(scheme))
	}
	if p := tc.module.Platforms[d.Sym]; p != nil {
		declared, err := tc.resolvePlatform(p)
		if err != nil {
			return err
		}
		if !types.SameScheme(scheme, declared) {
			return tc.notAsDeclared("the type of the external", p, scheme, declared, d.Line, "Change one of them")
		}
		scheme = declared
	}
	tc.bindings[d.Sym] = &binding{scheme: scheme, makesCells: tc.cellsByType(scheme.Ty)}
	return nil
}

// ---------------------------------------------------------------------------
// Traits
// ---------------------------------------------------------------------------

func (tc *checker) declareTraits(decls []ast.TraitDecl) {
	for _, d := range decls {
		if err := tc.declareTrait(d); err != nil {
			tc.fail(diag.AtLine(err, d.Line))
		}
	}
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
