-- Tuples, and patterns as parameters and in a let

swap (a, b) = (b, a)

fst (a, _) = a

snd (_, b) = b

test "swap" =
    assert (swap (1, 2) == (2, 1))

test "fst and snd" =
    assert (fst (10, 20) == 10)
    assert (snd (10, 20) == 20)

test "destructuring" =
    let (x, y) = (10, 20)
    assert (x + y == 30)
