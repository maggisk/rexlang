package typechecker

import "github.com/maggisk/rexlang/internal/types"

// usage says how the values of a type depend on one of its type arguments. The
// bits combine.
type usage uint8

const (
	gives usage = 1 << iota // a value can hand out something of the argument type
	takes                   // a value can accept something of the argument type
	holds                   // a value contains something of the argument type
)

// flipped is the usage seen from the other side of an arrow.
func (u usage) flipped() usage {
	out := u &^ (gives | takes)
	if u&gives != 0 {
		out |= takes
	}
	if u&takes != 0 {
		out |= gives
	}
	return out
}

// analyzeTypes works out what the values of new types are made of.
//
// A type can have a parameter that its values do not show, as in type Ref a =
// Ref Int. Host code can use such a number to find something that accepts an a,
// so it counts as if the value did.
func (tc *checker) analyzeTypes(infos []*TypeInfo) {
	tc.followTypes(infos)
	hidden := false
	for _, info := range infos {
		for i, u := range info.uses {
			if u == 0 {
				info.uses[i] = gives | takes
				hidden = true
			}
		}
	}
	if hidden {
		tc.followTypes(infos)
	}
}

// followTypes adds to the uses of each type those of the types that it is made
// of. They can refer to each other, so it repeats until nothing changes.
func (tc *checker) followTypes(infos []*TypeInfo) {
	for changed := true; changed; {
		changed = false
		for _, info := range infos {
			for _, ctor := range info.Ctors {
				for _, arg := range ctor.Args {
					hasFunction := tc.visitUsage(arg, gives|holds, func(leaf types.Type, u usage) {
						for i, p := range info.Params {
							if leaf == (types.TVar{Name: p}) && info.uses[i]|u != info.uses[i] {
								info.uses[i] |= u
								changed = true
							}
						}
					})
					if hasFunction && !info.holdsFunction {
						info.holdsFunction = true
						changed = true
					}
				}
			}
		}
	}
}

// visitUsage calls visit for each variable in a type that its values depend on,
// given how the type itself is used. It reports whether a value contains a
// function, whatever the variables stand for.
func (tc *checker) visitUsage(ty types.Type, u usage, visit func(types.Type, usage)) bool {
	con, ok := types.Prune(ty).(types.TCon)
	if !ok {
		visit(types.Prune(ty), u)
		return false
	}
	function := false
	argument := func(arg types.Type, u usage) {
		if u&(gives|takes) != 0 && tc.visitUsage(arg, u, visit) && u&holds != 0 {
			function = true
		}
	}
	switch con.Name {
	case "Fun":
		argument(con.Args[0], (u &^ holds).flipped())
		argument(con.Args[1], u&^holds)
		return true
	case "Tuple":
		for _, arg := range con.Args {
			argument(arg, u)
		}
		return function
	}
	info := tc.types[con.Name]
	if info == nil || info.Kind == externalType {
		// The host language can do anything with it
		for _, arg := range con.Args {
			argument(arg, gives|takes)
		}
		return false
	}
	for i, arg := range con.Args {
		if i >= len(info.uses) {
			break
		}
		through := usage(0)
		if info.uses[i]&gives != 0 {
			through |= u & (gives | takes)
		}
		if info.uses[i]&takes != 0 {
			through |= u.flipped() & (gives | takes)
		}
		if info.uses[i]&holds != 0 {
			through |= u & holds
		}
		argument(arg, through)
	}
	return function || info.holdsFunction
}

// containsFunction reports whether the values of a type contain a function, as
// far as the type is known.
func (tc *checker) containsFunction(ty types.Type) bool {
	return tc.visitUsage(ty, gives|holds, func(types.Type, usage) {})
}

// accepted returns the variables in a type that its values can accept something
// of. Of other variables they only hand something out, if anything.
func (tc *checker) accepted(ty types.Type) map[types.Type]bool {
	out := map[types.Type]bool{}
	tc.visitUsage(ty, gives, func(leaf types.Type, u usage) {
		if u&takes != 0 {
			out[leaf] = true
		}
	})
	return out
}
