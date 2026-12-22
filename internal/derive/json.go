package derive

import (
	"fmt"
	"slices"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// Encode and Decode. docs/derive-spec.md says what the JSON looks like, and Std:Json.Decode has the
// functions that a derived decoder consists of.
//
// A value can become 500 lists and objects inside each other, and for each of them there are some
// functions that have not returned yet. In JavaScript these have to fit in about 1 MB of stack. There a
// function needs space for every variable in it, also for those in branches that it does not take. So
// for a type with much in it, the work is spread over several functions of which only one is active: see
// apart and chooses.

const (
	// manyParts is how many fields or arguments one function deals with
	manyParts = 16
	// manyArguments is how many arguments the constructors of a type can have together until each
	// constructor gets a function of its own
	manyArguments = 16
	// manyArms is how many constructors one function tells apart if they have many arguments
	manyArms = 32
)

// tag is the key that says which constructor an object is made with.
const tag = "$tag"

// withoutMaybe returns the type of what a field has if it is there. The second result is false if the
// field always has to be there. It has a Maybe if its declaration says so: the v of type Box a = { v : a }
// has none, whatever a is.
func (m *maker) withoutMaybe(c Ctor, i int) (types.Type, bool) {
	if con, ok := c.Args[i].(types.TCon); ok && c.Record && con.Sym == m.json.Maybe {
		return con.Args[0], true
	}
	return c.Args[i], false
}

// key returns what an argument of a constructor is called in an object.
func (c Ctor) key(i int) string {
	if c.Record {
		return c.Fields[i]
	}
	return fmt.Sprint(i)
}

// ---------------------------------------------------------------------------
// Types and names
// ---------------------------------------------------------------------------

func (m *maker) jsonType() types.Type { return types.TCon{Sym: m.json.Json} }

// pairs is the type of what is in an object.
func (m *maker) pairs() types.Type {
	return types.TList(types.TTuple([]types.Type{types.TString, m.jsonType()}))
}

// result is Result a DecodeError.
func (m *maker) result(a types.Type) types.Type {
	return types.TCon{Sym: m.json.Result, Args: []types.Type{a, types.TCon{Sym: m.json.DecodeError}}}
}

// global mentions something of another module. of is what its type parameters stand for.
func (m *maker) global(s *symbol.Symbol, of []types.Type, evidence []core.Evidence, params ...types.Type) core.Expr {
	ty := params[len(params)-1]
	for _, param := range slices.Backward(params[:len(params)-1]) {
		ty = types.TFun(param, ty)
	}
	return &core.Var{Node: m.node(ty), Sym: s, Types: of, Evidence: evidence}
}

// apart returns f x, where f has its own place on the stack: it is a function value that another function
// calls, so nothing makes it a part of the function that this is in.
func (m *maker) apart(f, x core.Expr) core.Expr {
	_, result, _ := types.SplitFun(f.Type())
	of := []types.Type{x.Type(), result}
	return m.call(m.global(m.json.Apart, of, nil, f.Type(), x.Type(), result), f, x)
}

// chooses returns the result of a match in which every arm has a function of its own that does the work:
//
//	let work =
//	    match value
//	        when A a1 a2 ->
//	            \_ -> ...
//	in work ()
//
// The function around it then needs one variable for the result of the match, however many arms it has.
func (m *maker) chooses(value variable, arms []core.Arm) core.Expr {
	result := arms[0].Body.Type()
	work := m.variable("work", types.TFun(types.TUnit, result))
	for i, arm := range arms {
		arms[i].Body = m.lambda(m.variable("_", types.TUnit), arm.Body)
	}
	return m.let(work, m.match(value, arms...), m.call(m.use(work), &core.Unit{Node: m.node(types.TUnit)}), false)
}

// choose returns the match, or chooses if the constructors of the type have many arguments. other is the
// result for a value that is not among some of the arms.
//
// Even chooses needs a little for each arm. So if there are very many, it first finds out in which part of
// them the right one is:
//
//	let group =
//	    match value
//	        when A _ _ ->
//	            0
//	        ...
//	in
//	match group
//	    when 0 ->
//	        a function that chooses among the first ones
func (m *maker) choose(s Shape, value variable, arms []core.Arm, other func() core.Expr) core.Expr {
	arguments := 0
	for _, c := range s.Ctors {
		arguments += len(c.Args)
	}
	if arguments <= manyArguments || len(arms) == 1 {
		return m.match(value, arms...)
	}
	if len(arms) <= manyArms {
		return m.chooses(value, arms)
	}
	group := m.variable("group", types.TInt)
	numbers := make([]core.Arm, len(arms))
	for i, arm := range arms {
		pat := arm.Pat
		if ctor, ok := pat.(*core.PCtor); ok {
			args := make([]core.Pattern, len(ctor.Args))
			for j, arg := range ctor.Args {
				args[j] = &core.PWild{Node: m.node(arg.Type())}
			}
			pat = &core.PCtor{Node: ctor.Node, Sym: ctor.Sym, Args: args}
		}
		numbers[i] = core.Arm{Pat: pat, Body: m.int(i / manyArms)}
	}
	var groups []core.Arm
	for part := range slices.Chunk(arms, manyArms) {
		pat := core.Pattern(&core.PInt{Node: m.node(types.TInt), Value: len(groups)})
		if len(groups)*manyArms+len(part) == len(arms) {
			pat = &core.PWild{Node: m.node(types.TInt)}
		}
		if _, isLast := part[len(part)-1].Pat.(*core.PWild); !isLast {
			part = append(slices.Clip(part), m.otherwise(value.ty, other()))
		}
		groups = append(groups, core.Arm{Pat: pat, Body: m.chooses(value, part)})
	}
	return m.let(group, m.match(value, numbers...), m.chooses(group, groups), false)
}

func (m *maker) int(i int) core.Expr { return &core.Int{Node: m.node(types.TInt), Value: i} }

// ---------------------------------------------------------------------------
// Encode
// ---------------------------------------------------------------------------

// encode makes JSON of a value. For type T = A | B Int T it is
//
//	match x
//	    when A ->
//	        JObj [("$tag", JStr "A")]
//	    when B a1 a2 ->
//	        JObj [("$tag", JStr "B"), ("0", encode a1), ("1", encode a2)]
//
// for a type of which no constructor has arguments
//
//	when A ->
//	    JStr "A"
//
// for type R = { x : Int, y : Maybe T }
//
//	JObj (("x", encode x.x) :: optional "y" x.y [])
//
// and for a tuple a JArr.
func (m *maker) encode(s Shape) core.Expr {
	x := m.variable("x", s.Ty)
	switch {
	case len(s.Ctors) == 0: // there are no values
		return m.ignore(s, m.null())
	case s.Ctors[0].Record:
		return m.lambda(x, m.object(m.fields(s.Ctors[0], func(i int) core.Expr {
			return &core.Access{Node: m.node(s.Ctors[0].Args[i]), Record: m.use(x), Field: s.Ctors[0].Fields[i]}
		})))
	}
	arms := make([]core.Arm, len(s.Ctors))
	for i, c := range s.Ctors {
		args := m.arguments("a", c)
		arms[i].Pat = m.pattern(s, c, args)
		switch {
		case c.Sym == nil:
			items := make([]core.Expr, len(args))
			for j, a := range args {
				items[j] = m.encoded(m.use(a))
			}
			ty := types.TList(m.jsonType())
			arms[i].Body = m.call(m.global(m.json.JArr, nil, nil, ty, m.jsonType()), &core.List{Node: m.node(ty), Items: items})
		case !s.hasArguments():
			arms[i].Body = m.string(c.Sym.Name)
		default:
			name := m.pair(tag, m.string(c.Sym.Name))
			arguments := m.fields(c, func(i int) core.Expr { return m.use(args[i]) })
			arms[i].Body = m.object(m.cons(name, arguments))
		}
	}
	return m.lambda(x, m.choose(s, x, arms, m.null))
}

// fields returns the list of what an object has for the arguments of a constructor.
func (m *maker) fields(c Ctor, value func(i int) core.Expr) core.Expr {
	// from puts those from one on in front of others
	from := func(start, end int, rest core.Expr) core.Expr {
		for i := end - 1; i >= start; i-- {
			if ty, isMaybe := m.withoutMaybe(c, i); isMaybe {
				evidence := []core.Evidence{m.evidence(m.json.Encode, ty)}
				optional := m.global(m.json.Optional, []types.Type{ty}, evidence, types.TString, c.Args[i], m.pairs(), m.pairs())
				rest = m.call(optional, m.text(c.key(i)), value(i), rest)
			} else {
				rest = m.cons(m.pair(c.key(i), m.encoded(value(i))), rest)
			}
		}
		return rest
	}
	all := core.Expr(&core.List{Node: m.node(m.pairs())})
	if len(c.Args) <= manyParts {
		return from(0, len(c.Args), all)
	}
	last := (len(c.Args) - 1) / manyParts * manyParts
	for start := last; start >= 0; start -= manyParts {
		rest := m.variable("rest", m.pairs())
		all = m.apart(m.lambda(rest, from(start, min(start+manyParts, len(c.Args)), m.use(rest))), all)
	}
	return all
}

func (m *maker) cons(head, tail core.Expr) core.Expr {
	return &core.Binary{Node: m.node(tail.Type()), Op: "Cons", Left: head, Right: tail}
}

func (m *maker) pair(key string, value core.Expr) core.Expr {
	return &core.Tuple{Node: m.node(types.TTuple([]types.Type{types.TString, m.jsonType()})), Items: []core.Expr{m.text(key), value}}
}

func (m *maker) null() core.Expr { return m.global(m.json.JNull, nil, nil, m.jsonType()) }

func (m *maker) string(s string) core.Expr {
	return m.call(m.global(m.json.JStr, nil, nil, types.TString, m.jsonType()), m.text(s))
}

func (m *maker) object(pairs core.Expr) core.Expr {
	return m.call(m.global(m.json.JObj, nil, nil, m.pairs(), m.jsonType()), pairs)
}

// encoded returns encode x.
func (m *maker) encoded(x core.Expr) core.Expr {
	ty := x.Type()
	return m.call(m.global(m.json.EncodeMethod, []types.Type{ty}, []core.Evidence{m.evidence(m.json.Encode, ty)}, ty, m.jsonType()), x)
}

// ---------------------------------------------------------------------------
// Decode
// ---------------------------------------------------------------------------

// decoder reads a value. For type T = A | B Int T it is
//
//	Decoder \json ->
//	    let name = tagOf json
//	    in
//	    match name
//	        when "A" ->
//	            Ok A
//	        when "B" ->
//	            Ok B |> part "0" json |> part "1" json
//	        when _ ->
//	            noneOf ["A", "B"] json
//
// for type R = { x : Int, y : Maybe T }
//
//	Decoder (\json -> Ok R |> part "x" json |> optionalPart "y" json)
//
// and for a pair
//
//	Decoder (\json -> exactly 2 json (\a b -> (a, b)) |> element 0 json |> element 1 json)
//
// It uses other decoders, and itself for a type that contains itself, only in the function. So
// making it does nothing.
func (m *maker) decoder(s Shape) core.Expr {
	json := m.variable("json", m.jsonType())
	var body core.Expr
	switch {
	case len(s.Ctors) > 0 && s.Ctors[0].Sym == nil:
		c := s.Ctors[0]
		args := m.arguments("a", c)
		items := make([]core.Expr, len(args))
		for i, a := range args {
			items[i] = m.use(a)
		}
		made := core.Expr(&core.Tuple{Node: m.node(s.Ty), Items: items})
		for _, a := range slices.Backward(args) {
			made = m.lambda(a, made)
		}
		exactly := m.global(m.json.Exactly, []types.Type{made.Type()}, nil, types.TInt, m.jsonType(), made.Type(), m.result(made.Type()))
		body = m.parts(c, json, m.call(exactly, m.int(len(args)), m.use(json), made))
	case len(s.Ctors) > 0 && s.Ctors[0].Record:
		body = m.parts(s.Ctors[0], json, m.ok(m.constructor(s, s.Ctors[0])))
	default:
		body = m.byTag(s, json)
	}
	read := m.lambda(json, body)
	ty := types.TCon{Sym: m.json.Decoder, Args: []types.Type{s.Ty}}
	return m.call(m.global(m.json.MakeDecoder, []types.Type{s.Ty}, nil, read.Type(), ty), read)
}

// byTag reads the values of a type with constructors.
func (m *maker) byTag(s Shape, json variable) core.Expr {
	var arms []core.Arm
	for _, c := range s.Ctors {
		arms = append(arms, core.Arm{
			Pat:  &core.PString{Node: m.node(types.TString), Value: c.Sym.Name},
			Body: m.parts(c, json, m.ok(m.constructor(s, c))),
		})
	}
	none := func() core.Expr {
		names := &core.List{Node: m.node(types.TList(types.TString))}
		for _, c := range s.Ctors {
			names.Items = append(names.Items, m.text(c.Sym.Name))
		}
		return m.call(m.global(m.json.NoneOf, []types.Type{s.Ty}, nil, names.Ty, json.ty, m.result(s.Ty)), names, m.use(json))
	}
	if len(arms) == 0 { // there are no values
		return none()
	}
	arms = append(arms, m.otherwise(types.TString, none()))
	name := m.variable("name", types.TString)
	return m.let(name, m.call(m.global(m.json.TagOf, nil, nil, json.ty, types.TString), m.use(json)), m.choose(s, name, arms, none), false)
}

// constructor mentions a constructor, which is a function if it has arguments.
func (m *maker) constructor(s Shape, c Ctor) core.Expr {
	return m.global(c.Sym, s.Ty.Args, nil, append(slices.Clip(c.Args), s.Ty)...)
}

func (m *maker) ok(x core.Expr) core.Expr {
	result := m.result(x.Type())
	return m.call(m.global(m.json.Ok, result.(types.TCon).Args, nil, x.Type(), result), x)
}

// parts gives a function in a Result the arguments of a constructor, one after the other.
func (m *maker) parts(c Ctor, json variable, made core.Expr) core.Expr {
	add := func(start int, made core.Expr) core.Expr {
		for i := start; i < min(start+manyParts, len(c.Args)); i++ {
			made = m.part(c, i, json, made)
		}
		return made
	}
	if len(c.Args) <= manyParts {
		return add(0, made)
	}
	for start := 0; start < len(c.Args); start += manyParts {
		before := m.variable("made", made.Type())
		made = m.apart(m.lambda(before, add(start, m.use(before))), made)
	}
	return made
}

func (m *maker) part(c Ctor, i int, json variable, made core.Expr) core.Expr {
	f := made.Type().(types.TCon).Args[0]
	_, rest, _ := types.SplitFun(f)
	ty, isMaybe := m.withoutMaybe(c, i)
	function, keyType, key := m.json.Part, types.Type(types.TString), m.text(c.key(i))
	switch {
	case isMaybe:
		function = m.json.OptionalPart
	case c.Sym == nil:
		function, keyType, key = m.json.Element, types.TInt, m.int(i)
	}
	evidence := []core.Evidence{m.evidence(m.json.Decode, ty)}
	return m.call(m.global(function, []types.Type{ty, rest}, evidence, keyType, json.ty, made.Type(), m.result(rest)), key, m.use(json), made)
}
