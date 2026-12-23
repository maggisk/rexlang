package parser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
)

// declared returns the declarations of a file in short.
func declared(exprs []ast.Expr) string {
	var out []string
	exported := func(is bool, text string) string {
		if is {
			return "export " + text
		}
		return text
	}
	for _, e := range exprs {
		switch e := e.(type) {
		case ast.PlatformDecl:
			_, isFunction := e.Type.(ast.TyFun)
			out = append(out, exported(e.Exported, fmt.Sprintf("platform %s:%d %v", e.Name, e.Line, isFunction)))
		case ast.Let:
			out = append(out, exported(e.Exported, "define "+e.Name))
		case ast.TypeAnnotation:
			out = append(out, "signature "+e.Name)
		case ast.Export:
			out = append(out, "list "+strings.Join(e.Names, " "))
		default:
			out = append(out, fmt.Sprintf("%T", e))
		}
	}
	return strings.Join(out, ", ")
}

func TestPlatform(t *testing.T) {
	for _, tt := range []struct{ code, want string }{
		{"platform fetch : Int -> Int", "platform fetch:1 true"},
		{"platform name : String\nx = 1", "platform name:1 false, define x"},
		{"x = f\nplatform name : String\nplatform other : Int", "define x, platform name:2 false, platform other:3 false"},
		{"platform fetch : Int\n    -> Int\n    -> [Int]\nx = 1", "platform fetch:1 true, define x"},
		{"platform\n    fetch : Int", "platform fetch:1 false"},
		{"export platform fetch : Int", "export platform fetch:1 false"},
		{"export\nplatform fetch : Int\nx = 1", "export platform fetch:2 false, define x"},
		{"export\n-- | About it\nplatform fetch : Int", "export platform fetch:3 false"},
		{"platform platform : Int", "platform platform:1 false"},

		// An ordinary name everywhere else
		{"platform = 1", "define platform"},
		{"platform : Int\nplatform = 1", "signature platform, define platform"},
		{"platform x = x", "define platform"},
		{"platform x\n    = x", "define platform"},
		{"export\nplatform : Int\nplatform = 1", "signature platform, export define platform"},
		{"export platform\nplatform = 1", "list platform, define platform"},
		{"export platform\nfetch : Int\nfetch = 1", "list platform, signature fetch, define fetch"},
		{"export platform, fetch\nfetch : Int\nfetch = 1", "list platform fetch, signature fetch, define fetch"},
		{"f platform = platform 1 platform.platform", "define f"},
		{"f x =\n    let\n        platform : Int\n        platform = 1\n    in platform", ""},
		{"x = platform\nfetch : Int\nfetch = 1", "define x, signature fetch, define fetch"},
	} {
		exprs, err := Parse(tt.code)
		if tt.want == "" {
			if err == nil {
				t.Errorf("%s\nis accepted", tt.code)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s\n%v", tt.code, err)
		} else if got := declared(exprs); got != tt.want {
			t.Errorf("%s\ngot  %s\nwant %s", tt.code, got, tt.want)
		} else if err := ValidateToplevel(exprs); err != nil {
			t.Errorf("%s\n%v", tt.code, err)
		}
	}
}

func TestPlatformErrors(t *testing.T) {
	for _, tt := range []struct{ code, want string }{
		{"platform Fetch : Int", "the name of a value starts with a lowercase letter, got 'Fetch'"},
		{"platform _ : Int", "'platform' declares something that both targets define, and _ is no name for that. Give it one"},
		{"export platform _ : Int", "_ is no name for that"},
		{"platform fetch :", "expected type, got 'eof'"},
		{"platform fetch : Int = 1", "at line 1"},
		{"x =\n    platform fetch : Int", "at line 2"},
		{"test \"t\" =\n    platform fetch : Int", "at line 2"},
	} {
		exprs, err := Parse(tt.code)
		if err == nil {
			err = ValidateToplevel(exprs)
		}
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s\ngot  %v\nwant %s", tt.code, err, tt.want)
		}
	}
}
