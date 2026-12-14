package compile

import (
	"os"
	"path"

	"github.com/maggisk/rexlang/internal/codegen"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/modules"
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
	exports := map[*modules.File]func(string) bool{}
	prog, err = r.onlyAvailable(prog, func(ext *symbol.Symbol) bool {
		file := r.sourceOf(ext.Module).Companion
		if codegen.IsInJSRuntime(ext) {
			return false
		}
		if file == nil {
			return true
		}
		if exports[file] == nil {
			exports[file] = codegen.JSExportNames(file.Text)
		}
		return !exports[file](ext.Name)
	})
	if err != nil {
		return nil, err
	}
	if prog = ir.Waiting(prog); verifies() {
		if err := ir.Verify(prog); err != nil {
			return nil, internalError(err)
		}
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
		for name, text := range c.Generated {
			files[path.Join(path.Dir(c.Filename), name)] = text
		}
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
