package ast

// PatternPrefix starts the names that the parser gives to the values of
// top-level patterns.
const PatternPrefix = "0pattern"

// PatternNames returns the variables a pattern binds, from left to right.
func PatternNames(pat Pattern) []string {
	var names []string
	walkNames(pat, func(name string) { names = append(names, name) })
	return names
}

func walkNames(pat Pattern, visit func(string)) {
	switch p := pat.(type) {
	case PVar:
		visit(p.Name)
	case PCons:
		walkNames(p.Head, visit)
		walkNames(p.Tail, visit)
	case PTuple:
		for _, sub := range p.Pats {
			walkNames(sub, visit)
		}
	case PCtor:
		for _, sub := range p.Args {
			walkNames(sub, visit)
		}
	case PRecord:
		for _, f := range p.Fields {
			walkNames(f.Pat, visit)
		}
	}
}

// OnlyName returns the pattern with one variable renamed and all others
// replaced by _.
func OnlyName(pat Pattern, name, newName string) Pattern {
	only := func(pats []Pattern) []Pattern {
		out := make([]Pattern, len(pats))
		for i, sub := range pats {
			out[i] = OnlyName(sub, name, newName)
		}
		return out
	}
	switch p := pat.(type) {
	case PVar:
		if p.Name != name {
			return PWild{At: p.At}
		}
		return PVar{Name: newName, At: p.At}
	case PCons:
		return PCons{Head: OnlyName(p.Head, name, newName), Tail: OnlyName(p.Tail, name, newName), At: p.At}
	case PTuple:
		return PTuple{Pats: only(p.Pats), At: p.At}
	case PCtor:
		return PCtor{Name: p.Name, Args: only(p.Args), At: p.At}
	case PRecord:
		fields := make([]PRecordField, len(p.Fields))
		for i, f := range p.Fields {
			fields[i] = PRecordField{Name: f.Name, Pat: OnlyName(f.Pat, name, newName)}
		}
		return PRecord{TypeName: p.TypeName, Fields: fields, At: p.At}
	}
	return pat
}
