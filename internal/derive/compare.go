package derive

import (
	"slices"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// eq compares two values: for type T = A | B Int T it is
//
//	match x
//	    when A ->
//	        match y
//	            when A ->
//	                true
//	            when _ ->
//	                false
//	    when B a1 a2 ->
//	        match y
//	            when B b1 b2 ->
//	                a1 == b1 && a2 == b2
//	            when _ ->
//	                false
func (m *maker) eq(s Shape) core.Expr {
	if len(s.Ctors) == 0 { // there are no values
		return m.ignore(s, m.ignore(s, m.bool(true)))
	}
	x, y := m.variable("x", s.Ty), m.variable("y", s.Ty)
	arms := make([]core.Arm, len(s.Ctors))
	for i, c := range s.Ctors {
		as, bs := m.arguments("a", c), m.arguments("b", c)
		same := []core.Arm{{Pat: m.pattern(s, c, bs), Body: m.allEqual(s, as, bs)}}
		if len(s.Ctors) > 1 {
			same = append(same, m.otherwise(s.Ty, m.bool(false)))
		}
		arms[i] = core.Arm{Pat: m.pattern(s, c, as), Body: m.match(y, same...)}
	}
	return m.lambda(x, m.lambda(y, m.match(x, arms...)))
}

// allEqual compares arguments of a constructor. Those that have the type itself come last,
// because the call for the last one takes no stack.
func (m *maker) allEqual(s Shape, as, bs []variable) core.Expr {
	var order []int
	for _, self := range []bool{false, true} {
		for i, a := range as {
			if s.isSelf(a.ty) == self {
				order = append(order, i)
			}
		}
	}
	var all core.Expr
	for _, i := range slices.Backward(order) {
		equal := m.equal(m.use(as[i]), m.use(bs[i]))
		if all == nil {
			all = equal
		} else {
			all = m.ifElse(equal, all, m.bool(false))
		}
	}
	if all == nil {
		return m.bool(true)
	}
	return all
}

func (m *maker) equal(a, b core.Expr) core.Expr {
	return &core.Binary{Node: m.node(types.TBool), Op: "Eq", Left: a, Right: b, Evidence: m.evidence(m.prelude.Eq, a.Type())}
}

// compare orders two values. The first constructor comes before all others, and the last one
// after them. If there are more, it compares their positions. For
// type T = A | B Int T | C it is
//
//	match x
//	    when A ->
//	        match y
//	            when A ->
//	                EQ
//	            when _ ->
//	                LT
//	    when C ->
//	        match y
//	            when C ->
//	                EQ
//	            when _ ->
//	                GT
//	    when _ ->
//	        let
//	            i = match x when A -> 0 when B _ _ -> 1 when C -> 2
//	            j = match y when A -> 0 when B _ _ -> 1 when C -> 2
//	        in
//	        if i == j then
//	            match x
//	                when B a1 a2 ->
//	                    match y
//	                        when B b1 b2 ->
//	                            match compare a1 b1
//	                                when EQ ->
//	                                    compare a2 b2
//	                                when order ->
//	                                    order
//	        else
//	            compare i j
//
// This way its size grows with the number of constructors and not its square.
func (m *maker) compare(s Shape) core.Expr {
	if len(s.Ctors) == 0 { // there are no values
		return m.ignore(s, m.ignore(s, m.order(m.prelude.EQ)))
	}
	x, y := m.variable("x", s.Ty), m.variable("y", s.Ty)
	// same compares the arguments of a constructor, if both values have this one
	same := func(c Ctor, other ...core.Arm) core.Arm {
		as, bs := m.arguments("a", c), m.arguments("b", c)
		arms := append([]core.Arm{{Pat: m.pattern(s, c, bs), Body: m.inOrder(as, bs)}}, other...)
		return core.Arm{Pat: m.pattern(s, c, as), Body: m.match(y, arms...)}
	}
	last := len(s.Ctors) - 1
	var arms []core.Arm
	if last == 0 {
		arms = []core.Arm{same(s.Ctors[0])}
	} else {
		arms = []core.Arm{
			same(s.Ctors[0], m.otherwise(s.Ty, m.order(m.prelude.LT))),
			same(s.Ctors[last], m.otherwise(s.Ty, m.order(m.prelude.GT))),
		}
	}
	if last > 1 {
		between := s.Ctors[1:last]
		i, j := m.variable("i", types.TInt), m.variable("j", types.TInt)
		result := m.compared(i, j)
		if slices.ContainsFunc(between, func(c Ctor) bool { return len(c.Args) > 0 }) {
			inside := make([]core.Arm, len(between))
			for k, c := range between {
				inside[k] = same(c)
			}
			result = m.ifElse(m.equal(m.use(i), m.use(j)), m.match(x, inside...), result)
		}
		result = m.let(i, m.position(s, x), m.let(j, m.position(s, y), result, false), false)
		arms = append(arms, m.otherwise(s.Ty, result))
	}
	return m.lambda(x, m.lambda(y, m.match(x, arms...)))
}

// position returns the number of a value's constructor.
func (m *maker) position(s Shape, v variable) core.Expr {
	arms := make([]core.Arm, len(s.Ctors))
	for i, c := range s.Ctors {
		arms[i] = core.Arm{Pat: m.pattern(s, c, nil), Body: m.int(i)}
	}
	return m.match(v, arms...)
}

// inOrder compares arguments from left to right, until two differ.
func (m *maker) inOrder(as, bs []variable) core.Expr {
	if len(as) == 0 {
		return m.order(m.prelude.EQ)
	}
	first := m.compared(as[0], bs[0])
	if len(as) == 1 {
		return first
	}
	ordering := first.Type()
	other := m.variable("order", ordering)
	return &core.Match{Node: m.node(ordering), Scrutinee: first, Arms: []core.Arm{
		{Pat: &core.PCtor{Node: m.node(ordering), Sym: m.prelude.EQ}, Body: m.inOrder(as[1:], bs[1:])},
		{Pat: &core.PVar{Node: m.node(ordering), Sym: other.sym}, Body: m.use(other)},
	}}
}

// compared returns compare a b.
func (m *maker) compared(a, b variable) core.Expr {
	ty := types.TFun(a.ty, types.TFun(a.ty, types.TCon{Sym: m.prelude.LT.Owner}))
	method := &core.Var{Node: m.node(ty), Sym: m.prelude.Compare, Types: []types.Type{a.ty}, Evidence: []core.Evidence{m.evidence(m.prelude.Ord, a.ty)}}
	return m.call(method, m.use(a), m.use(b))
}

// order returns LT, EQ or GT.
func (m *maker) order(ctor *symbol.Symbol) core.Expr {
	return &core.Var{Node: m.node(types.TCon{Sym: ctor.Owner}), Sym: ctor}
}
