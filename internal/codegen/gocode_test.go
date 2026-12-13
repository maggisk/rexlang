package codegen_test

import (
	"strings"
	"testing"
)

// TestGoCode shows what becomes of functions and types in Go. Values have real types wherever the
// program says what they are.
func TestGoCode(t *testing.T) {
	for _, tt := range []struct{ name, code, start, want string }{
		{"numbers", `
fib n = if n < 2 then n else fib (n - 1) + fib (n - 2)

main _ = fib 4
`, "func rex_Main__fib", `
func rex_Main__fib(n_1 int64) int64 {
	if n_1 < int64(2) {
		return n_1
	}
	var _t_2 int64 = rex_Main__fib((n_1 - int64(1)))
	var _t_3 int64 = rex_Main__fib((n_1 - int64(2)))
	return _t_2 + _t_3
}
`},
		{"a local loop for one type", `
total xs =
    let rec go acc rest =
        match rest
            when [] ->
                acc
            when [x|more] ->
                go (acc + x) more
    in go 0 xs

main _ = total [1]
`, "func rex_Main__total", `
func rex_Main__total(xs_1 *RexList) int64 {
	var acc_2_next int64
	var rest_3_next *RexList
	acc_2_next, rest_3_next = int64(0), xs_1
	for {
		acc_2 := acc_2_next
		rest_3 := rest_3_next
		if rest_3 == nil {
			return acc_2
		}
		x_4 := rest_3.Head.(int64)
		more_5 := rest_3.Tail
		acc_2_next, rest_3_next = (acc_2 + x_4), more_5
		continue
	}
}
`},
		{"a function for any type", `
least : Ord a => a -> [a] -> a
least x xs =
    match xs
        when [y|rest] ->
            if y < x then least y rest else least x rest
        when [] ->
            x

main _ = least 1 [2]
`, "func rex_Main__least", `
func rex_Main__least(Ord_a_1 trait_Ord, x_2_next any, xs_3_next *RexList) any {
	for {
		x_2 := x_2_next
		xs_3 := xs_3_next
		if xs_3 != nil {
			y_4 := xs_3.Head
			rest_5 := xs_3.Tail
			var _t_6 Rex_Ordering = Ord_a_1.m_compare(y_4, x_2)
			if _, ok := _t_6.(Rex_Ordering_LT); ok {
				x_2_next, xs_3_next = y_4, rest_5
				continue
			}
			x_2_next, xs_3_next = x_2, rest_5
			continue
		}
		return x_2
	}
}
`},
		{"a call of it", `
least : Ord a => a -> a -> a
least x y = if x < y then x else y

both x y = least 1 x + length (least [x] [y])

length : [a] -> Int
length _ = 2

main _ = both 1 2
`, "func rex_Main__both", `
func rex_Main__both(x_1 int64, y_2 int64) int64 {
	var _t_3 int64 = rex_Main__least(dict_Ord_Int{}, int64(1), x_1).(int64)
	var _t_4 *RexList = &RexList{Head: x_1, Tail: (*RexList)(nil)}
	var _t_5 *RexList = &RexList{Head: y_2, Tail: (*RexList)(nil)}
	var _t_6 *RexList = rexList(rex_Main__least(dict_Ord_List_of, _t_4, _t_5))
	var _t_7 int64 = rex_Main__length(_t_6)
	return _t_3 + _t_7
}
`},
		{"function values", `
add x y = x + y + 0

twice f x = f (f x)

values n = (twice (add n) 1, twice (\x -> x * n) 2, add)

main _ = match values 3 when (a, b, f) -> f a b
`, "func rex_Main__values", `
func rex_Main__values(n_1 int64) Tuple3 {
	var _t_2 func(any) any = func(a0 any) any { return rex_Main__add(n_1, a0.(int64)) }
	var _t_3 int64 = rex_Main__twice(_t_2, int64(1)).(int64)
	var _t_4 func(any) any = func(x_5_any any) any {
		x_5 := x_5_any.(int64)
		return x_5 * n_1
	}
	var _t_6 int64 = rex_Main__twice(_t_4, int64(2)).(int64)
	return Tuple3{_t_3, _t_6, func(a0 any) any { return func(a1 any) any { return rex_Main__add(a0.(int64), a1.(int64)) } }}
}
`},
		{"a function in a record", `
type Step = { name : String, run : Int -> Int }

run step n = step.run n + 1

main _ = run (Step { name = "next", run = \n -> n + 1 }) 2
`, "func rex_Main__run", `
func rex_Main__run(step_1 *Rex_Main__Step, n_2 int64) int64 {
	var _t_3 int64 = step_1.run_1(n_2).(int64)
	return _t_3 + int64(1)
}
`},
		{"which constructor", `
type Shape = Dot | Line Int Int | Box Shape Float | Text String

size s =
    match s
        when Line 0 b ->
            b
        when Box (Line a _) _ ->
            a
        when Dot ->
            1
        when Text _ ->
            2
        when _ ->
            3

main _ = size (Line 0 1) + size (Box Dot 1.5) + size (Text "")
`, "func rex_Main__size", `
func rex_Main__size(s_1 Rex_Main__Shape) int64 {
	switch part1 := s_1.(type) {
	case *Rex_Main__Shape__Line:
		if part1.F0 == 0 {
			b_2 := part1.F1
			return b_2
		}
	case *Rex_Main__Shape__Box:
		if part2, ok := part1.F0.(*Rex_Main__Shape__Line); ok {
			a_3 := part2.F0
			return a_3
		}
	case Rex_Main__Shape__Dot:
		return int64(1)
	case *Rex_Main__Shape__Text:
		return int64(2)
	}
	return int64(3)
}
`},
		{"a match that is not at the end", `
size : (Int, [Int]) -> Int
size pair =
    let n =
        match pair
            when (a, [b]) ->
                a + b
            when (_, rest) ->
                first rest
    in n * 2

first xs =
    match xs
        when [x|_] ->
            x
        when _ ->
            0

main _ = size (1, [2])
`, "func rex_Main__size", `
func rex_Main__size(pair_1 Tuple2) int64 {
	var n_2 int64
	if part1 := rexList(pair_1.F1); part1 != nil && part1.Tail == nil {
		a_3 := pair_1.F0.(int64)
		b_4 := part1.Head.(int64)
		n_2 = a_3 + b_4
	} else {
		rest_5 := rexList(pair_1.F1)
		n_2 = rex_Main__first(rest_5)
	}
	return n_2 * int64(2)
}
`},
		{"a record update", `
type User = { name : String, home : Place }

type Place = { city : String, size : Int }

move user = { user | name = "x", home.size = user.home.size + 1 }

main _ =
    let user = move (User "" (Place "" 1))
    in user.home.size
`, "func rex_Main__move", `
func rex_Main__move(user_1 *Rex_Main__User) *Rex_Main__User {
	part1 := *user_1
	part1.name_0 = "x"
	part2 := *part1.home_1
	part2.size_1 = (user_1.home_1.size_1 + int64(1))
	part1.home_1 = &part2
	return &part1
}
`},
		{"types", `
type Color = Red | Green

type Name = Name String

type Tree a = Leaf | Node (Tree a) a Int [a]

type User a = { name : Name, likes : Maybe Color, more : a, pair : (Int, a), next : Int -> a }

type Maybe a = Nothing | Just a

main _ =
    match Node Leaf (User (Name "") (Just Red) 1 (1, 1) (\n -> n)) 1 []
        when Node _ user _ _ ->
            if user.likes == Just Green then 1 else 0
        when Leaf ->
            2
`, "type Rex_Main__Color", `
type Rex_Main__Color uint8

const (
	Rex_Main__Color__Red Rex_Main__Color = 0
	Rex_Main__Color__Green Rex_Main__Color = 1
)

type Rex_Main__Name__Name struct {
	F0 string
}

type Rex_Main__Tree interface{ tagRex_Main__Tree() int }

type Rex_Main__Tree__Leaf struct{}
func (Rex_Main__Tree__Leaf) tagRex_Main__Tree() int { return 0 }

type Rex_Main__Tree__Node struct {
	F0 Rex_Main__Tree
	F1 any
	F2 int64
	F3 *RexList
}
func (*Rex_Main__Tree__Node) tagRex_Main__Tree() int { return 1 }

type Rex_Main__User struct {
	name_0 *Rex_Main__Name__Name
	likes_1 Rex_Main__Maybe
	more_2 any
	pair_3 Tuple2
	next_4 func(any) any
}

type Rex_Main__Maybe interface{ tagRex_Main__Maybe() int }

type Rex_Main__Maybe__Nothing struct{}
func (Rex_Main__Maybe__Nothing) tagRex_Main__Maybe() int { return 0 }

type Rex_Main__Maybe__Just struct {
	F0 any
}
func (*Rex_Main__Maybe__Just) tagRex_Main__Maybe() int { return 1 }

type trait_Eq interface {
	m_eq(a0 any, a1 any) bool
}

type dict_Eq_Color struct {
}

func (d dict_Eq_Color) m_eq(a0 any, a1 any) bool { return impl_Eq_Color_eq(a0.(Rex_Main__Color), a1.(Rex_Main__Color)) }

func impl_Eq_Maybe_eq(Eq_a_1 trait_Eq, x_2 Rex_Main__Maybe, y_3 Rex_Main__Maybe) bool {
	if _, ok := x_2.(Rex_Main__Maybe__Nothing); ok {
		if _, ok := y_3.(Rex_Main__Maybe__Nothing); ok {
			return true
		}
		return false
	}
	part1 := x_2.(*Rex_Main__Maybe__Just)
	a1_4 := part1.F0
	if part2, ok := y_3.(*Rex_Main__Maybe__Just); ok {
		b1_5 := part2.F0
		return Eq_a_1.m_eq(a1_4, b1_5)
	}
	return false
}

func impl_Eq_Color_eq(x_1 Rex_Main__Color, y_2 Rex_Main__Color) bool {
	if x_1 == y_2 {
		return true
	}
	return false
}
`},
		{"types that companion files know", `
import Std:Maybe (Maybe, Just, Nothing)

main _ =
    match Just 1
        when Just n ->
            n
        when Nothing ->
            0
`, "type Rex_Maybe ", `
type Rex_Maybe interface{ tagRex_Maybe() int }

type Rex_Maybe_Nothing struct{}
func (Rex_Maybe_Nothing) tagRex_Maybe() int { return 0 }

type Rex_Maybe_Just struct {
	F0 any
}
func (Rex_Maybe_Just) tagRex_Maybe() int { return 1 }
`},
		{"an impl", `
trait Weight a where
    weight : Int -> a -> Float

impl Weight Int where
    weight n x = 1.5

impl Weight (List a) where
    weight n xs =
        match xs
            when [x|_] ->
                weight n x
            when [] ->
                0.0

heavy x = weight 1 x > 2.0

main _ = if heavy [1] then 1 else 0
`, "type trait_Weight", `
type trait_Weight interface {
	m_weight(a0 int64, a1 any) float64
}

type dict_Weight_Int struct {
}

func (d dict_Weight_Int) m_weight(a0 int64, a1 any) float64 { return impl_Weight_Int_weight(a0, a1.(int64)) }

type dict_Weight_List struct {
	n0 trait_Weight
}

func (d dict_Weight_List) m_weight(a0 int64, a1 any) float64 { return impl_Weight_List_weight(d.n0, a0, rexList(a1)) }

func impl_Weight_Int_weight(n_1 int64, x_2 int64) float64 {
	return float64(1.5)
}

func impl_Weight_List_weight(Weight_a_1 trait_Weight, n_2 int64, xs_3 *RexList) float64 {
	if xs_3 != nil {
		x_4 := xs_3.Head
		return Weight_a_1.m_weight(n_2, x_4)
	}
	return float64(0)
}
`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files, err := compileCode(t, "native", strings.TrimPrefix(tt.code, "\n")).Go()
			if err != nil {
				t.Fatal(err)
			}
			_, got, _ := strings.Cut(files["main.go"], "\n"+tt.start)
			got = tt.start + got
			got, _, _ = strings.Cut(got, "\nfunc rex")
			got, _, _ = strings.Cut(got, "\nfunc rexInit")
			if strings.TrimSpace(got) != strings.TrimSpace(tt.want) {
				t.Errorf("got\n%s\nwant\n%s", strings.TrimSpace(got), tt.want)
			}
		})
	}
}
