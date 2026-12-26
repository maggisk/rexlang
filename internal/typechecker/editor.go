package typechecker

import (
	"cmp"
	"maps"
	"strings"
	"unicode/utf8"

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file tells an editor the types of what is in a file. That also works for a program with errors, as far as it
// was checked: then a type can have variables of which nobody knows yet what they are.

// fieldNamed is a place that names a field of a record.
type fieldNamed struct {
	module *resolve.Module
	at     diag.Span
	record types.Type
	path   []string // the last one is the field, and the others lead to its record
}

func (tc *checker) noteField(at diag.Span, record types.Type, path ...string) {
	if tc.module.Source.Entry {
		tc.fieldsNamed = append(tc.fieldsNamed, fieldNamed{tc.module, at, record, path})
	}
}

// methodNamed is a place that names a method behind its type, as in Card:show.
type methodNamed struct {
	module *resolve.Module
	at     diag.Span
	sym    *symbol.Symbol
}

func (tc *checker) noteMethod(at diag.Span, s *symbol.Symbol) {
	if tc.module.Source.Entry {
		tc.methodsNamed = append(tc.methodsNamed, methodNamed{tc.module, at, s})
	}
}

// MethodsNamed returns the places in a module that name a method behind its type. Which one that is, only the checker
// finds out, so package resolve does not mention them.
func (r *Result) MethodsNamed(m *resolve.Module) []resolve.Mention {
	var mentions []resolve.Mention
	for _, n := range r.methods {
		if n.module == m {
			mentions = append(mentions, resolve.Mention{At: n.at, Sym: n.sym})
		}
	}
	return mentions
}

// notePath notes every part of the path in { model | user.name = "Ann" }.
func (tc *checker) notePath(at diag.Span, record types.Type, path []string) {
	if at.Line != at.EndLine || int(at.EndCol-at.Col) != utf8.RuneCountInString(strings.Join(path, ".")) {
		return // there are spaces or comments in it
	}
	for i := range path {
		at.EndCol = at.Col + int32(utf8.RuneCountInString(path[i]))
		tc.noteField(at, record, path[:i+1]...)
		at.Col = at.EndCol + 1
	}
}

// lastOf returns where the name stands that something ends with.
func lastOf(at diag.Span, name string) diag.Span {
	return diag.Span{Line: at.EndLine, Col: at.EndCol - int32(utf8.RuneCountInString(name)), EndLine: at.EndLine, EndCol: at.EndCol}
}

// keepLocals keeps the types of local names when a definition is finished.
func (tc *checker) keepLocals() {
	if !tc.module.Source.Entry {
		return
	}
	if tc.kept == nil {
		tc.kept = map[*symbol.Symbol]local{}
	}
	maps.Copy(tc.kept, tc.locals)
}

// TypeOf returns the type of a value for the reader of a module, or "" if it is not known.
func (r *Result) TypeOf(m *resolve.Module, s *symbol.Symbol) string {
	print := types.Printer{In: m.Names()}
	if b := cmp.Or(r.bindings[s], builtinValues[s]); b != nil {
		return print.Scheme(b.scheme)
	}
	l, ok := r.locals[s]
	switch {
	case !ok:
		return ""
	case l.binding != nil:
		return print.Scheme(l.binding.scheme)
	}
	return print.Type(known(l.ty))
}

// known returns a type without the variables that have become something else.
func known(ty types.Type) types.Type {
	return types.Map(ty, func(leaf types.Type) types.Type { return leaf })
}

// Field is a field of a record.
type Field struct {
	Name, Type string
	Of         *symbol.Symbol // the type of the record
	At         diag.Span      // the place that names it, or the zero Span
}

// FieldsNamed returns the places in a module that name a field, also where a type declares it.
func (r *Result) FieldsNamed(m *resolve.Module) []Field {
	var fields []Field
	for _, t := range m.Types {
		if info := r.types[t.Sym]; info.complete() {
			for i, f := range t.RecordFields {
				field := r.field(m, info, info.Ctors[0].Args, i)
				field.At = f.At
				fields = append(fields, field)
			}
		}
	}
	for _, f := range r.fields {
		if f.module != m {
			continue
		}
		last := len(f.path) - 1
		if info, args := r.record(m, f.record, f.path[:last]); info != nil {
			if i, ok := info.field(f.path[last]); ok {
				field := r.field(m, info, info.fieldTypes(args), i)
				field.At = f.at
				fields = append(fields, field)
			}
		}
	}
	return fields
}

// FieldsOf returns the fields of a value that is a record, or of the record in some of its fields: those of
// model.user.address for the path user, address.
func (r *Result) FieldsOf(m *resolve.Module, s *symbol.Symbol, path []string) []Field {
	var ty types.Type
	if b := r.bindings[s]; b != nil {
		ty = b.scheme.Ty
	} else if l, ok := r.locals[s]; ok && l.binding != nil {
		ty = l.binding.scheme.Ty
	} else if ok {
		ty = l.ty
	} else {
		return nil
	}
	info, args := r.record(m, ty, path)
	if info == nil {
		return nil
	}
	types := info.fieldTypes(args)
	fields := make([]Field, len(types))
	for i := range types {
		fields[i] = r.field(m, info, types, i)
	}
	return fields
}

// record returns the record type of a value, or of what a path of fields leads to in it, with its arguments. It is nil
// if there is none, or if it is opaque for the module.
func (r *Result) record(m *resolve.Module, ty types.Type, path []string) (*TypeInfo, []types.Type) {
	for {
		con, ok := known(ty).(types.TCon)
		if !ok {
			return nil, nil
		}
		info := r.types[con.Sym]
		if !info.complete() || info.Opaque && con.Sym.Module != m.ID {
			return nil, nil
		}
		if len(path) == 0 {
			return info, con.Args
		}
		i, ok := info.field(path[0])
		if !ok {
			return nil, nil
		}
		ty, path = info.fieldType(i, con.Args), path[1:]
	}
}

// complete reports whether this is a record type of which the types of all fields are known. They are not if one of them
// has a mistake.
func (t *TypeInfo) complete() bool {
	return t != nil && t.isRecord() && len(t.Ctors) == 1 && len(t.Ctors[0].Args) == len(t.Ctors[0].Fields)
}

func (t *TypeInfo) fieldTypes(args []types.Type) []types.Type {
	all := make([]types.Type, len(t.Ctors[0].Fields))
	for i := range all {
		all[i] = t.fieldType(i, args)
	}
	return all
}

func (r *Result) field(m *resolve.Module, info *TypeInfo, all []types.Type, i int) Field {
	return Field{Name: info.Ctors[0].Fields[i], Type: types.Printer{In: m.Names()}.Type(known(all[i])), Of: info.Sym}
}
