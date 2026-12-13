package derive

import (
	"slices"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// fewCtors is how many constructors a type has at most for which eq looks at the one of x and then
// at that of y. This is the fastest way for few of them. The time for more should not grow with their
// number.
const fewCtors = 3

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
//
// With more constructors, or if none has arguments, it first asks if both values have the same one.
// Then only those with arguments have an arm, and the rest is true.
func (m *maker) eq(s Shape) core.Expr {
	if len(s.Ctors) == 0 { // there are no values
		return m.ignore(s, m.ignore(s, m.bool(true)))
	}
	x, y := m.variable("x", s.Ty), m.variable("y", s.Ty)
	if len(s.Ctors) == 1 || len(s.Ctors) <= fewCtors && s.hasArguments() {
		arms := make([]core.Arm, len(s.Ctors))
		for i, c := range s.Ctors {
			arms[i] = m.bothArguments(s, c, y, m.allEqual, m.no)
		}
		return m.lambda(x, m.lambda(y, m.match(x, arms...)))
	}
	same := m.sameArguments(s, x, y, m.allEqual, m.yes)
	return m.lambda(x, m.lambda(y, m.ifElse(m.sameCtor(x, y), same, m.bool(false))))
}

// bothArguments returns an arm for the values of a constructor that compares their arguments with
// those of y. If y has another constructor, the result is other.
func (m *maker) bothArguments(s Shape, c Ctor, y variable, compare func(s Shape, as, bs []variable) core.Expr, other func() core.Expr) core.Arm {
	as, bs := m.arguments("a", c), m.arguments("b", c)
	arms := []core.Arm{{Pat: m.pattern(s, c, bs), Body: compare(s, as, bs)}}
	if len(s.Ctors) > 1 {
		arms = append(arms, m.otherwise(s.Ty, other()))
	}
	return core.Arm{Pat: m.pattern(s, c, as), Body: m.match(y, arms...)}
}

// sameArguments compares the arguments of two values that have the same constructor. If it has none,
// the result is none.
func (m *maker) sameArguments(s Shape, x, y variable, compare func(s Shape, as, bs []variable) core.Expr, none func() core.Expr) core.Expr {
	var arms []core.Arm
	for _, c := range s.Ctors {
		if len(c.Args) > 0 {
			arms = append(arms, m.bothArguments(s, c, y, compare, none)) // y has no other one
		}
	}
	if len(arms) == 0 {
		return none()
	}
	if len(arms) < len(s.Ctors) {
		arms = append(arms, m.otherwise(s.Ty, none()))
	}
	return m.match(x, arms...)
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

// compare orders two values. The one with the constructor that comes first is less. For
// type T = A | B Int T it is
//
//	match x
//	    when A ->
//	        match y
//	            when A ->
//	                EQ
//	            when _ ->
//	                LT
//	    when B a1 a2 ->
//	        match y
//	            when B b1 b2 ->
//	                match compare a1 b1
//	                    when EQ ->
//	                        compare a2 b2
//	                    when order ->
//	                        order
//	            when _ ->
//	                GT
//
// With more constructors, it compares the arguments if both values have the same one, and
// otherwise the positions of the constructors.
func (m *maker) compare(s Shape) core.Expr {
	if len(s.Ctors) == 0 { // there are no values
		return m.ignore(s, m.ignore(s, m.order(m.prelude.EQ)))
	}
	x, y := m.variable("x", s.Ty), m.variable("y", s.Ty)
	if len(s.Ctors) <= 2 {
		arms := []core.Arm{m.bothArguments(s, s.Ctors[0], y, m.inOrder, m.less)}
		if len(s.Ctors) == 2 {
			arms = append(arms, m.bothArguments(s, s.Ctors[1], y, m.inOrder, m.greater))
		}
		return m.lambda(x, m.lambda(y, m.match(x, arms...)))
	}
	i, j := m.variable("i", types.TInt), m.variable("j", types.TInt)
	result := m.let(i, m.position(x), m.let(j, m.position(y), m.compared(i, j), false), false)
	if s.hasArguments() {
		result = m.ifElse(m.sameCtor(x, y), m.sameArguments(s, x, y, m.inOrder, m.same), result)
	}
	return m.lambda(x, m.lambda(y, result))
}

func (m *maker) position(v variable) core.Expr {
	return &core.Position{Node: m.node(types.TInt), Value: m.use(v)}
}

func (m *maker) sameCtor(x, y variable) core.Expr {
	return &core.SameCtor{Node: m.node(types.TBool), Left: m.use(x), Right: m.use(y)}
}

// inOrder compares arguments from left to right, until two differ.
func (m *maker) inOrder(s Shape, as, bs []variable) core.Expr {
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
		{Pat: &core.PCtor{Node: m.node(ordering), Sym: m.prelude.EQ}, Body: m.inOrder(s, as[1:], bs[1:])},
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

// The answers, each time a new expression.
func (m *maker) yes() core.Expr     { return m.bool(true) }
func (m *maker) no() core.Expr      { return m.bool(false) }
func (m *maker) less() core.Expr    { return m.order(m.prelude.LT) }
func (m *maker) same() core.Expr    { return m.order(m.prelude.EQ) }
func (m *maker) greater() core.Expr { return m.order(m.prelude.GT) }
