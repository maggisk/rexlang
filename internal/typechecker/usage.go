package typechecker

import (
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// usage says how the values of a type depend on one of its type arguments. The
// bits combine.
type usage uint8

const (
	gives      usage = 1 << iota // a value can hand out something of the argument type
	takes                        // a value can accept something of the argument type
	takesTaker                   // a value can accept something that takes something of it
)

// flipped is the usage seen from the other side of an arrow.
func (u usage) flipped() usage {
	out := usage(0)
	if u&gives != 0 {
		out |= takes
	}
	if u&takes != 0 {
		out |= gives | takesTaker
	}
	return out
}

// through is the usage of something that values of a type depend on as inner
// says, when the type itself is used as u says.
func (u usage) through(inner usage) usage {
	out := usage(0)
	if inner&gives != 0 {
		out |= u
	}
	if inner&takes != 0 {
		out |= u.flipped()
	}
	if inner&takesTaker != 0 {
		out |= u.flipped().flipped()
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
					tc.visitUsage(arg, gives, func(leaf types.Type, u usage) {
						for i, p := range info.Params {
							if leaf == types.Type(p) && info.uses[i]|u != info.uses[i] {
								info.uses[i] |= u
								changed = true
							}
						}
					})
				}
			}
		}
	}
}

// visitUsage calls visit for each variable in a type that its values depend on,
// given how the type itself is used.
func (tc *checker) visitUsage(ty types.Type, u usage, visit func(types.Type, usage)) {
	con, ok := types.Prune(ty).(types.TCon)
	if !ok {
		visit(types.Prune(ty), u)
		return
	}
	argument := func(arg types.Type, u usage) {
		if u != 0 {
			tc.visitUsage(arg, u, visit)
		}
	}
	switch con.Sym {
	case symbol.Fun:
		argument(con.Args[0], u.flipped())
		argument(con.Args[1], u)
		return
	case symbol.Tuple:
		for _, arg := range con.Args {
			argument(arg, u)
		}
		return
	}
	info := tc.types[con.Sym]
	if info == nil || info.Kind == externalType {
		// The host language can put something into it and take it out again
		for _, arg := range con.Args {
			argument(arg, u.through(gives|takes))
		}
		return
	}
	for i, arg := range con.Args {
		if i >= len(info.uses) {
			break
		}
		argument(arg, u.through(info.uses[i]))
	}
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
