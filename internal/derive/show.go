package derive

import (
	"slices"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// piece is a part of the text of a value: something fixed, or an argument of its constructor.
type piece struct {
	text     string
	argument *variable
}

// pieces returns what the text of a constructor with some arguments consists of.
func (m *maker) pieces(c Ctor, args []variable) []piece {
	start, between, end := "(", ", ", ")"
	if c.Record {
		start, end = c.Sym.Name+" { ", " }"
	} else if c.Sym != nil {
		start, between, end = c.Sym.Name+" ", " ", ""
	}
	if len(args) == 0 { // only a constructor can have none
		return []piece{{text: c.Sym.Name}}
	}
	var list []piece
	for i := range args {
		before := between
		if i == 0 {
			before = start
		}
		if c.Record {
			before += c.Fields[i] + " = "
		}
		list = append(list, piece{text: before}, piece{argument: &args[i]})
	}
	if end != "" {
		list = append(list, piece{text: end})
	}
	return list
}

// join returns the text that pieces make, as "${...}" does.
func (m *maker) join(pieces []piece) core.Expr {
	if len(pieces) == 1 && pieces[0].argument == nil {
		return m.text(pieces[0].text)
	}
	e := &core.Interp{Node: m.node(types.TString)}
	for _, p := range pieces {
		part, shown := m.text(p.text), core.Evidence(nil)
		if p.argument != nil {
			part = m.use(*p.argument)
			if !core.Equal(p.argument.ty, types.TString) {
				shown = m.evidence(m.prelude.Show, p.argument.ty)
			}
		}
		e.Parts, e.Shows = append(e.Parts, part), append(e.Shows, shown)
	}
	return e
}

func (m *maker) show(s Shape) core.Expr {
	x := m.variable("x", s.Ty)
	switch {
	case s.Ty.Sym == symbol.Fun:
		return m.ignore(s, m.text("<function>"))
	case len(s.Ctors) == 0:
		return m.ignore(s, m.text("<"+s.Ty.Sym.Name+">"))
	case s.containsItself():
		return m.lambda(x, m.showNested(s, x))
	}
	arms := make([]core.Arm, len(s.Ctors))
	for i, c := range s.Ctors {
		args := m.arguments("a", c)
		arms[i] = core.Arm{Pat: m.pattern(s, c, args), Body: m.join(m.pieces(c, args))}
	}
	return m.lambda(x, m.match(x, arms...))
}

// showNested shows a value of a type that contains itself. If show called itself for what is in
// a value, the text of something at the bottom would be copied once for each level. So this
// collects the texts first, the last one first. For type T = End | More T Int T it is
//
//	let rec texts done v =
//	    match v
//	        when End ->
//	            "End" :: done
//	        when More a b c ->
//	            let before = texts ("More " :: done) a
//	            in texts (" ${b} " :: before) c
//	in joinReversed "" (texts [] x)
//
// The call for the last argument is at the end, so a value that is long and not deep takes no
// stack. The let is there so that the arguments are shown from left to right.
func (m *maker) showNested(s Shape, x variable) core.Expr {
	list := types.TList(types.TString)
	texts := m.variable("texts", types.TFun(list, types.TFun(s.Ty, list)))
	done, v := m.variable("done", list), m.variable("v", s.Ty)
	arms := make([]core.Arm, len(s.Ctors))
	for i, c := range s.Ctors {
		args := m.arguments("a", c)
		result := m.use(done)
		var fixed []piece // what comes before the next argument that is texted here
		var names []variable
		var values []core.Expr // of the lets around result
		add := func() {
			if len(fixed) > 0 {
				if call, ok := result.(*core.App); ok {
					names, values = append(names, m.variable("before", list)), append(values, call)
					result = m.use(names[len(names)-1])
				}
				result = &core.Binary{Node: m.node(list), Op: "Cons", Left: m.join(fixed), Right: result}
			}
			fixed = nil
		}
		for _, p := range m.pieces(c, args) {
			if p.argument == nil || !s.isSelf(p.argument.ty) {
				fixed = append(fixed, p)
				continue
			}
			add()
			result = m.call(m.use(texts), result, m.use(*p.argument))
		}
		add()
		for j, name := range slices.Backward(names) {
			result = m.let(name, values[j], result, false)
		}
		arms[i] = core.Arm{Pat: m.pattern(s, c, args), Body: result}
	}
	join := &core.Var{Node: m.node(types.TFun(types.TString, types.TFun(list, types.TString))), Sym: m.prelude.JoinReversed}
	all := m.call(m.use(texts), &core.List{Node: m.node(list)}, m.use(x))
	return m.let(texts, m.lambda(done, m.lambda(v, m.match(v, arms...))), m.call(join, m.text(""), all), true)
}
