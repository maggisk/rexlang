package resolve_test

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/programtest"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/stdlib"
)

// Somebody who changes the standard library can remove what the compiler itself uses.
func TestStdlibWithoutWhatTheCompilerUses(t *testing.T) {
	for _, tt := range []struct{ file, without, want string }{
		{"Json/Decode.rex", "exactly", "the compiler uses 'exactly' of this module, so it has to be defined"},
		{"Prelude.rex", "joinReversed", "the compiler uses 'joinReversed' of this module, so it has to be defined"},
		{"Result.rex", "", ""},
	} {
		contents := map[string]string{}
		for _, path := range stdlib.Files() {
			text, _ := stdlib.ReadFile(path)
			if path == tt.file && tt.without != "" {
				text = strings.ReplaceAll(text, tt.without, "another")
			}
			contents[programtest.Dir+"/stdlib/rexfiles/"+path] = text
		}
		p, err := modules.Load(modules.Config{Target: "native", Dir: programtest.Dir, Entries: []string{"stdlib/rexfiles/" + tt.file}, Contents: contents})
		if err != nil {
			t.Fatal(err)
		}
		_, err = resolve.Resolve(p)
		if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
			t.Errorf("%s: %v", tt.file, err)
		}
	}
}
