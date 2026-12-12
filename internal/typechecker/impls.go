package typechecker

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/types"
)

// instance is an impl of a trait for a type. One impl covers the type with any
// arguments: impl Show (List a).
type instance struct {
	trait  *Trait
	target *TypeInfo // nil for a tuple
	decl   ast.ImplDecl

	// needs lists what the type arguments have to satisfy. It follows from the
	// bodies of the methods: showing a list shows its elements. Until the end
	// of the module it is not known, and vars stands for the arguments in the
	// bodies. See requirements.go.
	needs []need
	vars  []*types.Var

	makesCells bool // some method can create cells. See binding
}

func (inst *instance) open() bool { return inst.vars != nil }

type need struct {
	trait    string
	argument int
}

func instanceKey(trait, typeName string) string { return trait + ":" + typeName }

// instanceName returns the name under which the impls for a type are found.
func instanceName(ty types.TCon) string {
	if ty.Name == "Tuple" {
		return fmt.Sprintf("Tuple%d", len(ty.Args))
	}
	return ty.Name
}

// ---------------------------------------------------------------------------
// Declaring
// ---------------------------------------------------------------------------

func (tc *checker) declareImpls(decls []ast.ImplDecl) error {
	for _, d := range decls {
		if err := tc.declareImpl(d); err != nil {
			return atLine(err, d.Line)
		}
	}
	return nil
}

func (tc *checker) declareImpl(d ast.ImplDecl) error {
	if d.TraitName == numTrait {
		return errorAt(0, "Num is built in and only covers the number types Int and Float, so it cannot have other impls")
	}
	trait := tc.traits[d.TraitName]
	if trait == nil {
		return errorAt(0, "unknown trait '%s'%s", d.TraitName, didYouMean(d.TraitName, slices.Collect(maps.Keys(tc.traits))))
	}
	target, info, err := tc.implTarget(d)
	if err != nil {
		return err
	}
	name := instanceName(target)
	if !tc.localTraits[d.TraitName] && !tc.localTypes[name] {
		return errorAt(0, "orphan impl: 'impl %s %s' is not allowed here — the impl must be in the same module that defines either the trait or the type", d.TraitName, name)
	}
	key := instanceKey(d.TraitName, name)
	for _, other := range tc.impls {
		if instanceKey(other.trait.Name, other.name()) == key {
			return errorAt(0, "duplicate impl of %s for %s (the first one is at line %d)", d.TraitName, name, other.decl.Line)
		}
	}
	var given []string
	for _, m := range d.Methods {
		if _, ok := trait.method(m.Name); !ok {
			return errorAt(m.Line, "'%s' is not a method of trait %s, which has: %s", m.Name, trait.Name, trait.methodNames())
		}
		if slices.Contains(given, m.Name) {
			return errorAt(m.Line, "impl %s %s defines '%s' twice", trait.Name, name, m.Name)
		}
		given = append(given, m.Name)
	}
	var missing []string
	for _, m := range trait.Methods {
		if !slices.Contains(given, m.name) {
			missing = append(missing, m.name)
		}
	}
	if len(missing) > 0 {
		return errorAt(0, "impl %s %s is missing: %s", trait.Name, name, strings.Join(missing, ", "))
	}
	inst := &instance{trait: trait, target: info, decl: d}
	for _, arg := range target.Args {
		v := tc.rigid(arg.(types.TVar).Name)
		v.Level = 1 // that of the methods
		inst.vars = append(inst.vars, v)
	}
	tc.instances[key] = inst
	tc.impls = append(tc.impls, inst)
	return nil
}

// implTarget returns the type an impl is for. Impls are found by the name of
// the type alone, so one cannot be for a type with particular arguments.
func (tc *checker) implTarget(d ast.ImplDecl) (types.TCon, *TypeInfo, error) {
	ty, err := tc.resolveType(d.TargetType, anyVariable)
	if err != nil {
		return types.TCon{}, nil, err
	}
	con, ok := ty.(types.TCon)
	if !ok || con.Name == "Fun" {
		return types.TCon{}, nil, errorAt(0, "impl %s %s: an impl is for a type with a name, a list or a tuple", d.TraitName, types.TypeToString(ty))
	}
	info := tc.types[con.Name]
	if info != nil && info.Kind == externalType {
		return types.TCon{}, nil, errorAt(0, "impl %s %s: %s is an external type, and Rex cannot tell its values apart from others when the program runs. Wrap it in a type of your own, such as type My%s = My%s ...",
			d.TraitName, con.Name, con.Name, con.Name, con.Name)
	}
	if written := writtenName(d.TargetType); tc.types[written] != nil && tc.types[written].Kind == aliasType {
		return types.TCon{}, nil, errorAt(0, "impl %s %s: %s is a type alias. Write the impl for the type it stands for, %s", d.TraitName, written, written, types.TypeToString(ty))
	}
	for i, arg := range con.Args {
		if _, isVar := arg.(types.TVar); !isVar || slices.Index(con.Args, arg) != i {
			general := types.TCon{Name: con.Name}
			for j := range con.Args {
				general.Args = append(general.Args, types.TVar{Name: types.GeneratedName(j)})
			}
			example := types.TypeToString(general)
			if con.Name != "List" && con.Name != "Tuple" {
				example = "(" + example + ")"
			}
			return types.TCon{}, nil, errorAt(0, "impl %s %s: an impl covers a type with any arguments, not only with those given here. Write impl %s %s",
				d.TraitName, types.TypeToString(ty), d.TraitName, example)
		}
	}
	return con, info, nil
}

// writtenName returns the name of the type an impl is for, as it is written.
func writtenName(syntax ast.TySyntax) string {
	switch t := syntax.(type) {
	case ast.TyName:
		return t.Name
	case ast.TyApp:
		return t.Name
	}
	return ""
}

func (inst *instance) name() string {
	if inst.target == nil {
		return fmt.Sprintf("Tuple%d", len(inst.vars))
	}
	return inst.target.Name
}

// targetType returns the type the impl is for, as its methods see it.
func (inst *instance) targetType() types.Type {
	args := make([]types.Type, len(inst.vars))
	for i, v := range inst.vars {
		args[i] = v
	}
	if inst.target == nil {
		return types.TTuple(args)
	}
	return inst.target.applied(args)
}

// ---------------------------------------------------------------------------
// Checking
// ---------------------------------------------------------------------------

func (tc *checker) checkImplMethod(inst *instance, m ast.ImplMethod) error {
	tc.frame = frame{level: 1}
	method, _ := inst.trait.method(m.Name)
	checked := checkedMethod{
		impl:  fmt.Sprintf("impl %s %s", inst.trait.Name, inst.name()),
		trait: inst.trait.Name,
		name:  m.Name,
		line:  m.Line,
	}
	// The variables of the method's own get names that the impl does not use
	taken := map[string]bool{}
	for _, v := range inst.vars {
		taken[v.Rigid] = true
	}
	vars := map[string]types.Type{inst.trait.Param: inst.targetType()}
	for _, name := range method.scheme.Vars {
		if name == inst.trait.Param {
			continue
		}
		shown := name
		for i := 0; taken[shown] || shown != name && slices.Contains(method.scheme.Vars, shown); i++ {
			shown = types.Letters(i)
		}
		taken[shown] = true
		v := tc.rigid(shown)
		vars[name] = v
		checked.vars = append(checked.vars, v)
	}
	scheme := method.scheme
	scheme.Constraints = slices.DeleteFunc(slices.Clone(scheme.Constraints), func(c types.Constraint) bool {
		return c.Var == inst.trait.Param
	})
	want := tc.withVariables(scheme, vars)
	why := because{kind: becauseMethod, name: m.Name, of: checked.impl, whole: want}
	if err := tc.check(m.Body, expected{want, why}); err != nil {
		return err
	}
	if err := tc.finishFrame(); err != nil {
		return err
	}
	// Callers rely on nothing being created before a method has all arguments
	if given := parameters(m.Body); given < arrows(scheme.Ty) || given == 0 {
		if v := tc.sharedByUses(m.Body, want, given); v != nil {
			return errorAt(m.Line, "in %s, method '%s' starts an actor, or uses something that does, before it has all its arguments. Its uses would share that actor, which works with one type, but %s can be any type. Write out the parameters of '%s'",
				checked.impl, m.Name, v.Rigid, m.Name)
		}
	}
	tc.methods = append(tc.methods, checked)
	return nil
}

// rigid returns a variable that stands for any type, as written in a signature.
func (tc *checker) rigid(name string) *types.Var {
	v := tc.fresh()
	v.Rigid = name
	return v
}

// ---------------------------------------------------------------------------
// Type:member
// ---------------------------------------------------------------------------

// inferTypeMember finds the method that Type:member stands for: the one of the
// only trait that has a method with that name and an impl for the type.
func (tc *checker) inferTypeMember(e ast.TypeMember) (types.Type, error) {
	form := e.TypeName + ":" + e.Member
	info := tc.types[e.TypeName]
	if info == nil {
		return nil, errorAt(e.Line, "unknown type '%s' in '%s'%s", e.TypeName, form, didYouMean(e.TypeName, slices.Collect(maps.Keys(tc.types))))
	}
	if info.Kind == aliasType {
		return nil, errorAt(e.Line, "'%s' is a type alias — use the concrete type name in '%s'", e.TypeName, form)
	}
	var found, defining []string
	for name, trait := range tc.traits {
		if _, ok := trait.method(e.Member); !ok {
			continue
		}
		defining = append(defining, name)
		if tc.instances[instanceKey(name, e.TypeName)] != nil {
			found = append(found, name)
		}
	}
	sort.Strings(found)
	sort.Strings(defining)
	switch {
	case len(defining) == 0:
		return nil, errorAt(e.Line, "unknown member '%s' in '%s' — no trait in scope defines a method '%s'", e.Member, form, e.Member)
	case len(found) == 0:
		return nil, errorAt(e.Line, "no impl provides '%s' — trait %s defines '%s' but has no impl for type %s", form, strings.Join(defining, " or "), e.Member, e.TypeName)
	case len(found) > 1:
		last := len(found) - 1
		return nil, errorAt(e.Line, "'%s' is ambiguous — traits %s and %s both define '%s' with an impl for %s", form, strings.Join(found[:last], ", "), found[last], e.Member, e.TypeName)
	}
	method, _ := tc.traits[found[0]].method(e.Member)
	args := make([]types.Type, len(info.Params))
	for i := range args {
		args[i] = tc.fresh()
	}
	self := tc.fresh()
	vars := map[string]types.Type{tc.traits[found[0]].Param: self}
	for _, name := range method.scheme.Vars {
		if vars[name] == nil {
			vars[name] = tc.fresh()
		}
	}
	ty := tc.withVariables(method.scheme, vars)
	// The variable carries the trait, so this also checks what the impl needs
	target := info.applied(args)
	if c := tc.unify(self, target); c != nil {
		return nil, tc.explain(c, expected{ty: self}, target, e)
	}
	return ty, nil
}
