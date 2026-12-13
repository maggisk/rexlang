package core_test

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/core"
)

func TestSpecialize(t *testing.T) {
	for _, tt := range []struct{ name, code, want string }{
		{"a loop", `
x xs =
    let rec go acc rest =
        match rest
            when [] ->
                acc
            when [y|more] ->
                go (acc + y) more
    in go 0 xs
`, `
let x : [Int] -> Int =
    \xs -> let rec go : Int -> [Int] -> Int =
        \acc -> \rest -> match rest
            when [] -> acc
            when [y|more] -> go (acc +{Num Int} y) more
    in go 0 xs
`},
		{"a type parameter of the definition around it", `
x a =
    let same b c = b == c
    in same [a] [a]
`, `
let x [a] (Eq a) : a -> Bool =
    \a -> let same : [a] -> [a] -> Bool =
        \b -> \c -> b =={Eq List[a]{Eq a}} c
    in same [a] [a]
`},
		{"functions that use each other", `
x n =
    let rec
        even a b = if a == b then 1 else odd (a - b) b
        and odd a b = if a == b then 0 else even (a - b) b
    in even 1.5 n
`, `
let x : Float -> Int =
    \n -> let rec even : Float -> Float -> Int =
        \a -> \b -> if a =={Eq Float} b then 1 else (odd (a -{Num Float} b) b)
    and odd : Float -> Float -> Int =
        \a -> \b -> if a =={Eq Float} b then 0 else (even (a -{Num Float} b) b)
    in even 1.5:Float n
`},
		{"two types", `
x a =
    let twice b = b + b
    in (twice a, twice 1.5, twice 2)
`, `
let x [a] (Num a) : a -> (a, Float, Int) =
    \a -> let twice [b] (Num b) : b -> b =
        \b -> b +{Num b} b
    in (twice[a]{Num a} a, twice[Float]{Num Float} 1.5:Float, twice[Int]{Num Int} 2)
`},
		{"one of two type parameters", `
x a =
    let pair b c = (show b, show c)
    in (pair 1 a, pair "" a)
`, `
let x [a] (Show a) : a -> ((String, String), (String, String)) =
    \a -> let pair [b] (Show b) : b -> a -> (String, String) =
        \b -> \c -> (show[b]{Show b} b, show[a]{Show a} c)
    in (pair[Int]{Show Int} 1 a, pair[String]{Show String} "" a)
`},
		{"decided by what comes later", `
x n =
    let
        add a b = a + b
        sum a = add a a
        shown a = "${sum a} ${a}"
    in shown n ++ shown (n + 1)
`, `
let x : Int -> String =
    \n -> let add : Int -> Int -> Int =
        \a -> \b -> a +{Num Int} b
    in let sum : Int -> Int =
        \a -> add a a
    in let shown : Int -> String =
        \a -> interp(sum a {Show Int}, " ", a {Show Int})
    in (shown n) ++ (shown (n +{Num Int} 1))
`},
		{"what comes later has two types", `
x n =
    let
        add a b = a + b
        sum a = add a a
    in (sum 1, sum 1.5)
`, `
let x [a] : a -> (Int, Float) =
    \n -> let add [b] (Num b) : b -> b -> b =
        \a -> \b -> a +{Num b} b
    in let sum [c] (Num c) : c -> c =
        \a -> add[c]{Num c} a a
    in (sum[Int]{Num Int} 1, sum[Float]{Num Float} 1.5:Float)
`},
		{"inside of something general", `
x n =
    let outer a =
        let
            inner b = [b]
            other = [inner a]
        in other
    in (outer 1, outer "a")
`, `
let x [a] : a -> ([[Int]], [[String]]) =
    \n -> let outer [b] : b -> [[b]] =
        \a -> let inner : b -> [b] =
            \b -> [b]
        in let other : [[b]] =
            [inner a]
        in other
    in (outer[Int] 1, outer[String] "a")
`},
		{"a text needs no impl of Show", `
x a =
    let quoted b = "'${b}'"
    in quoted "a" ++ quoted "b"
`, `
let x [a] : a -> String =
    \a -> let quoted : String -> String =
        \b -> interp("'", b, "'")
    in (quoted "a") ++ (quoted "b")
`},
		{"a value", `
x n =
    let none = []
    in n :: none
`, `
let x [a] : a -> [a] =
    \n -> let none : [a] =
        []
    in n :: none
`},
		{"what is worked out for each use", `
x n =
    let
        least = compare []
        all = least
    in all [n + 1]
`, `
let x : Int -> Ordering =
    \n -> let least [a] (Ord a) : [a] -> Ordering = per use
        compare[[a]]{Ord List[a]{Ord a}} []
    in let all [b] (Ord b) : [b] -> Ordering = per use
        least[b]{Ord b}
    in all[Int]{Ord Int} [n +{Num Int} 1]
`},
		{"what an operator says about NaN", `
x n =
    let
        less a b = a < b
        least a b = if a <= b && a == a then a else b
        smaller a b = a < b
        known a = a + 0.5 > n
    in less 1.5 n && least n 1.5 < n && smaller 1 2 && known 1.0
`, `
let x : Float -> Bool =
    \n -> let less : Float -> Float -> Bool =
        \a -> \b -> a <{Ord Float}{NaN last} b
    in let least : Float -> Float -> Float =
        \a -> \b -> if if a <={Ord Float}{NaN last} b then (a =={Eq Float} a) else false then a else b
    in let smaller : Int -> Int -> Bool =
        \a -> \b -> a <{Ord Int} b
    in let known : Float -> Bool =
        \a -> (a +{Num Float} 0.5:Float) >{Ord Float} n
    in if if if less 1.5:Float n then ((least n 1.5:Float) <{Ord Float} n) else false then (smaller 1 2) else false then (known 1:Float) else false
`},
		{"a second name", `
x n =
    let
        less a b = a < b
        isLess = less
    in isLess n 1
`, `
let x : Int -> Bool =
    \n -> let less [a] (Ord a) : a -> a -> Bool =
        \a -> \b -> a <{Ord a} b
    in let isLess [b] (Ord b) : b -> b -> Bool = per use
        less[b]{Ord b}
    in isLess[Int]{Ord Int} n 1
`},
		{"a second name, a partial application and a tuple, with two types", `
x n =
    let
        cell sep a = "${a}${sep}"
        wide = cell
        left = cell "|"
        both = (wide, left)
    in
    match both
        when (f, g) ->
            f "" n ++ g 1 ++ left "a" ++ wide 1 1.5
`, `
let x [a] (Show a) : a -> String =
    \n -> let cell [b, c] (Show b, Show c) : b -> c -> String =
        \sep -> \a -> interp(a {Show c}, sep {Show b})
    in let wide [d, e] (Show d, Show e) : d -> e -> String = per use
        cell[d, e]{Show d, Show e}
    in let left [f] (Show f) : f -> String = per use
        cell[String, f]{Show String, Show f} "|"
    in let both [g, h, i] (Show g, Show h, Show i) : (g -> h -> String, i -> String) = per use
        (wide[g, h]{Show g, Show h}, left[i]{Show i})
    in match both[String, a, Int]{Show String, Show a, Show Int}
        when (f, g) -> (((f "" n) ++ (g 1)) ++ (left[String]{Show String} "a")) ++ (wide[Int, Float]{Show Int, Show Float} 1 1.5:Float)
`},
		{"inside of something with two types that a third one uses", `
x n =
    let
        outer a =
            let rec go i b = if i == 0 then show b else go (i - 1) b
            in go 3 a
        twice a = outer a ++ outer a
    in twice 1 ++ twice "a"
`, `
let x [a] : a -> String =
    \n -> let outer [b] (Show b) : b -> String =
        \a -> let rec go : Int -> b -> String =
            \i -> \b -> if i =={Eq Int} 0 then (show[b]{Show b} b) else (go (i -{Num Int} 1) b)
        in go 3 a
    in let twice [c] (Show c) : c -> String =
        \a -> (outer[c]{Show c} a) ++ (outer[c]{Show c} a)
    in (twice[Int]{Show Int} 1) ++ (twice[String]{Show String} "a")
`},
		{"two types, also where it calls itself", `
x n =
    let rec nest i a = if i == 0 then show a else nest (i - 1) a
    in nest n [n] ++ nest n n
`, `
let x : Int -> String =
    \n -> let rec nest [a] (Show a) : Int -> a -> String =
        \i -> \a -> if i =={Eq Int} 0 then (show[a]{Show a} a) else (nest[a]{Show a} (i -{Num Int} 1) a)
    in (nest[[Int]]{Show List[Int]{Show Int}} n [n]) ++ (nest[Int]{Show Int} n n)
`},
		{"nothing uses it", `
x n =
    let
        unused a = a + a
        also a = unused a
    in n
`, `
let x [a] : a -> a =
    \n -> let unused [b] (Num b) : b -> b =
        \a -> a +{Num b} a
    in let also [c] (Num c) : c -> c =
        \a -> unused[c]{Num c} a
    in n
`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := treeOf(t, strings.TrimPrefix(tt.code, "\n"))
			core.Specialize(p)
			if err := core.Verify(p); err != nil {
				t.Error(err)
			}
			got := ""
			for _, step := range p.Entries[0].Steps {
				if step.Group != nil && step.Group.Bindings[0].Sym.Name == "x" {
					got = strings.TrimSpace(step.Group.String())
				}
			}
			if got != strings.TrimSpace(tt.want) {
				t.Errorf("got\n%s\n\nwant%s", got, tt.want)
			}
		})
	}
}
