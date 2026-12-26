package codegen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
)

// This file translates pattern matching to Go.
//
// Each arm is a chain of ifs around its body. If the body of an arm does not return, something has
// to skip the arms after it: an else, or a break out of a block around all of them. The last arm is
// not tested, because it fits if no other does (ir.CMatch).
//
// If the arms ask which of several constructors, numbers or strings the value is, this becomes a
// switch. The arms for one constructor are in its case, with only what they say about the arguments
// left. If none of them may fit, the last arm for any value comes after the switch.

// mostTested is how many different things the arms of a match ask for at most without a switch.
const mostTested = 2

// emitMatch emits the arms of a match.
func (g *goGen) emitMatch(c ir.CMatch, to goDest) {
	var rows []goRow
	for _, arm := range c.Arms {
		rows = append(rows, goRow{parts: []goPart{{pat: arm.Pat}}, body: arm.Body})
		if fitsAll(arm.Pat, g.goTypes) { // and the arms after it never do
			break
		}
	}
	if !g.needsParts(rows, true) { // it makes no difference what the value is
		g.emitExpr(rows[0].body, to)
		return
	}
	value := goValue{ty: g.goType(ir.TypeOf(c.Scrutinee))}
	if v, ok := c.Scrutinee.(ir.AVar); ok && g.isVariable(v.Sym) && g.variables[v.Sym] == value.ty && !g.isKept(v.Sym) {
		value.code = g.value(v).code
	} else {
		value.code = g.fresh()
		g.w("var %s %s = %s", value.code, value.ty, g.as(c.Scrutinee, value.ty))
	}
	for i := range rows {
		rows[i].parts[0].value = value
		if p, ok := rows[i].parts[0].pat.(ir.PVar); ok {
			g.variables[p.Sym] = value.ty
			g.sameAs(p.Sym, c.Scrutinee)
		}
	}
	if cases, other, tested := g.cases(rows); tested > mostTested {
		g.emitSwitch(value, other, cases, to)
	} else {
		g.emitRows(rows, true, to, "")
	}
}

// goRow is an arm, and what still has to be found out about the value.
type goRow struct {
	parts []goPart
	body  ir.Expr
}

// goPart is a part of the value, and what the arm says about it.
type goPart struct {
	value goValue
	pat   ir.Pattern
}

// fitsAll reports whether a pattern fits whatever the value is.
func fitsAll(pat ir.Pattern, forms *goTypes) bool {
	all := func(pats []ir.Pattern) bool {
		return !slices.ContainsFunc(pats, func(p ir.Pattern) bool { return !fitsAll(p, forms) })
	}
	switch p := pat.(type) {
	case ir.PWild, ir.PVar, ir.PUnit:
		return true
	case ir.PTuple:
		return all(p.Pats)
	case ir.PCtor:
		return len(forms.ctors[p.Sym].of.ctors) == 1 && all(p.Args)
	case ir.PRecord:
		return !slices.ContainsFunc(p.Fields, func(f ir.PRecordField) bool { return !fitsAll(f.Pat, forms) })
	case ir.POr:
		return slices.ContainsFunc(p.Alts, func(alt ir.Pattern) bool { return fitsAll(alt, forms) })
	}
	return false
}

// bindsAny reports whether a pattern gives something a name that the arm uses.
func (g *goGen) bindsAny(pat ir.Pattern) bool {
	switch p := pat.(type) {
	case ir.PVar:
		return g.mentions[p.Sym] > 0
	case ir.PCons:
		return g.bindsAny(p.Head) || g.bindsAny(p.Tail)
	case ir.PTuple:
		return slices.ContainsFunc(p.Pats, g.bindsAny)
	case ir.PCtor:
		return slices.ContainsFunc(p.Args, g.bindsAny)
	case ir.PRecord:
		return slices.ContainsFunc(p.Fields, func(f ir.PRecordField) bool { return g.bindsAny(f.Pat) })
	}
	return false
}

// ---------------------------------------------------------------------------
// One arm after the other
// ---------------------------------------------------------------------------

// goPlan is how to find out if a row fits, and what its variables are.
type goPlan struct {
	levels []goLevel
	binds  []goBinding
}

// goLevel is an if, or only a statement if there are no conditions.
type goLevel struct {
	init       string
	conditions []string
}

type goBinding struct {
	sym   *symbol.Symbol
	value goValue
	ty    string // of the variable
}

func (p *goPlan) init(format string, args ...any) {
	p.levels = append(p.levels, goLevel{init: fmt.Sprintf(format, args...)})
}

func (p *goPlan) condition(format string, args ...any) {
	if len(p.levels) == 0 {
		p.levels = append(p.levels, goLevel{})
	}
	last := &p.levels[len(p.levels)-1]
	last.conditions = append(last.conditions, fmt.Sprintf(format, args...))
}

// ifs returns how many ifs the plan has.
func (p *goPlan) ifs() int {
	n := 0
	for _, l := range p.levels {
		if len(l.conditions) > 0 {
			n++
		}
	}
	return n
}

// emitRows emits the bodies of some rows, each behind its conditions. sure says that the last one fits
// if no other does. Otherwise the code goes on after the rows if none fits, and to the end if one did.
func (g *goGen) emitRows(rows []goRow, sure bool, to goDest, end string) {
	var plans []*goPlan
	several := false // some row needs more than one if
	for i, row := range rows {
		isLast := sure && i == len(rows)-1
		p := &goPlan{}
		for _, part := range row.parts {
			g.look(p, part, !isLast)
		}
		plans = append(plans, p)
		if p.ifs() == 0 { // what comes after this never fits
			break
		}
		several = several || len(p.levels) > 1
	}
	switch {
	case to.isReturn:
		for i, p := range plans {
			g.emitRow(rows[i], p, to, "")
		}
	case end == "" && several && len(plans) > 1:
		end = g.label("end")
		g.w("%s:", end)
		g.startBlock()
		for i, p := range plans {
			if i == len(plans)-1 {
				g.emitRow(rows[i], p, to, "")
			} else {
				g.emitRow(rows[i], p, to, end)
			}
		}
		g.endBlock()
	case end == "":
		for i, p := range plans {
			if i > 0 {
				g.indent--
			}
			switch {
			case p.ifs() > 0 && i == 0:
				g.w("if %s {", p.levels[0])
			case p.ifs() > 0:
				g.w("} else if %s {", p.levels[0])
			case i > 0:
				g.w("} else {")
			}
			if p.ifs() > 0 || i > 0 {
				g.indent++
			}
			if p.ifs() == 0 {
				for _, l := range p.levels {
					g.w("%s", l.init)
				}
			}
			g.emitFit(rows[i], p, to)
			if i == len(plans)-1 && (p.ifs() > 0 || i > 0) {
				g.indent--
				g.w("}")
			}
		}
	default:
		for i, p := range plans {
			g.emitRow(rows[i], p, to, end)
		}
	}
}

// String returns what stands between if and the brace.
func (l goLevel) String() string {
	text := strings.Join(l.conditions, " && ")
	if l.init != "" {
		text = l.init + "; " + text
	}
	return text
}

// emitRow emits one row. After the body, the code goes to the end if there is one.
func (g *goGen) emitRow(row goRow, p *goPlan, to goDest, end string) {
	for _, l := range p.levels {
		if len(l.conditions) == 0 {
			g.w("%s", l.init)
			continue
		}
		g.w("if %s {", l)
		g.indent++
	}
	g.emitFit(row, p, to)
	if end != "" {
		g.w("break %s", end)
	}
	for range p.ifs() {
		g.indent--
		g.w("}")
	}
}

// emitFit emits the body of a row that fits, with its variables.
func (g *goGen) emitFit(row goRow, p *goPlan, to goDest) {
	for _, b := range p.binds {
		g.define(b.sym, b.value, b.ty, false)
	}
	g.emitExpr(row.body, to)
}

// look adds what a part of the value has to be like, and what its variables are. If it is not tested,
// it is known to fit.
func (g *goGen) look(p *goPlan, part goPart, test bool) {
	if test = test && !fitsAll(part.pat, g.goTypes); !test && !g.bindsAny(part.pat) {
		return
	}
	value := part.value
	// opened returns the value as one of a struct or a pointer, for what is in it. That has a name of its
	// own, unless it is so large that Go should not copy it
	opened := func(ty string, fields int) string {
		switch {
		case value.ty == ty:
			return value.code
		case ty[0] != '*' && fields > mostFields:
			return value.as(ty)
		}
		name := g.fresh()
		p.init("%s := %s", name, value.as(ty))
		return name
	}
	switch pat := part.pat.(type) {
	case ir.PVar:
		p.binds = append(p.binds, goBinding{pat.Sym, value, g.goType(pat.Ty)})
	case ir.PInt:
		p.condition("%s == %d", value.as("int64"), pat.Value)
	case ir.PFloat:
		p.condition("%s == %g", value.as("float64"), pat.Value)
	case ir.PString:
		p.condition("%s == %q", value.as("string"), pat.Value)
	case ir.PBool:
		if pat.Value {
			p.condition("%s", value.as("bool"))
		} else {
			p.condition("!%s", value.as("bool"))
		}
	case ir.PNil:
		p.condition("%s == nil", value.as(goList))
	case ir.PCons:
		list := opened(goList, 2)
		if test {
			p.condition("%s != nil", list)
		}
		g.look(p, goPart{goValue{list + ".Head", goAny}, pat.Head}, test)
		g.look(p, goPart{goValue{list + ".Tail", goList}, pat.Tail}, test)
	case ir.PTuple:
		g.tuples[len(pat.Pats)] = true
		tuple := opened(goTupleName(len(pat.Pats)), len(pat.Pats))
		for i, item := range pat.Pats {
			g.look(p, goPart{goValue{fmt.Sprintf("%s.F%d", tuple, i), goAny}, item}, test)
		}
	case ir.PRecord:
		ctor := g.of[pat.Type].ctors[0]
		record := opened(ctor.value, len(ctor.fields))
		for _, f := range pat.Fields {
			field := ctor.field(f.Name)
			g.look(p, goPart{goValue{record + "." + field.name, field.ty}, f.Pat}, test)
		}
	case ir.PCtor:
		ctor := g.ctors[pat.Sym]
		switch {
		case ctor.of.kind == goNumber:
			p.condition("%s == %s", value.as(ctor.of.name), ctor.name)
			return
		case ctor.of.kind == goPointer:
			g.lookInside(p, opened(ctor.value, 0), ctor, pat, test)
			return
		}
		inside := slices.ContainsFunc(pat.Args, func(arg ir.Pattern) bool { return test && !fitsAll(arg, g.goTypes) || g.bindsAny(arg) })
		name := "_"
		if inside && (ctor.value[0] == '*' || len(ctor.fields) <= mostFields) {
			name = g.fresh()
		}
		if test {
			p.init("%s, ok := %s.(%s)", name, value.code, ctor.value)
			p.condition("ok")
		} else if name != "_" {
			p.init("%s := %s.(%s)", name, value.code, ctor.value)
		}
		if name == "_" {
			name = fmt.Sprintf("%s.(%s)", value.code, ctor.value)
		}
		g.lookInside(p, name, ctor, pat, test)
	case ir.POr: // it has no variables, so it is tested
		p.condition("%s", g.fitsOne(value, pat))
	}
}

// fitsOne returns the condition that a value fits one of several patterns.
func (g *goGen) fitsOne(value goValue, or ir.POr) string {
	conditions := make([]string, len(or.Alts))
	for i, alt := range or.Alts {
		conditions[i] = strings.Join(g.conditions(value, alt), " && ")
	}
	return "(" + strings.Join(conditions, " || ") + ")"
}

// conditions returns what has to be true for a value to fit a pattern that has no variables, as expressions. Each is
// only looked at if those before it are true.
func (g *goGen) conditions(value goValue, pat ir.Pattern) []string {
	if fitsAll(pat, g.goTypes) {
		return nil
	}
	is := func(format string, args ...any) []string { return []string{fmt.Sprintf(format, args...)} }
	all := func(parts []goPart) (conditions []string) {
		for _, part := range parts {
			conditions = append(conditions, g.conditions(part.value, part.pat)...)
		}
		return conditions
	}
	switch pat := pat.(type) {
	case ir.PInt:
		return is("%s == %d", value.as("int64"), pat.Value)
	case ir.PFloat:
		return is("%s == %g", value.as("float64"), pat.Value)
	case ir.PString:
		return is("%s == %q", value.as("string"), pat.Value)
	case ir.PBool:
		if pat.Value {
			return is("%s", value.as("bool"))
		}
		return is("!%s", value.as("bool"))
	case ir.PNil:
		return is("%s == nil", value.as(goList))
	case ir.PCons:
		list := value.as(goList)
		return append(is("%s != nil", list), all([]goPart{{goValue{list + ".Head", goAny}, pat.Head}, {goValue{list + ".Tail", goList}, pat.Tail}})...)
	case ir.PTuple:
		g.tuples[len(pat.Pats)] = true
		tuple := value.as(goTupleName(len(pat.Pats)))
		parts := make([]goPart, len(pat.Pats))
		for i, item := range pat.Pats {
			parts[i] = goPart{goValue{fmt.Sprintf("%s.F%d", tuple, i), goAny}, item}
		}
		return all(parts)
	case ir.PRecord:
		ctor := g.of[pat.Type].ctors[0]
		record := value.as(ctor.value)
		parts := make([]goPart, len(pat.Fields))
		for i, f := range pat.Fields {
			field := ctor.field(f.Name)
			parts[i] = goPart{goValue{record + "." + field.name, field.ty}, f.Pat}
		}
		return all(parts)
	case ir.PCtor:
		ctor := g.ctors[pat.Sym]
		switch ctor.of.kind {
		case goNumber:
			return is("%s == %s", value.as(ctor.of.name), ctor.name)
		case goPointer:
			return all(insideOf(value.as(ctor.value), ctor, pat))
		}
		return append(is("rexIs[%s](%s)", ctor.value, value.code), all(insideOf(fmt.Sprintf("%s.(%s)", value.code, ctor.value), ctor, pat))...)
	case ir.POr:
		return is("%s", g.fitsOne(value, pat))
	}
	panic(fmt.Sprintf("unknown pattern %T", pat))
}

// lookInside looks at the arguments of a constructor. value is the struct or a pointer to it.
func (g *goGen) lookInside(p *goPlan, value string, ctor *goCtor, pat ir.PCtor, test bool) {
	for _, part := range insideOf(value, ctor, pat) {
		g.look(p, part, test)
	}
}

func insideOf(value string, ctor *goCtor, pat ir.PCtor) []goPart {
	parts := make([]goPart, len(pat.Args))
	for i, arg := range pat.Args {
		parts[i] = goPart{goValue{value + "." + ctor.fields[i].name, ctor.fields[i].ty}, arg}
	}
	return parts
}

// ---------------------------------------------------------------------------
// Switches
// ---------------------------------------------------------------------------

// goCase has the rows for one constructor, number or string, or for several with one row for all of them.
type goCase struct {
	text string // what stands after the word case
	ctor *goCtor
	rows []goRow
	// name is what its rows call the struct, and needs says that they look at what is in there. isSure
	// says that one of the rows fits each value of the case
	name                     string
	needs, isSure, isDefault bool
}

// cases sorts the rows by what they ask for. other is the last one if that fits any value, and tested how
// many things they ask for. That is 0 if they do not just ask for one of several things. The rows still say
// something about the whole value.
func (g *goGen) cases(rows []goRow) (cases []*goCase, other []goRow, tested int) {
	byText := map[string]*goCase{}
	for i, row := range rows {
		switch pat := row.parts[0].pat.(type) {
		case ir.PWild, ir.PVar:
			if i < len(rows)-1 {
				panic("a row after one that always fits")
			}
			return cases, rows[i:], len(byText)
		case ir.POr:
			// They have a case for all of them. That is not possible if one is tested further, there or in
			// another row
			all := &goCase{rows: []goRow{row}}
			var texts []string
			for _, alt := range pat.Alts {
				c := g.caseFor(alt)
				if ctor, ok := alt.(ir.PCtor); c == nil || ok && slices.ContainsFunc(ctor.Args, func(arg ir.Pattern) bool { return !fitsAll(arg, g.goTypes) }) {
					return nil, nil, 0
				}
				switch before := byText[c.text]; {
				case before == nil:
					byText[c.text], all.ctor = all, c.ctor
					texts = append(texts, c.text)
				case before != all && !slices.ContainsFunc(before.rows, g.fitsInCase):
					return nil, nil, 0
				}
			}
			if len(texts) > 0 {
				all.text = strings.Join(texts, ", ")
				cases = append(cases, all)
			}
			continue
		}
		c := g.caseFor(row.parts[0].pat)
		if c == nil {
			return nil, nil, 0
		}
		switch before := byText[c.text]; {
		case before == nil:
			byText[c.text] = c
			cases = append(cases, c)
			c.rows = append(c.rows, row)
		case !before.isForSeveral(): // otherwise that one fits already
			before.rows = append(before.rows, row)
		}
	}
	return cases, nil, len(byText)
}

// isForSeveral reports whether a case is that of alternatives.
func (c *goCase) isForSeveral() bool {
	_, ok := c.rows[0].parts[0].pat.(ir.POr)
	return ok
}

// fitsInCase reports whether a row fits every value of its case.
func (g *goGen) fitsInCase(row goRow) bool {
	ctor, ok := row.parts[0].pat.(ir.PCtor)
	return !ok || !slices.ContainsFunc(ctor.Args, func(arg ir.Pattern) bool { return !fitsAll(arg, g.goTypes) })
}

// caseFor returns an empty case for the values that a pattern asks for, or nil if it is not that simple.
func (g *goGen) caseFor(pat ir.Pattern) *goCase {
	c := &goCase{}
	switch pat := pat.(type) {
	case ir.PInt:
		c.text = fmt.Sprint(pat.Value)
	case ir.PString:
		c.text = fmt.Sprintf("%q", pat.Value)
	case ir.PCtor:
		if c.ctor = g.ctors[pat.Sym]; len(c.ctor.of.ctors) == 1 {
			return nil
		}
		if c.text = c.ctor.value; c.ctor.of.kind == goNumber {
			c.text = c.ctor.name
		}
	default:
		return nil
	}
	return c
}

// emitSwitch emits rows that ask for one of several things. other has the row for any value, if there is one.
func (g *goGen) emitSwitch(value goValue, other []goRow, cases []*goCase, to goDest) {
	isType := cases[0].ctor != nil && cases[0].ctor.of.kind == goInterface

	// A case sees the struct of its constructor under this name, which the switch gives it. If there is
	// no row for any value, the last case is the default one, and has to ask for the struct itself
	name, falls, named := g.fresh(), false, false
	for i, c := range cases {
		if c.isDefault = len(other) == 0 && i == len(cases)-1; c.isDefault && isType {
			c.name = g.fresh()
		} else {
			c.name = name
		}
		for j, row := range c.rows {
			c.rows[j].parts = nil
			if _, ok := row.parts[0].pat.(ir.POr); c.ctor != nil && !ok {
				inside := c.name
				if c.ctor.value[0] != '*' && len(c.ctor.fields) > mostFields { // too large to copy it
					inside = fmt.Sprintf("%s.(%s)", value.code, c.ctor.value)
				}
				c.rows[j].parts = insideOf(inside, c.ctor, row.parts[0].pat.(ir.PCtor))
				c.needs = inside == c.name
			}
		}
		c.isSure = len(other) == 0 || slices.ContainsFunc(c.rows, g.fits)
		c.needs = c.needs && isType && g.needsParts(c.rows, c.isSure)
		falls = falls || !c.isSure
		named = named || c.needs && !c.isDefault
	}
	var end string
	if falls && !to.isReturn {
		end = g.label("end")
		g.w("%s:", end)
		g.startBlock()
	}
	switch {
	case named:
		g.w("switch %s := %s.(type) {", name, value.code)
	case isType:
		g.w("switch %s.(type) {", value.code)
	default:
		g.w("switch %s {", value.code)
	}
	for _, c := range cases {
		if c.isDefault {
			g.w("default:")
		} else {
			g.w("case %s:", c.text)
		}
		g.indent++
		if c.isDefault && c.needs {
			g.w("%s := %s.(%s)", c.name, value.code, c.ctor.value)
		}
		g.emitRows(c.rows, c.isSure, to, end)
		g.indent--
	}
	if len(other) > 0 && !falls {
		g.w("default:")
		g.indent++
		g.emitRows(other, true, to, "")
		g.indent--
	}
	g.w("}")
	if falls {
		g.emitRows(other, true, to, "")
	}
	if end != "" {
		g.endBlock()
	}
}

// fits reports whether a row fits whatever the parts are.
func (g *goGen) fits(row goRow) bool {
	return !slices.ContainsFunc(row.parts, func(p goPart) bool { return !fitsAll(p.pat, g.goTypes) })
}

// needsParts reports whether emitRows looks at the parts of the value.
func (g *goGen) needsParts(rows []goRow, sure bool) bool {
	for i, row := range rows {
		isLast := sure && i == len(rows)-1
		if slices.ContainsFunc(row.parts, func(p goPart) bool { return !isLast && !fitsAll(p.pat, g.goTypes) || g.bindsAny(p.pat) }) {
			return true
		}
		if g.fits(row) {
			break
		}
	}
	return false
}
