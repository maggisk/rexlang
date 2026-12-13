package derive

import (
	"fmt"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// maker makes the trees of one method. All of it has the same place in the source.
type maker struct {
	prelude  resolve.Prelude
	at       diag.Span
	evidence func(*symbol.Symbol, types.Type) core.Evidence
}

func (m *maker) node(ty types.Type) core.Node { return core.Node{Ty: ty, At: m.at} }

// variable is a local variable.
type variable struct {
	sym *symbol.Symbol
	ty  types.Type
}

func (m *maker) variable(name string, ty types.Type) variable {
	return variable{symbol.NewLocal(name, diag.Span{}), ty}
}

func (m *maker) use(v variable) core.Expr { return &core.Var{Node: m.node(v.ty), Sym: v.sym} }

// lambda returns \param -> body.
func (m *maker) lambda(param variable, body core.Expr) core.Expr {
	return &core.Lambda{Node: m.node(types.TFun(param.ty, body.Type())), Param: param.sym, Body: body}
}

// ignore returns \_ -> body, for a value of the type.
func (m *maker) ignore(s Shape, body core.Expr) core.Expr {
	return m.lambda(m.variable("_", s.Ty), body)
}

// call applies a function to arguments.
func (m *maker) call(f core.Expr, args ...core.Expr) core.Expr {
	for _, arg := range args {
		_, result, _ := types.SplitFun(f.Type())
		f = &core.App{Node: m.node(result), Func: f, Arg: arg}
	}
	return f
}

// let returns let name = value in body.
func (m *maker) let(name variable, value, body core.Expr, recursive bool) core.Expr {
	b := &core.Binding{Sym: name.sym, Scheme: types.Scheme{Ty: name.ty}, Body: value}
	return &core.Let{Node: m.node(body.Type()), Group: &core.Group{Bindings: []*core.Binding{b}, Recursive: recursive}, Body: body}
}

func (m *maker) text(s string) core.Expr {
	return &core.String{Node: m.node(types.TString), Value: s}
}

func (m *maker) bool(b bool) core.Expr { return &core.Bool{Node: m.node(types.TBool), Value: b} }

func (m *maker) int(n int) core.Expr { return &core.Int{Node: m.node(types.TInt), Value: n} }

func (m *maker) ifElse(cond, then, other core.Expr) core.Expr {
	return &core.If{Node: m.node(then.Type()), Cond: cond, Then: then, Else: other}
}

// ---------------------------------------------------------------------------
// Matching
// ---------------------------------------------------------------------------

// match returns a match. Its arms have the same type.
func (m *maker) match(value variable, arms ...core.Arm) core.Expr {
	return &core.Match{Node: m.node(arms[0].Body.Type()), Scrutinee: m.use(value), Arms: arms}
}

func (m *maker) otherwise(ty types.Type, body core.Expr) core.Arm {
	return core.Arm{Pat: m.wild(ty), Body: body}
}

func (m *maker) wild(ty types.Type) core.Pattern { return &core.PWild{Node: m.node(ty)} }

// arguments returns variables for the arguments of a constructor: a1, a2 and so on.
func (m *maker) arguments(name string, c Ctor) []variable {
	vars := make([]variable, len(c.Args))
	for i, ty := range c.Args {
		vars[i] = m.variable(fmt.Sprint(name, i+1), ty)
	}
	return vars
}

// pattern returns a pattern for the values of a constructor. Without variables for the
// arguments, it ignores them.
func (m *maker) pattern(s Shape, c Ctor, vars []variable) core.Pattern {
	args := make([]core.Pattern, len(c.Args))
	for i, ty := range c.Args {
		if vars == nil {
			args[i] = m.wild(ty)
		} else {
			args[i] = &core.PVar{Node: m.node(ty), Sym: vars[i].sym}
		}
	}
	switch {
	case c.Sym == nil:
		return &core.PTuple{Node: m.node(s.Ty), Items: args}
	case c.Record:
		fields := make([]core.PField, len(args))
		for i, arg := range args {
			fields[i] = core.PField{Name: c.Fields[i], Pat: arg}
		}
		return &core.PRecord{Node: m.node(s.Ty), Fields: fields}
	}
	return &core.PCtor{Node: m.node(s.Ty), Sym: c.Sym, Args: args}
}
