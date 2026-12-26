package conformance

import "testing"

// TestAssertShowsValues checks that a comparison in a test shows both sides when it is false, whatever
// their type is, and that it needs nothing of the type.
func TestAssertShowsValues(t *testing.T) {
	const code = `import Std:IO (println)
import Std:List (map)
import Std:Maybe (Just, Nothing)

type Card = { title : String, size : Int }
type Money = Cents Int
type Secret = Secret (Int -> Int)

impl Show Money where
    show (Cents n) = "${n} cents"

impl Eq Secret where
    eq _ _ = false

noisy : Int -> Int
noisy n =
    let println "noisy ${n}"
    in n

same : Eq a => a -> a -> ()
same x y = assert (x == y)

test "numbers" =
    let got = 2 + 2
    assert (got == 5)

test "texts" =
    assert ("a \"b\"\n" ++ "" == "a")

test "records" =
    assert (Card "Docs" 1 == Card { title = "Docs", size = 2 })

test "an impl of Show" =
    assert (Just (Cents 5) == Nothing)

test "functions" =
    assert (Secret (\x -> x) == Secret (\x -> x))

test "smaller" =
    assert (map noisy [3] < map noisy [2])

test "not the same" =
    assert ((1, true) != (1, true))

test "empty lists" =
    assert ([] != [])

test "no comparison" =
    assert (1 == 1 && 2.5 == 3.0)

test "in a function" =
    same 1 2

test "passes" =
    assert (map noisy [1] == [1])
`
	const want = `FAIL: numbers — assert failed at line 25
    left:  4
    right: 5
FAIL: texts — assert failed at line 28
    left:  "a \"b\"\n"
    right: "a"
FAIL: records — assert failed at line 31
    left:  Card { title = Docs, size = 1 }
    right: Card { title = Docs, size = 2 }
FAIL: an impl of Show — assert failed at line 34
    left:  Just 5 cents
    right: Nothing
FAIL: functions — assert failed at line 37
    left:  Secret <function>
    right: Secret <function>
FAIL: smaller — assert failed at line 40
    left:  [3]
    right: [2]
FAIL: not the same — assert failed at line 43
    left:  (1, true)
    right: (1, true)
FAIL: empty lists — assert failed at line 46
    left:  []
    right: []
FAIL: no comparison — assert failed at line 49
FAIL: in a function — assert failed at line 21
`
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			_, r := command(t, map[string]string{"a.rex": code}, "test", "--target="+target, "a.rex")
			if r.exit != 1 || r.stdout != "noisy 3\nnoisy 2\nnoisy 1\n1 passed, 10 failed\n" || r.stderr != want {
				t.Errorf("want\n%s\ngot %s", want, r)
			}
		})
	}
}
