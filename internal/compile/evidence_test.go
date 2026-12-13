package compile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/diag"
)

func init() { os.Setenv("REX_VERIFY", "1") }

// Until impls are passed along (plan step 3), an impl is found from the first
// argument of a method while the program runs, or is known when it is compiled. If
// neither is so, the program cannot be compiled, but it can be checked.
func TestImplThatOnlyCallersKnow(t *testing.T) {
	const start = `trait Parse a where
    parse : String -> a

impl Parse Int where
    parse _ = 1

type Box a = Box a

number : Parse a => String -> a
number s = parse s

`
	for _, tt := range []struct {
		name, code string
		line       int // of the error, or 0
	}{
		{"used", "export\nmain _ = number \"1\"\n", 10},
		{"used through another definition", "two s = (number s, 1)\n\nexport\nmain _ = let (n, _) = two \"1\" in n\n", 10},
		{"in something that only runs", "_ =\n    let read s = parse s\n    in read \"x\" + 1\n\nexport\nmain _ = 1\n", 13},
		{"not used", "export\nmain _ = parse \"1\" + 1\n", 0},
		{"only mentioned for a known impl", "export\nmain _ = (\\f -> f \"1\") Int:parse\n", 0},
		{"in an impl", "impl Parse (Box a) where\n    parse s = Box (parse s)\n\nexport\nmain _ = 1\n", 13},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(project(t, map[string]string{"main.rex": start + tt.code}), "main.rex")
			for _, target := range []string{"native", "browser"} {
				_, err := check(t, path, target).IR()
				if tt.line == 0 {
					if err != nil {
						t.Error(err)
					}
					continue
				}
				if d := diag.Of(err); err == nil || d.Kind != "Not supported yet" || d.Line != tt.line || !strings.Contains(d.Source, "parse s") || !strings.Contains(d.Msg, "Type:parse") {
					t.Errorf("got %#v", err)
				}
			}
		})
	}
}
