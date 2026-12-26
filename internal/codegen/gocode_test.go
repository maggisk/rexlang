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
		{"alternatives", `
days month =
    match month
        when 4 | 6 | 9 | 11 ->
            30
        when 2 ->
            28
        when _ ->
            31

main _ = days 4
`, "func rex_Main__days", `
func rex_Main__days(month_1 int64) int64 {
	switch month_1 {
	case 4, 6, 9, 11:
		return int64(30)
	case 2:
		return int64(28)
	default:
		return int64(31)
	}
}
`},
		{"alternatives with a variable", `
type Shape = Circle Int | Square Int | Dot

size : Shape -> Int
size shape =
    match shape
        when Circle r | Square r ->
            r * 2
        when Dot ->
            0

main _ = size Dot + size (Circle 1) + size (Square 2)
`, "func rex_Main__size", `
func rex_Main__size(shape_1 Rex_Main__Shape) int64 {
	_value_2 := shape_1
	var r_3_next int64
	enter2:
	switch { // only a block that break can leave
	default:
		switch part1 := _value_2.(type) {
		case *Rex_Main__Shape__Circle:
			r_4 := part1.F0
			r_3_next = r_4
			break enter2
		case *Rex_Main__Shape__Square:
			r_5 := part1.F0
			r_3_next = r_5
			break enter2
		default:
			return int64(0)
		}
	}
	r_3 := r_3_next
	return r_3 * int64(2)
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
		{"values that go from one any to another", `
import Std:Maybe (Maybe, Just, Nothing)

type Place = { name : String, at : (Int, Int) }

move : [(String, Int)] -> [String] -> [Place] -> [(String, Int)] -> [(String, Int)]
move pairs names places acc =
    match (pairs, names, places)
        when ([(key, n)|more], [name|rest], [p|others]) ->
            let first = orElse name (Just key)
            in
            if key == name then
                move more rest others ((name, n + 1) :: acc)
            else
                move more rest others ((first, n) :: (p.name, 1) :: acc)
        when _ ->
            acc

orElse : a -> Maybe a -> a
orElse other x =
    match x
        when Just value ->
            value
        when Nothing ->
            other

main _ =
    match move [("a", 1)] ["b"] [Place "c" (1, 2)] []
        when [(_, n)|_] ->
            n
        when _ ->
            0
`, "func rex_Main__move", `
func rex_Main__move(pairs_1_next *RexList, names_2_next *RexList, places_3_next *RexList, acc_4_next *RexList) *RexList {
	for {
		pairs_1 := pairs_1_next
		names_2 := names_2_next
		places_3 := places_3_next
		acc_4 := acc_4_next
		var part2 Tuple3 = Tuple3{pairs_1, names_2, places_3}
		if part3 := rexList(part2.F0); part3 != nil {
			part4 := part3.Head.(Tuple2)
			if part5 := rexList(part2.F1); part5 != nil {
				if part6 := rexList(part2.F2); part6 != nil {
					key_5_any := part4.F0
					key_5 := key_5_any.(string)
					n_6_any := part4.F1
					n_6 := n_6_any.(int64)
					more_7 := part3.Tail
					name_8_any := part5.Head
					name_8 := name_8_any.(string)
					rest_9 := part5.Tail
					p_10 := part6.Head.(*Rex_Main__Place)
					others_11 := part6.Tail
					first_12_any := rex_Main__orElse(name_8_any, Rex_Maybe_Just{F0: key_5_any})
					if key_5 == name_8 {
						var _t_13 *RexList = &RexList{Head: Tuple2{name_8_any, (n_6 + int64(1))}, Tail: acc_4}
						pairs_1_next, names_2_next, places_3_next, acc_4_next = more_7, rest_9, others_11, _t_13
						continue
					}
					var _t_14 *RexList = &RexList{Head: Tuple2{p_10.name_0, int64(1)}, Tail: acc_4}
					var _t_15 *RexList = &RexList{Head: Tuple2{first_12_any, n_6_any}, Tail: _t_14}
					pairs_1_next, names_2_next, places_3_next, acc_4_next = more_7, rest_9, others_11, _t_15
					continue
				}
			}
		}
		return acc_4
	}
}
`},
		{"a text that only goes from list to list", `
longest : [String] -> String -> String
longest xs best =
    match xs
        when [x|rest] ->
            longest rest (if x > best then x else best)
        when [] ->
            best

all : [[String]] -> [String]
all groups =
    match groups
        when [xs|rest] ->
            longest xs "" :: all rest
        when [] ->
            []

main _ = if all [["a"]] == ["a"] then 0 else 1
`, "func rex_Main__longest", `
func rex_Main__longest(xs_1_next *RexList, best_2_next any) any {
	for {
		xs_1 := xs_1_next
		best_2_any := best_2_next
		best_2 := best_2_any.(string)
		if xs_1 != nil {
			x_3_any := xs_1.Head
			x_3 := x_3_any.(string)
			rest_4 := xs_1.Tail
			var _t_5_any any
			if x_3 > best_2 {
				_t_5_any = x_3_any
			} else {
				_t_5_any = best_2_any
			}
			xs_1_next, best_2_next = rest_4, _t_5_any
			continue
		}
		return best_2_any
	}
}
`},
		{"a result that is only compared", `
longest : [String] -> String -> String
longest xs best =
    match xs
        when [x|rest] ->
            longest rest (if x > best then x else best)
        when [] ->
            best

main _ = if longest ["a"] "" == "a" then 0 else 1
`, "func rex_Main__longest", `
func rex_Main__longest(xs_1_next *RexList, best_2_next string) string {
	for {
		xs_1 := xs_1_next
		best_2 := best_2_next
		if xs_1 != nil {
			x_3 := xs_1.Head.(string)
			rest_4 := xs_1.Tail
			var _t_5 string
			if x_3 > best_2 {
				_t_5 = x_3
			} else {
				_t_5 = best_2
			}
			xs_1_next, best_2_next = rest_4, _t_5
			continue
		}
		return best_2
	}
}
`},
		{"values that several lists get", `
rows n acc =
    if n == 0 then
        acc
    else
        let name = "row ${n}"
        in
        let rec cells i row = if i == 0 then row else cells (i - 1) ((name, i) :: row)
        in rows (n - 1) (cells 3 [] :: acc)

main _ = if rows 2 [] == [] then 0 else 1
`, "func rex_Main__rows", `
func rex_Main__rows(n_1_next int64, acc_2_next *RexList) *RexList {
	for {
		n_1 := n_1_next
		acc_2 := acc_2_next
		if n_1 == int64(0) {
			return acc_2
		}
		var _t_3 string = rexImpl_Show_Int_show(n_1)
		var name_4 string = ("row " + _t_3)
		var name_4_any any = name_4
		cells_5 := func(i_6_next int64, row_7_next *RexList) *RexList {
			for {
				i_6 := i_6_next
				row_7 := row_7_next
				if i_6 == int64(0) {
					return row_7
				}
				var _t_8 *RexList = &RexList{Head: Tuple2{name_4_any, i_6}, Tail: row_7}
				i_6_next, row_7_next = (i_6 - int64(1)), _t_8
				continue
			}
		}
		var _t_9 *RexList = cells_5(int64(3), (*RexList)(nil))
		var _t_10 *RexList = &RexList{Head: _t_9, Tail: acc_2}
		n_1_next, acc_2_next = (n_1 - int64(1)), _t_10
		continue
	}
}
`},
		{"a function value that keeps a tuple", `
apply : (a -> b -> c) -> a -> b -> c
apply f x y = f x y

moved n p =
    apply (\p n ->
        match p
            when (a, b) ->
                if n > 0 then (a + n, b) else p) p n

main _ =
    match moved 1 (0, 2)
        when (a, b) ->
            a - b
`, "func rex_Main__moved", `
func rex_Main__moved(n_1 int64, p_2 Tuple2) Tuple2 {
	var _t_3 func(any) any = func(p_4_any any) any {
		return func(n_5_any any) any {
			n_5 := n_5_any.(int64)
			var part1 Tuple2 = p_4_any.(Tuple2)
			a_6 := part1.F0.(int64)
			b_7 := part1.F1
			if n_5 > int64(0) {
				return Tuple2{(a_6 + n_5), b_7}
			}
			return p_4_any
		}
	}
	return rex_Main__apply(_t_3, p_2, n_1).(Tuple2)
}
`},
		{"fields", `
type User = { name : String, size : Int, at : (Int, Int), note : String }

names us =
    match us
        when [u|rest] ->
            (u.name, u.size) :: names rest
        when [] ->
            []

weight u =
    match u.at
        when (a, b) ->
            if u.note == "" then a + b else 0

main _ =
    match names [User "a" 1 (1, 2) ""]
        when [(_, n)|_] ->
            n - weight (User "" 0 (0, 1) "")
        when [] ->
            1
`, "type Rex_Main__User", `
type Rex_Main__User struct {
	name_0 any
	size_1 int64
	at_2 Tuple2
	note_3 string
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
func rex_Main__least(Ord_a_1 rexTrait_Ord, x_2_next any, xs_3_next *RexList) any {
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
	var _t_3 int64 = rex_Main__least(rexDict_Ord_Int{}, int64(1), x_1).(int64)
	var _t_4 *RexList = rexList(rex_Main__least(rexDict_Ord_List_of, &RexList{Head: x_1, Tail: (*RexList)(nil)}, &RexList{Head: y_2, Tail: (*RexList)(nil)}))
	var _t_5 int64 = rex_Main__length(_t_4)
	return _t_3 + _t_5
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
	_t_3_any := rex_Main__twice(_t_2, int64(1))
	var _t_4 func(any) any = func(x_5_any any) any {
		x_5 := x_5_any.(int64)
		return x_5 * n_1
	}
	_t_6_any := rex_Main__twice(_t_4, int64(2))
	return Tuple3{_t_3_any, _t_6_any, func(a0 any) any { return func(a1 any) any { return rex_Main__add(a0.(int64), a1.(int64)) } }}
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

type rexTrait_Eq interface {
	m_eq(a0 any, a1 any) bool
}

type rexDict_Eq_Color struct {
}

func (d rexDict_Eq_Color) m_eq(a0 any, a1 any) bool { return rexImpl_Eq_Color_eq(a0.(Rex_Main__Color), a1.(Rex_Main__Color)) }

func rexImpl_Eq_Maybe_eq(Eq_a_1 rexTrait_Eq, x_2 Rex_Main__Maybe, y_3 Rex_Main__Maybe) bool {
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

func rexImpl_Eq_Color_eq(x_1 Rex_Main__Color, y_2 Rex_Main__Color) bool {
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
`, "type rexTrait_Weight", `
type rexTrait_Weight interface {
	m_weight(a0 int64, a1 any) float64
}

type rexDict_Weight_Int struct {
}

func (d rexDict_Weight_Int) m_weight(a0 int64, a1 any) float64 { return rexImpl_Weight_Int_weight(a0, a1.(int64)) }

type rexDict_Weight_List struct {
	n0 rexTrait_Weight
}

func (d rexDict_Weight_List) m_weight(a0 int64, a1 any) float64 { return rexImpl_Weight_List_weight(d.n0, a0, rexList(a1)) }

func rexImpl_Weight_Int_weight(n_1 int64, x_2 int64) float64 {
	return float64(1.5)
}

func rexImpl_Weight_List_weight(Weight_a_1 rexTrait_Weight, n_2 int64, xs_3 *RexList) float64 {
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
			got, _, _ = strings.Cut(got, "\nfunc rex_")
			got, _, _ = strings.Cut(got, "\nfunc rexInit")
			if strings.TrimSpace(got) != strings.TrimSpace(tt.want) {
				t.Errorf("got\n%s\nwant\n%s", strings.TrimSpace(got), tt.want)
			}
		})
	}
}
