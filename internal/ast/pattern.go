package ast

import (
	"fmt"
	"strconv"
	"strings"
)

// PatternPrefix starts the names that the parser gives to the values of
// top-level patterns.
const PatternPrefix = "0pattern"

// PatternValue is what the parser calls the variable of a top-level pattern in the definition that takes it out.
const PatternValue = "_value"

// PatternNames returns the variables a pattern binds, from left to right. Each is there once.
func PatternNames(pat Pattern) []string {
	var names []string
	WalkVars(pat, func(v PVar) { names = append(names, v.Name) })
	return names
}

// WalkVars calls visit for the variables a pattern binds, from left to right. Of alternatives, it takes the first one,
// because all have the same variables.
func WalkVars(pat Pattern, visit func(PVar)) {
	switch p := pat.(type) {
	case PVar:
		visit(p)
	case PCons:
		WalkVars(p.Head, visit)
		WalkVars(p.Tail, visit)
	case PTuple:
		for _, sub := range p.Pats {
			WalkVars(sub, visit)
		}
	case PCtor:
		for _, sub := range p.Args {
			WalkVars(sub, visit)
		}
	case PRecord:
		for _, f := range p.Fields {
			WalkVars(f.Pat, visit)
		}
	case POr:
		WalkVars(p.Alts[0], visit)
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
			fields[i] = PRecordField{Name: f.Name, Pat: OnlyName(f.Pat, name, newName), At: f.At}
		}
		return PRecord{TypeName: p.TypeName, Fields: fields, At: p.At}
	case POr:
		return POr{Alts: only(p.Alts), At: p.At}
	}
	return pat
}

// PatternText returns a pattern the way that it is written, in one line.
func PatternText(pat Pattern) string {
	list := func(pats []Pattern, separator string, text func(Pattern) string) string {
		parts := make([]string, len(pats))
		for i, sub := range pats {
			parts[i] = text(sub)
		}
		return strings.Join(parts, separator)
	}
	switch p := pat.(type) {
	case PWild:
		return "_"
	case PUnit:
		return "()"
	case PVar:
		return p.Name
	case PInt:
		return strconv.Itoa(p.Value)
	case PFloat:
		text := fmt.Sprint(p.Value)
		if !strings.ContainsAny(text, ".e") {
			text += ".0"
		}
		return text
	case PString:
		return strconv.Quote(p.Value)
	case PBool:
		return strconv.FormatBool(p.Value)
	case PNil:
		return "[]"
	case PCons:
		items, tail := []Pattern{p.Head}, p.Tail
		for more, ok := tail.(PCons); ok; more, ok = tail.(PCons) {
			items, tail = append(items, more.Head), more.Tail
		}
		text := "[" + list(items, ", ", PatternPart)
		if _, all := tail.(PNil); !all {
			text += "|" + PatternPart(tail)
		}
		return text + "]"
	case PTuple:
		return "(" + list(p.Pats, ", ", PatternText) + ")"
	case PCtor:
		if len(p.Args) == 0 {
			return p.Name
		}
		return p.Name + " " + list(p.Args, " ", func(arg Pattern) string {
			if text := PatternPart(arg); text[0] != '-' {
				return text
			}
			return ParamText(arg)
		})
	case PRecord:
		fields := make([]string, len(p.Fields))
		for i, f := range p.Fields {
			fields[i] = f.Name + " = " + PatternText(f.Pat)
		}
		return p.TypeName + " { " + strings.Join(fields, ", ") + " }"
	case POr:
		return list(p.Alts, " | ", PatternText)
	}
	return "..."
}

// PatternPart returns a pattern the way that it is written in a list or as the argument of a constructor.
func PatternPart(pat Pattern) string {
	switch p := pat.(type) {
	case PRecord, POr:
		return ParamText(p)
	case PCtor:
		if len(p.Args) > 0 {
			return ParamText(p)
		}
	}
	return PatternText(pat)
}

// ParamText returns a pattern the way that it is written as a parameter, with parentheses.
func ParamText(pat Pattern) string {
	text := PatternText(pat)
	switch pat.(type) {
	case PWild, PVar, PUnit, PTuple:
		return text
	}
	return "(" + text + ")"
}
