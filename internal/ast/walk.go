package ast

// Walk calls visit for an expression and then, if that returns true, for the
// expressions in it, from left to right. The body of a test and those of the
// methods of an impl count as parts of it.
func Walk(expr Expr, visit func(Expr) bool) {
	if expr == nil || !visit(expr) {
		return
	}
	all := func(exprs []Expr) {
		for _, e := range exprs {
			Walk(e, visit)
		}
	}
	switch e := expr.(type) {
	case UnaryMinus:
		Walk(e.Expr, visit)
	case Binop:
		Walk(e.Left, visit)
		Walk(e.Right, visit)
	case If:
		Walk(e.Cond, visit)
		Walk(e.ThenExpr, visit)
		Walk(e.ElseExpr, visit)
	case Let:
		Walk(e.Body, visit)
		Walk(e.InExpr, visit)
	case LetRec:
		for _, b := range e.Bindings {
			Walk(b.Body, visit)
		}
		Walk(e.InExpr, visit)
	case LetPat:
		Walk(e.Body, visit)
		Walk(e.InExpr, visit)
	case Do:
		Walk(e.Body, visit)
		Walk(e.InExpr, visit)
	case Bind:
		Walk(e.Body, visit)
		Walk(e.InExpr, visit)
	case Fun:
		Walk(e.Body, visit)
	case App:
		Walk(e.Func, visit)
		Walk(e.Arg, visit)
	case Match:
		Walk(e.Scrutinee, visit)
		for _, arm := range e.Arms {
			Walk(arm.Body, visit)
		}
	case ListLit:
		all(e.Items)
	case TupleLit:
		all(e.Items)
	case StringInterp:
		all(e.Parts)
	case TaggedTemplate:
		all(e.Values)
	case RecordCreate:
		for _, f := range e.Fields {
			Walk(f.Value, visit)
		}
	case FieldAccess:
		Walk(e.Record, visit)
	case RecordUpdate:
		Walk(e.Record, visit)
		for _, u := range e.Updates {
			Walk(u.Value, visit)
		}
	case Assert:
		Walk(e.Expr, visit)
	case ImplDecl:
		for _, m := range e.Methods {
			Walk(m.Body, visit)
		}
	case TestDecl:
		all(e.Body)
	}
}
