package formatter

import (
	"strings"
	"testing"
)

func TestSortImports(t *testing.T) {
	for name, tt := range map[string]struct{ code, want string }{
		"in order": {
			"import Std:String (toUpper)\nimport Std:List as L\nimport A (b, C) -- (for C\n",
			"import A (b, C) -- (for C\nimport Std:List as L\nimport Std:String (toUpper)\n",
		},
		"after a byte order mark": {
			"\ufeffimport Std:List as L\nimport A (b)\n", "\ufeffimport A (b)\nimport Std:List as L\n",
		},
		"the last one goes on": {
			"import Std:String (toUpper)\nimport Std:List (map,\n    filter)\n", "",
		},
		"one after a comment goes on": {
			"import Std:String (toUpper)\nimport Std:List (map, -- (one of them)\n    filter)\n", "",
		},
		"the names are in the next line": {
			"import Std:String (toUpper)\nimport Std:List\n    (map)\n", "",
		},
		"the alias is in the next line": {
			"import Std:String (toUpper)\nimport Std:List as\n    L\n", "",
		},
		"those after one that goes on": {
			"import Std:List (map,\n    filter)\nimport C (c)\nimport B (b)\n",
			"import Std:List (map,\n    filter)\nimport B (b)\nimport C (c)\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			want := tt.want
			if want == "" {
				want = tt.code
			}
			if got := Format(tt.code); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// The formatter leaves code as it is that already has this form, and what it makes of other code too.
func TestSmallSyntaxStays(t *testing.T) {
	const code = `f x =
    let
        g : a -> String
        g _ = "\u{e9} \u{24}{x}"

        Task { name, size = -1.5e-3 } = x
        Point { x = a } <- (point x).at
    in
    match (a, 1e5)
        when (-1, _) ->
            (g x).name
        when [-1 | rest] ->
            ""

h _ =
    let rec
        even : Int -> Bool
        even n = n == 0 || odd (n - 1)
    and
        odd : Int -> Bool
        odd n = n != 0 && even (n - 1)
    in even 2
`
	if got := Format(code); got != code {
		t.Errorf("got:\n%s\nwant:\n%s", got, code)
	}
	untidy := strings.ReplaceAll(strings.ReplaceAll(code, "    ", "\t"), "\n\n", "  \n\n\n\n\n")
	once := Format(untidy)
	if twice := Format(once); twice != once {
		t.Errorf("once:\n%s\ntwice:\n%s", once, twice)
	}
}
