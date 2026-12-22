package formatter

import "testing"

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
