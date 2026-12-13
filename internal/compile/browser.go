package compile

import (
	"os"
	"strings"

	"github.com/maggisk/rexlang/internal/codegen"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
)

// JavaScript returns the files of the program for a browser, or for Node.js when
// it consists of tests. mode says what kind of module it is: esm, cjs or
// global:Name.
func (r *Result) JavaScript(mode string) (Files, error) {
	prog, err := r.IR()
	if err != nil {
		return nil, err
	}
	companions := codegen.JSCompanions(prog, func(m *symbol.Module) string {
		if file := r.sourceOf(m).Companion; file != nil {
			return file.Text
		}
		return ""
	})
	files := Files{}
	if r.For == Tests {
		files["rex_tests.mjs"] = codegen.JSTestLauncher("Main.mjs")
		files["Main.mjs"], err = codegen.EmitJSTests(prog, companions)
	} else {
		files["index.html"] = codegen.EmitBrowserHTML("Main.mjs")
		files["Main.mjs"], err = codegen.EmitJS(prog, companions, mode)
	}
	if err != nil {
		return nil, errorf("%v", err)
	}
	for _, c := range companions {
		files[c.Filename] = c.Source
		// It can import the constructors of its module's types from a file that
		// rex check also writes
		if name := strings.TrimSuffix(c.Filename, ".mjs") + ".types.mjs"; strings.Contains(c.Source, "./"+name) {
			var types []ir.DType
			for _, t := range codegen.Types(prog) {
				if t.Sym.Module == c.Module {
					types = append(types, t)
				}
			}
			files[name] = codegen.GenerateJSTypes(c.Module.Path, types)
		}
	}
	if len(companions) > 0 {
		files["rex_prelude.mjs"] = codegen.GenerateJSPrelude()
	}
	return files, nil
}

// BuildJavaScript writes the files of the program to a folder.
func (r *Result) BuildJavaScript(dir, mode string) error {
	files, err := r.JavaScript(mode)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return errorf("cannot create %s: %v", dir, err)
	}
	if err := files.write(dir); err != nil {
		return errorf("cannot write the compiled program: %v", err)
	}
	return nil
}
