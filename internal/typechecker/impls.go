package typechecker

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/derive"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// instance is an impl of a trait for a type. One impl covers the type with any
// arguments: impl Show (List a).
type instance struct {
	trait  *Trait
	target types.Target
	decl   ast.ImplDecl

	// needs lists what the type arguments have to satisfy. It follows from the
	// bodies of the methods: showing a list shows its elements. Until the end
	// of the module it is not known, and vars stands for the arguments in the
	// bodies. See requirements.go.
	needs []need
	vars  []*types.Var

	makesCells *cellSource // if some method can create cells. See binding

	// Only for a derived impl, see derive.go
	how     *derive.Trait
	home    *symbol.Module // the module that it belongs to
	pending bool           // it is not known yet what it needs
	made    bool           // it has its method

	tree     *core.Impl
	evidence *core.ByImpl // for a type without arguments. It is the same for all uses
}

// open reports whether needs is not complete yet.
func (inst *instance) open() bool { return inst.vars != nil || inst.pending }

// argument returns what stands for a type argument as long as that is so.
func (inst *instance) argument(i int) types.Type {
	if inst.vars != nil {
		return inst.vars[i]
	}
	return inst.tree.Scheme.Params[i]
}

type need struct {
	trait    *symbol.Symbol
	argument int
}

// name returns what to call the impl, such as Show Dice.
func (inst *instance) name() string { return inst.trait.Sym.Name + " " + inst.target.String() }

// ---------------------------------------------------------------------------
// Declaring
// ---------------------------------------------------------------------------

func (tc *checker) declareImpls(decls []ast.ImplDecl) {
	for _, d := range decls {
		if err := tc.declareImpl(d); err != nil {
			tc.fail(diag.AtLine(err, d.Line))
		}
	}
}

func (tc *checker) declareImpl(d ast.ImplDecl) error {
	if d.Trait == symbol.Num {
		return errorAt(0, "Num is built in and only covers the number types Int and Float, so it cannot have other impls")
	}
	trait := tc.traits[d.Trait]
	con, err := tc.implTarget(d)
	if err != nil {
		return err
	}
	target := con.Target()
	name := target.String()
	if !tc.canHold(d.Trait, target) {
		return tc.misplaced(d, con)
	}
	key := instanceKey{d.Trait, target}
	for _, other := range tc.impls {
		if (instanceKey{other.trait.Sym, other.target}) == key {
			return errorAt(0, "duplicate impl of %s for %s (the first one is at %s)", d.TraitName, name, tc.module.Source.LineFrom(d.Line, other.decl.Line))
		}
	}
	var given []string
	for _, m := range d.Methods {
		if _, ok := trait.method(m.Name); !ok {
			return errorAt(m.Line, "'%s' is not a method of trait %s, which has: %s", m.Name, d.TraitName, trait.methodNames())
		}
		if slices.Contains(given, m.Name) {
			return errorAt(m.Line, "impl %s %s defines '%s' twice", d.TraitName, name, m.Name)
		}
		given = append(given, m.Name)
	}
	var missing []string
	for _, m := range trait.Methods {
		if !slices.Contains(given, m.sym.Name) {
			missing = append(missing, m.sym.Name)
		}
	}
	if len(missing) > 0 {
		return errorAt(0, "impl %s %s is missing: %s", d.TraitName, name, strings.Join(missing, ", "))
	}
	inst := &instance{trait: trait, target: target, decl: d, needs: tc.needs[key]}
	inst.tree = &core.Impl{Trait: d.Trait, Target: target, Scheme: types.Scheme{Ty: con}, Methods: make([]*core.Binding, len(trait.Methods)), Line: d.Line}
	for _, arg := range con.Args {
		p := arg.(*types.Param)
		inst.tree.Scheme.Params = append(inst.tree.Scheme.Params, p)
		v := tc.rigid(p.Name)
		v.Level = 1 // that of the methods
		inst.vars = append(inst.vars, v)
	}
	tc.instances[key] = inst
	tc.impls = append(tc.impls, inst)
	return nil
}

// canHold reports whether the module can have an impl of a trait for a type.
func (tc *checker) canHold(trait *symbol.Symbol, target types.Target) bool {
	return trait.Module == tc.module.ID || target.Type.Module == tc.module.ID
}

// implTarget returns the type an impl is for. Impls are found by the name of
// the type alone, so one cannot be for a type with particular arguments.
func (tc *checker) implTarget(d ast.ImplDecl) (types.TCon, error) {
	fail := func(format string, args ...any) (types.TCon, error) {
		return types.TCon{}, errorAt(0, format, args...)
	}
	ty, err := tc.resolveType(d.TargetType, tc.anyVariable())
	if err != nil {
		return types.TCon{}, err
	}
	con, ok := ty.(types.TCon)
	if !ok || con.Sym == symbol.Fun {
		return fail("impl %s %s: an impl is for a type with a name, a list or a tuple", d.TraitName, tc.print.Type(ty))
	}
	if name, written := writtenType(d.TargetType); tc.types[written] != nil && tc.types[written].Kind == aliasType {
		if !tc.canHold(d.Trait, con.Target()) {
			err := diag.Of(tc.misplaced(d, con))
			return fail("%s is a type alias for %s. %s", name, tc.print.Type(con), upperFirst(err.Msg))
		}
		code := tc.print.Code()
		return fail("impl %s %s: %s is a type alias. Write the impl for the type it stands for: impl %s %s%s", d.TraitName, name, name, d.TraitName, code.Argument(generalized(con)), code.Imports("and import what it needs"))
	}
	for i, arg := range con.Args {
		if _, isVar := arg.(*types.Param); !isVar || slices.Contains(con.Args[:i], arg) {
			code := tc.print.Code()
			return fail("impl %s %s: an impl covers a type with any arguments, not only with those given here. Write: impl %s %s%s",
				d.TraitName, tc.print.Type(ty), d.TraitName, code.Argument(generalized(con)), code.Imports("and import what it needs"))
		}
	}
	return con, nil
}

// writtenType returns the type an impl is for as it is written, which can be an
// alias.
func writtenType(syntax ast.TySyntax) (string, *symbol.Symbol) {
	switch t := syntax.(type) {
	case ast.TyName:
		return t.Name, t.Sym
	case ast.TyApp:
		return t.Name, t.Sym
	}
	return "", nil
}

// targetType returns the type the impl is for, as its methods see it.
func (inst *instance) targetType() types.Type {
	args := make([]types.Type, len(inst.vars))
	for i, v := range inst.vars {
		args[i] = v
	}
	return types.TCon{Sym: inst.target.Type, Args: args}
}

// ---------------------------------------------------------------------------
// Checking
// ---------------------------------------------------------------------------

func (tc *checker) checkImplMethod(inst *instance, m ast.ImplMethod) error {
	tc.startFrame()
	tc.level = 1
	method, _ := inst.trait.method(m.Name)
	checked := checkedMethod{
		impl:   "impl " + inst.name(),
		trait:  inst.trait,
		method: method,
		line:   m.Line,
	}
	for _, v := range inst.vars {
		tc.around = append(tc.around, aroundVariable{is: v, impl: inst})
	}
	// The variables of the method's own get names that the impl does not use
	taken := map[string]bool{}
	for _, v := range inst.vars {
		taken[v.Rigid] = true
	}
	vars := []types.Type{inst.targetType()}
	own := []types.Type{inst.tree.Scheme.Ty}
	tree := &core.Binding{Sym: method.sym}
	for _, p := range method.scheme.Params[1:] {
		shown := p.Name
		for i := 0; taken[shown] || shown != p.Name && paramCalled(method.scheme.Params, shown) != nil; i++ {
			shown = types.Letters(i)
		}
		taken[shown] = true
		v := tc.rigid(shown)
		vars = append(vars, v)
		checked.vars, checked.params = append(checked.vars, v), append(checked.params, p)
		param := &types.Param{Name: shown}
		own = append(own, param)
		tree.Scheme.Params = append(tree.Scheme.Params, param)
	}
	tree.Scheme.Ty = types.Substitute(method.scheme.Ty, method.scheme.Params, own)
	for _, c := range evidenceFor(method.sym, method.scheme)[1:] {
		param := own[slices.Index(method.scheme.Params, c.Param)].(*types.Param)
		tree.Scheme.Constraints = append(tree.Scheme.Constraints, types.Constraint{Trait: c.Trait, Param: param})
	}
	want := tc.applied(method.scheme, vars)
	why := because{kind: becauseMethod, name: m.Name, of: checked.impl, whole: want}
	var err error
	if tree.Body, err = tc.check(m.Body, expected{want, why}); err != nil {
		return err
	}
	if use := tc.usesItself(inst, tree.Body); use != "" {
		tc.endless = append(tc.endless, endless{inst, m.Name, use, m.Line})
	}
	index := slices.IndexFunc(inst.trait.Methods, func(other traitMethod) bool { return other.sym == method.sym })
	checked.tree, inst.tree.Methods[index] = tree, tree
	if err := tc.finishFrame(); err != nil {
		return err
	}
	if v := tc.sharedByMethod(inst, m.Body, want); v != nil {
		return errorAt(m.Line, "in %s, method '%s' starts an actor, or uses something that does, before it has all its arguments. Its uses would share that actor, which works with one type, but %s can be any type. Write out the parameters of '%s'",
			checked.impl, m.Name, v.Rigid, m.Name)
	}
	if _, isFunction := m.Body.(ast.Fun); !isFunction && tc.cells != nil && !tc.isValue(m.Body) && !tc.doesNothing(m.Body) {
		shared := m.Name + "Of" + inst.target.Type.Name
		return errorAt(m.Line, "in %s, method '%s' is worked out again for each use, and each starts an actor of its own, because it is one, or something that uses one%s. To share one, start it in a definition, %s = ..., and write %s = %s here. If each use should have its own, give '%s' a parameter in the trait",
			checked.impl, m.Name, tc.cells.through(), shared, m.Name, shared, m.Name)
	}
	tc.methods = append(tc.methods, checked)
	return nil
}

// endless is a method of an impl that calls itself with the same values.
type endless struct {
	inst         *instance
	method, uses string // the name, and how the call is written
	line         int
}

// neverEnds reports one. That waits until the end of the module, when it is known whether the type
// would have an impl without this one.
func (tc *checker) neverEnds(e endless) error {
	advice := ""
	if tc.canDerive(instanceKey{e.inst.trait.Sym, e.inst.target}, tc.required) {
		advice = fmt.Sprintf(", or leave the impl out: then %s gets one that does that", e.inst.target)
	}
	return errorAt(e.line, "in impl %s, '%s' uses %s for the values that it gets, and that is this impl again, so it would never end. Use what is in the values%s",
		e.inst.name(), e.method, e.uses, advice)
}

// usesItself looks for a place in a method of Show, Eq or Ord that calls the same method for the same
// values: an operator, ${...}, or one of the functions that only call show. It returns how that is
// written, or "". Many of these were right as long as == looked at what is in values: eq a b = a == b.
//
// If the call has exactly the parameters, then it ends up at the same place again, wherever that is,
// but for functions in the method, which may never be called. If they are in another order, it can be a
// way to leave out cases, as in when _ -> b == a. Then that is only endless if it runs each time.
func (tc *checker) usesItself(inst *instance, body core.Expr) string {
	prelude, trait := tc.source.Prelude, inst.trait.Sym
	method := prelude.MethodOf(trait)
	if method == nil || core.ComparesDirectly("Eq", inst.tree.Scheme.Ty) { // those are written with the operators
		return ""
	}
	var params []*symbol.Symbol
	for lambda, ok := body.(*core.Lambda); ok; lambda, ok = body.(*core.Lambda) {
		params, body = append(params, lambda.Param), lambda.Body
	}
	var find func(expr core.Expr, always bool) string
	first := func(always bool, exprs ...core.Expr) string {
		for _, e := range exprs {
			if found := find(e, always); found != "" {
				return found
			}
		}
		return ""
	}
	// same reports whether these are the parameters
	same := func(always bool, args ...core.Expr) bool {
		if len(args) != len(params) {
			return false
		}
		for i, arg := range args {
			v, ok := arg.(*core.Var)
			if !ok || v.Sym != params[i] && !(always && slices.Contains(params, v.Sym)) {
				return false
			}
		}
		return true
	}
	find = func(expr core.Expr, always bool) string {
		switch e := expr.(type) {
		case *core.Binary:
			if tc.traitOfOperator(e.Op) == trait && same(always, e.Left, e.Right) {
				return "(" + ast.BinopSym[e.Op] + ")"
			}
		case *core.Interp:
			if trait == prelude.Show && slices.ContainsFunc(e.Parts, func(part core.Expr) bool { return same(always, part) }) {
				return "${...}"
			}
		case *core.App:
			head, args := core.Expr(e), []core.Expr(nil)
			for app, ok := head.(*core.App); ok; app, ok = head.(*core.App) {
				head, args = app.Func, append([]core.Expr{app.Arg}, args...)
			}
			if f, ok := head.(*core.Var); ok && (f.Sym == method || trait == prelude.Show && onlyShows(f.Sym)) && same(always, args...) {
				return "'" + f.Sym.Name + "'"
			}
			return first(always, append(args, head)...)
		case *core.If:
			return cmp.Or(find(e.Cond, always), first(false, e.Then, e.Else))
		case *core.Match:
			if found := find(e.Scrutinee, always); found != "" {
				return found
			}
			for _, arm := range e.Arms {
				if found := find(arm.Body, always && len(e.Arms) == 1); found != "" {
					return found
				}
			}
			return ""
		case *core.Let:
			for _, b := range e.Group.Bindings {
				if found := find(b.Body, always); found != "" {
					return found
				}
			}
			return find(e.Body, always)
		case *core.Lambda:
			return ""
		}
		found := "" // in the parts of anything else, which are all worked out
		core.Walk(expr, func(e core.Expr) bool {
			if e != expr && found == "" {
				found = find(e, always)
			}
			return e == expr
		})
		return found
	}
	return find(body, true)
}

// onlyShows reports whether a function of the standard library is nothing but show, apart from what
// else it does.
func onlyShows(s *symbol.Symbol) bool {
	return s.IsStd("String", "toString") || s.IsStd("IO", "print") || s.IsStd("IO", "println")
}

// rigid returns a variable that stands for any type, as written in a signature.
func (tc *checker) rigid(name string) *types.Var {
	v := tc.fresh()
	v.Rigid = name
	return v
}

// exampleOfMember returns an example of Type:member for a method, for a type that
// has an impl, with the import that it may need. It prefers one without. If there is
// no example, it returns "". If types of the module have derived impls, it is the first of them.
func (tc *checker) exampleOfMember(method *symbol.Symbol) string {
	if tc.derivation(method.Owner) != nil {
		for _, d := range tc.module.Types {
			if len(d.Params) == 0 && tc.types[d.Sym].Kind != aliasType && tc.hasImpl(method.Owner, types.TCon{Sym: d.Sym}) {
				return fmt.Sprintf(", such as %s:%s", d.Name, method.Name)
			}
		}
	}
	best, needsImport := "", true
	for key, inst := range tc.instances {
		if key.trait != method.Owner || len(inst.tree.Scheme.Params) > 0 { // that needs more than the type
			continue
		}
		code := tc.print.Code()
		example := fmt.Sprintf(", such as %s:%s", code.FullName(key.target.Type), method.Name)
		imports := code.Imports("and import what it needs")
		if len(code.Nameless()) > 0 || imports != "" && !needsImport {
			continue
		}
		example += imports
		if better := imports == "" && needsImport; best == "" || better || example < best {
			best, needsImport = example, imports != ""
		}
	}
	return best
}

// exampleOfUse says how to use something at a type of which a part is not known. In
// encode [], nothing says what is in the list, and the impl of encode for lists has to
// know. The example is for a type that has all impls which are needed.
func (tc *checker) exampleOfUse(at *core.Var) string {
	names := tc.module.Names() // of the top level, also for something in a test
	uses := names.Alias(at.Sym)
	if names.Meaning(at.Sym.Kind, at.Sym.Name) == at.Sym {
		uses = at.Sym.Name
	}
	if uses == "" || len(paramsIn(at.Ty)) > 0 {
		return sayItInASignature
	}
	best, needsImport := "", true
	scheme := tc.lookup(at.Sym).scheme
	for s, info := range tc.types {
		if len(info.Params) > 0 || s == symbol.Never {
			continue
		}
		known := func(ty types.Type) types.Type {
			return withoutNever(ty, func() types.Type { return types.TCon{Sym: s} })
		}
		if slices.ContainsFunc(scheme.Constraints, func(c types.Constraint) bool {
			return !tc.hasImpl(c.Trait, known(at.Types[slices.Index(scheme.Params, c.Param)]))
		}) {
			continue
		}
		code, name := types.Printer{In: names}.Code(), at.Sym.Name+s.Name
		example := fmt.Sprintf(":\n\n    %s : %s\n    %s = %s", name, code.Type(known(at.Ty)), name, uses)
		imports := code.Imports("and import what it needs")
		if len(code.Nameless()) > 0 || imports != "" && !needsImport || names.Meaning(symbol.Value, name) != nil {
			continue
		}
		example += imports
		if better := imports == "" && needsImport; best == "" || better || example < best {
			best, needsImport = example, imports != ""
		}
	}
	if best == "" {
		return sayItInASignature
	}
	return ". Say it in a definition at top level and use that here, such as" + best
}

// hasImpl reports whether a type without variables has an impl of a trait.
func (tc *checker) hasImpl(trait *symbol.Symbol, ty types.Type) bool {
	if len(tc.solveRequirements([]requirement{{trait: trait, ty: ty}}).lacking()) > 0 {
		return false
	}
	con, ok := ty.(types.TCon)
	return !ok || trait == symbol.Num || con.Sym == symbol.Never || tc.closed(tc.instance(trait, con.Target()), ty, 0) == nil
}

// ---------------------------------------------------------------------------
// Type:member
// ---------------------------------------------------------------------------

// methodOf finds the method that Type:member stands for: the one of the only trait
// that has a method with that name and an impl for the type. For Card:decode that is decoder of the
// trait Decode, and isDecode is true: it is decodeString Card:decoder. But if somebody wrote a trait that
// has a method called decode, and an impl of it for the type, it is that one.
func (tc *checker) methodOf(e ast.TypeMember) (method traitMethod, isDecode bool, err error) {
	form := e.TypeName + ":" + e.Member
	if e.Member == "decode" && tc.traits[tc.source.Json.Decode] != nil && !tc.hasMethod(e.Sym, e.Member) {
		e.Member, isDecode = "decoder", true
	}
	if tc.types[e.Sym].Kind == aliasType {
		return method, false, errorAt(e.Line, "'%s' is a type alias — use the concrete type name in '%s'", e.TypeName, form)
	}
	var providing, defining []*symbol.Symbol
	written := false
	for s, trait := range tc.traits {
		if _, ok := trait.method(e.Member); !ok || tc.hides(s) {
			continue
		}
		defining = append(defining, s)
		if inst := tc.instance(s, types.Target{Type: e.Sym}); inst != nil {
			providing = append(providing, s)
			written = written || inst.how == nil
		}
	}
	if written {
		// What somebody wrote for the type comes before what it has anyway
		providing = slices.DeleteFunc(providing, func(s *symbol.Symbol) bool { return tc.instance(s, types.Target{Type: e.Sym}).how != nil })
	}
	if len(providing) > 1 {
		// A trait that the module knows by name comes before one that it only has
		// to do with because of what it imports
		named := func(s *symbol.Symbol) bool {
			return tc.print.In.Meaning(symbol.Trait, s.Name) == s || tc.print.In.Alias(s) != ""
		}
		if slices.ContainsFunc(providing, named) {
			providing = slices.DeleteFunc(providing, func(s *symbol.Symbol) bool { return !named(s) })
		}
	}
	slices.SortFunc(providing, compareSymbols)
	slices.SortFunc(defining, compareSymbols)
	switch {
	case len(defining) == 0:
		return method, false, errorAt(e.Line, "unknown member '%s' in '%s' — no trait in scope defines a method '%s'", e.Member, form, e.Member)
	case len(providing) == 0:
		return method, false, errorAt(e.Line, "no impl provides '%s' — trait %s defines '%s' but has no impl for type %s", form, strings.Join(tc.print.Symbols(defining...), " or "), e.Member, e.TypeName)
	case len(providing) > 1:
		return method, false, errorAt(e.Line, "'%s' is ambiguous — traits %s both define '%s' with an impl for %s", form, joinAnd(tc.print.Symbols(providing...)), e.Member, e.TypeName)
	}
	method, _ = tc.traits[providing[0]].method(e.Member)
	return method, isDecode, nil
}

// hides reports whether the module has another trait with the name of one, so that Type:member does not
// mean this one. Std:Json.Decode is loaded for Card:decode without an import, so its trait has no name.
func (tc *checker) hides(trait *symbol.Symbol) bool {
	return trait != tc.source.Json.Decode && tc.module.Hides(trait)
}

// hasMethod reports whether some trait has a method with that name and an impl for the type.
func (tc *checker) hasMethod(of *symbol.Symbol, name string) bool {
	for s, trait := range tc.traits {
		if _, ok := trait.method(name); ok && !tc.hides(s) && tc.instance(s, types.Target{Type: of}) != nil {
			return true
		}
	}
	return false
}

// inferTypeMember returns Type:member as a mention of the method, with the type as it
// is written.
func (tc *checker) inferTypeMember(e ast.TypeMember) (core.Expr, error) {
	method, isDecode, err := tc.methodOf(e)
	if err != nil {
		return nil, err
	}
	if !isDecode {
		tc.noteMethod(lastOf(e.At, e.Member), method.sym)
	}
	info := tc.types[e.Sym]
	args := make([]types.Type, len(info.Params))
	for i := range args {
		args[i] = tc.fresh()
	}
	ty, vars := tc.instantiate(tc.bindings[method.sym])
	// The variable carries the trait, so this also checks what the impl needs
	self, target := vars[0], info.applied(args)
	if c := tc.unify(self, target); c != nil {
		return nil, tc.explain(c, expected{ty: self}, target, e)
	}
	tc.mentionsTrait(method.sym.Owner)
	member := &core.Var{Node: node(ty, e.At), Sym: method.sym, Types: vars, ByType: true}
	if !isDecode {
		return member, nil
	}
	decodeString := tc.use(tc.source.Json.DecodeString, e.At)
	_, result, _ := types.SplitFun(decodeString.Ty)
	if c := tc.unify(decodeString.Ty, types.TFun(ty, result)); c != nil {
		return nil, tc.explain(c, expected{ty: decodeString.Ty}, ty, e)
	}
	return &core.App{Node: node(result, e.At), Func: decodeString, Arg: member}, nil
}
