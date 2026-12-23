package typechecker

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// fieldUse is a field that is read from a record or updated. Which type the
// field has depends on the record. If several types have a field of that name
// and the type of the record is not known yet, the question waits until it is.
type fieldUse struct {
	record types.Type
	// The path has more than one part for an update such as { model | user.name =
	// "Ann" }. The types of the records are filled in once they are known.
	path []core.PathPart
	with []string // the fields that the same expression uses of the record
	ty   types.Type
	line int
	at   diag.Span
}

// useField works out the type of a field, now or later.
func (tc *checker) useField(use *fieldUse) error {
	done, err := tc.settleField(use)
	if err == nil && !done {
		tc.fields = append(tc.fields, use)
	}
	return diag.At(err, use.line, use.at)
}

// settleField works out the type of a field, if the record allows that now.
func (tc *checker) settleField(use *fieldUse) (done bool, err error) {
	v, unknown := tc.prune(use.record).(*types.Var)
	if unknown && v.Rigid != "" {
		return false, errorAt(0, "%s stands for any type, so it has no field '%s'", v.Rigid, use.path[0].Field)
	}
	if unknown {
		candidates := tc.recordsWith(use.with)
		switch len(candidates) {
		case 0:
			return false, tc.noRecordWith(use.with)
		case 1:
			if err := tc.isRecordOf(v, candidates[0]); err != nil {
				return false, err
			}
		default:
			return false, nil
		}
	}
	ty := use.record
	for i, part := range use.path {
		name := part.Field
		info, args, err := tc.recordType(ty, name)
		if err != nil {
			return false, err
		}
		index, ok := info.field(name)
		if !ok {
			return false, errorAt(0, "record '%s' has no field '%s'%s", tc.print.Symbols(info.Sym)[0], name, diag.DidYouMean(name, info.Ctors[0].Fields))
		}
		use.path[i].Record = ty
		ty = info.fieldType(index, args)
	}
	if c := tc.unify(use.ty, ty); c != nil {
		return false, tc.explain(c, expected{ty, because{kind: becauseField, name: pathText(use.path), of: tc.print.Type(use.record)}}, use.ty, nil)
	}
	return true, nil
}

// pathText returns a path the way the source has it.
func pathText(path []core.PathPart) string {
	names := make([]string, len(path))
	for i, part := range path {
		names[i] = part.Field
	}
	return strings.Join(names, ".")
}

// recordType returns which record type a type is, to use a field of it.
func (tc *checker) recordType(ty types.Type, field string) (*TypeInfo, []types.Type, error) {
	con, ok := tc.prune(ty).(types.TCon)
	if !ok {
		return nil, nil, errorAt(0, "cannot use the field '%s' of a value of unknown type. Add a signature that says which record it is", field)
	}
	info := tc.types[con.Sym]
	if info == nil || !info.isRecord() {
		return nil, nil, errorAt(0, "%s is not a record type, so it has no field '%s'", tc.print.Type(ty), field)
	}
	if tc.isClosed(info) {
		return nil, nil, errorAt(0, "the type %s is opaque: only the module that defines it can use its fields, such as '%s'", tc.print.Symbols(info.Sym)[0], field)
	}
	return info, con.Args, nil
}

// fieldType returns the type of a record's field, given the type arguments of
// the record.
func (t *TypeInfo) fieldType(index int, args []types.Type) types.Type {
	return types.Substitute(t.Ctors[0].Args[index], t.Params, args)
}

// isRecordOf decides that a variable is a record of the given type.
func (tc *checker) isRecordOf(v *types.Var, info *TypeInfo) error {
	args := make([]types.Type, len(info.Params))
	for i := range args {
		args[i] = tc.fresh()
	}
	ty := info.applied(args)
	if c := tc.unify(v, ty); c != nil {
		return tc.explain(c, expected{ty: ty}, v, nil)
	}
	return nil
}

// isClosed reports whether the module may not look inside a type.
func (tc *checker) isClosed(info *TypeInfo) bool {
	return info.Opaque && info.Sym.Module != tc.module.ID
}

// recordsWith returns the record types that have all the given fields, among
// those that the module has a name for: what a field means should not depend on
// types that it never mentions.
func (tc *checker) recordsWith(fields []string) []*TypeInfo {
	if tc.withField == nil {
		tc.withField = map[string][]*TypeInfo{}
		for _, s := range tc.typesInScope {
			if info := tc.types[s]; info.isRecord() && !tc.isClosed(info) {
				for _, f := range info.Ctors[0].Fields {
					tc.withField[f] = append(tc.withField[f], info)
				}
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(tc.withField[fields[0]]), func(info *TypeInfo) bool { return !info.hasFields(fields) })
}

func (t *TypeInfo) hasFields(fields []string) bool {
	return !slices.ContainsFunc(fields, func(f string) bool { _, ok := t.field(f); return !ok })
}

// noRecordWith explains that no type has some fields.
func (tc *checker) noRecordWith(fields []string) error {
	hint := ""
	for _, m := range tc.source.Modules {
		spelling := tc.module.Source.Spelling(m.Source)
		for _, d := range m.Types {
			if info := tc.types[d.Sym]; info != nil && d.Exported && !d.Opaque && info.isRecord() && info.hasFields(fields) && hint == "" && spelling != "" {
				hint = fmt.Sprintf(". If this is the %s of %s, say so in a signature, or import the type", d.Name, spelling)
			}
		}
	}
	return errorAt(0, "no record type has %s%s", fieldList(fields), hint)
}

// settleFields works out the types of fields that had to wait. At the end of a
// top-level definition, nothing more will be learned about the records.
func (tc *checker) settleFields(end bool) error {
	for len(tc.fields) > 0 {
		waiting := tc.fields
		tc.fields = nil
		for _, use := range waiting {
			if err := tc.useField(use); err != nil {
				return err
			}
		}
		if len(tc.fields) < len(waiting) {
			continue
		}
		if !end {
			// A definition further out has to decide, so these types are not
			// free for the current one to generalize
			for _, use := range tc.fields {
				tc.lower(use.record, tc.level)
				tc.lower(use.ty, tc.level)
			}
			return nil
		}
		if err := tc.combineFields(); err != nil {
			return err
		}
	}
	return nil
}

// combineFields looks for a record of which the fields that are used together
// allow a single type.
func (tc *checker) combineFields() error {
	with := map[types.Type][]string{}
	for _, use := range tc.fields {
		record := tc.prune(use.record)
		for _, f := range use.with {
			if !slices.Contains(with[record], f) {
				with[record] = append(with[record], f)
			}
		}
	}
	var unclear *fieldUse
	for _, use := range tc.fields {
		record := tc.prune(use.record)
		switch candidates := tc.recordsWith(with[record]); {
		case len(candidates) == 1:
			return diag.At(tc.isRecordOf(record.(*types.Var), candidates[0]), use.line, use.at)
		case len(candidates) == 0:
			return diag.At(tc.noRecordWith(with[record]), use.line, use.at)
		case unclear == nil:
			unclear = use
		}
	}
	candidates := tc.recordsWith(with[tc.prune(unclear.record)])
	symbols := make([]*symbol.Symbol, len(candidates))
	for i, info := range candidates {
		symbols[i] = info.Sym
	}
	return diag.At(errorAt(unclear.line, "ambiguous field '%s': the record types %s have it, and nothing says which one this is. Add a signature that does",
		unclear.path[0].Field, joinAnd(tc.print.Symbols(symbols...))), unclear.line, unclear.at)
}

func fieldList(fields []string) string {
	if len(fields) == 1 {
		return "field '" + fields[0] + "'"
	}
	return "all the fields " + strings.Join(fields, ", ")
}

// ---------------------------------------------------------------------------
// Expressions
// ---------------------------------------------------------------------------

func (tc *checker) inferFieldAccess(e ast.FieldAccess) (*core.Access, error) {
	tree, record, err := tc.infer(e.Record)
	if err != nil {
		return nil, err
	}
	use := &fieldUse{record: record, path: []core.PathPart{{Field: e.Field}}, with: []string{e.Field}, ty: tc.fresh(), line: e.Line, at: e.At}
	tc.noteField(lastOf(e.At, e.Field), record, e.Field)
	return &core.Access{Node: node(use.ty, e.At), Record: tree, Field: e.Field}, tc.useField(use)
}

func (tc *checker) checkRecordUpdate(expr ast.Expr, want expected) (core.Expr, error) {
	e := expr.(ast.RecordUpdate)
	tree, record, err := tc.infer(e.Record)
	if err != nil {
		return nil, err
	}
	// An update changes no types
	if err := tc.expect(expr, want, record); err != nil {
		return nil, err
	}
	var with []string
	for _, upd := range e.Updates {
		if !slices.Contains(with, upd.Path[0]) {
			with = append(with, upd.Path[0])
		}
	}
	changes := make([]core.Change, len(e.Updates))
	for i, upd := range e.Updates {
		path := make([]core.PathPart, len(upd.Path))
		for j, name := range upd.Path {
			path[j].Field = name
		}
		use := &fieldUse{record: record, path: path, with: with, ty: tc.fresh(), line: int(upd.At.Line), at: upd.At}
		tc.notePath(upd.At, record, upd.Path)
		if err := tc.useField(use); err != nil {
			return nil, err
		}
		why := because{kind: becauseField, name: pathText(path), of: "the record"}
		if info, _, err := tc.recordType(record, upd.Path[0]); err == nil {
			why.of = tc.print.Symbols(info.Sym)[0]
		}
		value, err := tc.check(upd.Value, expected{use.ty, why})
		if err != nil {
			return nil, err
		}
		changes[i] = core.Change{Path: path, Value: value}
	}
	return &core.Update{Node: node(record, e.At), Record: tree, Changes: changes}, nil
}

// namedRecord returns the type in Name { field = ... }, in an expression or a
// pattern, given its constructor.
func (tc *checker) namedRecord(name string, ctor *symbol.Symbol) (*TypeInfo, error) {
	info := tc.types[ctor.Owner]
	if !info.isRecord() {
		return nil, errorAt(0, "%s is not a record type, so it cannot be written with braces", name)
	}
	return info, nil
}

func (tc *checker) checkRecordCreate(expr ast.Expr, want expected) (core.Expr, error) {
	e := expr.(ast.RecordCreate)
	info, err := tc.namedRecord(e.TypeName, e.Sym)
	if err != nil {
		return nil, err
	}
	args := make([]types.Type, len(info.Params))
	for i := range args {
		args[i] = tc.fresh()
	}
	given := make([]string, 0, len(e.Fields))
	for _, f := range e.Fields {
		if _, ok := info.field(f.Name); !ok {
			return nil, diag.At(errorAt(0, "unknown field '%s' in %s%s", f.Name, e.TypeName, diag.DidYouMean(f.Name, info.Ctors[0].Fields)), int(f.At.Line), f.At)
		}
		if slices.Contains(given, f.Name) {
			return nil, diag.At(errorAt(0, "field '%s' is given twice in %s", f.Name, e.TypeName), int(f.At.Line), f.At)
		}
		given = append(given, f.Name)
	}
	for _, name := range info.Ctors[0].Fields {
		if !slices.Contains(given, name) {
			return nil, errorAt(0, "missing field '%s' in %s", name, e.TypeName)
		}
	}
	ty := info.applied(args)
	mismatch := tc.attempt(want.ty, ty)
	fields := make([]core.Field, len(e.Fields))
	for i, f := range e.Fields {
		tc.noteField(f.At, ty, f.Name)
		index, _ := info.field(f.Name)
		why := because{kind: becauseField, name: f.Name, of: e.TypeName}
		value, err := tc.check(f.Value, expected{info.fieldType(index, args), why})
		if err != nil {
			return nil, err
		}
		fields[i] = core.Field{Name: f.Name, Value: value}
	}
	if mismatch != nil {
		return nil, tc.explain(mismatch, want, ty, e)
	}
	return &core.Record{Node: node(ty, e.At), Fields: fields}, nil
}
