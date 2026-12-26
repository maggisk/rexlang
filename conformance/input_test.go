package conformance

import (
	"os/exec"
	"strings"
	"testing"
)

// TestReadLine checks what a program gets of its input, line by line.
func TestReadLine(t *testing.T) {
	const code = `import Std:IO (println, readLine)
import Std:Maybe (Just, Nothing)

count : Int -> Int
count n =
    match readLine ""
        when Just line ->
            let println "[${line}]"
            in count (n + 1)
        when Nothing ->
            n

main _ =
    let
        println (count 0)
        println (readLine "more? ")
    in 0
`
	dir := t.TempDir()
	writeFile(t, dir+"/a.rex", code)
	if r := run(t, dir, compileTimeout, rexBinary(t), "build", "a.rex"); r.exit != 0 {
		t.Fatal(r)
	}
	long := strings.Repeat("x", 100_000)
	for name, tt := range map[string]struct{ in, want string }{
		"words":                    {"hello big world\nsecond\n", "[hello big world]\n[second]\n2\n"},
		"empty lines":              {"\n\na\n", "[]\n[]\n[a]\n3\n"},
		"no line break at the end": {"a\nb", "[a]\n[b]\n2\n"},
		"line breaks of Windows":   {"a b\r\n\r\nc\r\n", "[a b]\n[]\n[c]\n3\n"},
		"spaces":                   {"  a \t\n", "[  a \t]\n1\n"},
		"a long line":              {long + "\n", "[" + long + "]\n1\n"},
		"nothing":                  {"", "0\n"},
	} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command(dir + "/a")
			cmd.Stdin = strings.NewReader(tt.in)
			out, err := cmd.Output()
			if want := tt.want + "more? Nothing\n"; err != nil || string(out) != want {
				t.Errorf("want %.200q, got %.200q (%v)", want, out, err)
			}
		})
	}
}
