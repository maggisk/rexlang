package conformance

import (
	"fmt"
	"math"
	"math/rand"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestShownFloatsAreLiterals writes many Floats the way show does into a program that shows them, so each has
// to come out as it was. The values are also compared with parseFloat, which reads the same text.
func TestShownFloatsAreLiterals(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewSource(1))
	texts := []string{"5e-324", "2.2250738585072014e-308", "1.7976931348623157e+308", "1e+21", "999999999999999900000.0", "0.000001", "9.99e-7", "0.0", "-0.0", "-1e+21", "-1e-7"}
	for range 3000 {
		x := math.Float64frombits(random.Uint64())
		switch random.Intn(3) {
		case 0:
			x = float64(random.Intn(2000)-1000) * math.Pow(10, float64(random.Intn(40)-20))
		case 1:
			x = random.NormFloat64()
		}
		if math.IsNaN(x) || math.IsInf(x, 0) {
			continue
		}
		size := math.Abs(x)
		text := strconv.FormatFloat(x, 'f', -1, 64)
		if size >= 1e21 || size < 1e-6 && size > 0 {
			text = strconv.FormatFloat(x, 'e', -1, 64)
			text = strings.NewReplacer("e-0", "e-", "e+0", "e+").Replace(text)
		} else if !strings.Contains(text, ".") {
			text += ".0"
		}
		texts = append(texts, text)
	}
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "main.rex"), fmt.Sprintf(`import Std:IO (println)
import Std:List (map, filter, length)
import Std:Maybe (Just)
import Std:String (parseFloat, join)

numbers = [%s]

export
main _ =
    let
        _ = numbers |> map show |> join "\n" |> println
        _ = numbers |> filter (\n -> parseFloat (show n) == Just n) |> length |> println
    in 0
`, strings.Join(texts, ", ")))
	want := strings.Join(texts, "\n") + "\n" + fmt.Sprint(len(texts)) + "\n"
	for _, target := range targets {
		compiled, command := compile(t, dir, target, "main.rex")
		if compiled.exit != 0 {
			t.Fatal(compiled)
		}
		r := run(t, dir, runTimeout, command[0], command[1:]...)
		if r.exit != 0 {
			t.Fatal(r)
		}
		if r.stdout == want {
			continue
		}
		got := strings.Split(r.stdout, "\n")
		for i, line := range strings.Split(want, "\n") {
			if i >= len(got) || got[i] != line {
				t.Fatalf("%s: line %d is not %s, but %s", target, i+1, line, got[min(i, len(got)-1)])
			}
		}
	}
}
