package ast

import "github.com/maggisk/rexlang/internal/diag"

// LineOf returns the source line of an expression or declaration, or 0.
func LineOf(expr Expr) int {
	switch e := expr.(type) {
	case IntLit:
		return e.Line
	case FloatLit:
		return e.Line
	case StringLit:
		return e.Line
	case BoolLit:
		return e.Line
	case UnitLit:
		return e.Line
	case Var:
		return e.Line
	case DotAccess:
		return e.Line
	case TypeMember:
		return e.Line
	case If:
		return e.Line
	case Let:
		return e.Line
	case LetPat:
		return e.Line
	case LetRec:
		return e.Line
	case Do:
		return e.Line
	case Bind:
		return e.Line
	case Match:
		return e.Line
	case App:
		return e.Line
	case Binop:
		return e.Line
	case Fun:
		return e.Line
	case UnaryMinus:
		return e.Line
	case ListLit:
		return e.Line
	case TupleLit:
		return e.Line
	case RecordCreate:
		return e.Line
	case FieldAccess:
		return e.Line
	case RecordUpdate:
		return e.Line
	case StringInterp:
		return e.Line
	case TaggedTemplate:
		return e.Line
	case Assert:
		return e.Line
	case Import:
		return e.Line
	case Export:
		return e.Line
	case TypeDecl:
		return e.Line
	case TraitDecl:
		return e.Line
	case ImplDecl:
		return e.Line
	case TestDecl:
		return e.Line
	case TypeAnnotation:
		return e.Line
	case ExternalDecl:
		return e.Line
	case PlatformDecl:
		return e.Line
	}
	return 0
}

// PlaceOf returns all that an expression covers. It is the zero Span for a declaration, of which only the line is known.
func PlaceOf(expr Expr) diag.Span {
	switch e := expr.(type) {
	case IntLit:
		return e.At
	case FloatLit:
		return e.At
	case StringLit:
		return e.At
	case BoolLit:
		return e.At
	case UnitLit:
		return e.At
	case Var:
		return e.At
	case DotAccess:
		return e.At
	case TypeMember:
		return e.At
	case If:
		return e.At
	case Let:
		return e.At
	case LetPat:
		return e.At
	case LetRec:
		return e.At
	case Do:
		return e.At
	case Bind:
		return e.At
	case Match:
		return e.At
	case App:
		return e.At
	case Binop:
		return e.At
	case Fun:
		return e.At
	case UnaryMinus:
		return e.At
	case ListLit:
		return e.At
	case TupleLit:
		return e.At
	case RecordCreate:
		return e.At
	case FieldAccess:
		return e.At
	case RecordUpdate:
		return e.At
	case StringInterp:
		return e.At
	case TaggedTemplate:
		return e.At
	case Assert:
		return e.At
	}
	return diag.Span{}
}

// PatternPlace returns all that a pattern covers.
func PatternPlace(pat Pattern) diag.Span {
	switch p := pat.(type) {
	case PWild:
		return p.At
	case PUnit:
		return p.At
	case PVar:
		return p.At
	case PInt:
		return p.At
	case PFloat:
		return p.At
	case PString:
		return p.At
	case PBool:
		return p.At
	case PNil:
		return p.At
	case PCons:
		return p.At
	case PTuple:
		return p.At
	case PCtor:
		return p.At
	case PRecord:
		return p.At
	case POr:
		return p.At
	}
	return diag.Span{}
}
