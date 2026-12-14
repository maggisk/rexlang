package compile

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/codegen"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/manifest"
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
)

// Project is a library of which every module has been checked. Writing the files
// that companion files need to compile on their own is a separate step.
type Project struct {
	Dir string
	*Result

	manifest *manifest.Manifest
	types    map[*symbol.Module][]ir.DType
}

// CheckProject checks every module of the project in a directory.
func CheckProject(dir, target string) (*Project, error) {
	m, err := manifest.Read(dir)
	if err != nil {
		return nil, errorf("%v", err)
	}
	if m.Package.Name == "" {
		return nil, errorf("rex.toml must have [package] name for rex check")
	}
	entries, err := modules.ModulesOf(dir, target)
	if err != nil {
		return nil, errorf("%v", err)
	}
	p := &Project{Dir: dir, Result: &Result{Options: Options{Target: target, For: Editing}}, manifest: m, types: map[*symbol.Module][]ir.DType{}}
	for i, e := range entries {
		if rel, err := filepath.Rel(dir, e); err == nil {
			entries[i] = rel
		}
	}
	if err := p.load(entries...); err != nil {
		return p, err
	}
	if err := p.check(); err != nil {
		return p, err
	}
	for _, m := range p.Types.Program.Entries {
		p.types[m.ID] = ir.Types(m)
	}
	return p, nil
}

// CheckGo writes what the Go companion files refer to next to them, and builds
// them. It returns false if there are none.
func (p *Project) CheckGo() (bool, error) {
	src := filepath.Join(p.Dir, "src")
	dirs := map[string]bool{}
	filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".go") && d.Name() != "rex_runtime.go" && !strings.HasSuffix(path, ".types.go") {
			dirs[filepath.Dir(path)] = true
		}
		return nil
	})
	if len(dirs) == 0 {
		return false, nil
	}
	for _, m := range p.Program.Entries {
		if err := checkNamesInGo(m.Source); err != nil {
			return true, err
		}
	}
	name := p.manifest.Package.Name
	var known []ir.DType // every companion file can use these
	for _, m := range p.Types.Program.Modules {
		if m.ID.IsStd(symbol.PreludePath) || m.ID.IsStd("Maybe") || m.ID.IsStd("Result") {
			known = append(known, ir.Types(m)...)
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		if err := writeGenerated(filepath.Join(dir, "rex_runtime.go"), codegen.GenerateLibRuntime(name, p.Types.Program.Entries, known)); err != nil {
			return true, err
		}
	}
	types := make([][]ir.DType, len(p.Program.Entries))
	for i, m := range p.Program.Entries {
		types[i] = p.types[m.ID]
	}
	files, err := codegen.GenerateLibTypes(name, types, known)
	if err != nil {
		return true, errorf("%v", err)
	}
	for i, m := range p.Program.Entries {
		path := nextTo(m, ".types.go")
		if files[i] != "" && m.Source.Companion != nil {
			if err := writeGenerated(path, files[i]); err != nil {
				return true, err
			}
			continue
		}
		// Other modules had one earlier, and it could be out of date or not compile
		if text, err := os.ReadFile(path); err == nil && codegen.IsLibTypes(string(text)) {
			if err := os.Remove(path); err != nil {
				return true, errorf("cannot remove %s: %v", path, err)
			}
		}
	}
	if err := writeGenerated(filepath.Join(p.Dir, "go.mod"), goMod("rexlib/"+name, p.manifest.Go.Requires)); err != nil {
		return true, err
	}
	if err := runGo(p.Dir, "mod", "tidy"); err != nil {
		return true, err
	}
	return true, runGo(p.Dir, "build", "./src/...")
}

// CheckJavaScript makes sure that every external has a function in a JavaScript
// file, and writes the files that those can import. It returns the paths of what
// it wrote.
func (p *Project) CheckJavaScript() ([]string, error) {
	var problems []string
	for _, m := range p.Program.Entries {
		if len(m.Externals) == 0 {
			continue
		}
		expected := nextTo(m, ".mjs")
		if m.Source.Companion == nil {
			text := fmt.Sprintf("Module %q has %d external declarations but no JS companion.\n       Expected: %s\n\n       Externals without implementations:\n", m.ID.Path, len(m.Externals), expected)
			for _, e := range m.Externals {
				text += "         " + e.Name + "\n"
			}
			problems = append(problems, text)
			continue
		}
		exported := codegen.JSExports(m.Source.Companion.Text)
		var missing string
		for _, e := range m.Externals {
			if !slices.Contains(exported, e.Name) {
				missing += "         " + e.Name + "\n"
			}
		}
		if missing != "" {
			problems = append(problems, fmt.Sprintf("%s is missing implementation for externals:\n%s\n       The companion exports: %s\n", expected, missing, strings.Join(exported, ", ")))
		}
	}
	if len(problems) > 0 {
		return nil, errorf("%s", strings.Join(problems, "\n"))
	}
	prelude := filepath.Join(p.Dir, "src", "rex_prelude.mjs")
	written := []string{prelude}
	if err := writeGenerated(prelude, codegen.GenerateJSPrelude()); err != nil {
		return nil, err
	}
	for _, m := range p.Program.Entries {
		if text := codegen.GenerateJSTypes(m.ID.Path, p.types[m.ID]); text != "" {
			path := nextTo(m, ".types.mjs")
			if err := writeGenerated(path, text); err != nil {
				return nil, err
			}
			written = append(written, path)
		}
	}
	return written, nil
}

// nextTo returns the path of a file that belongs to a module.
func nextTo(m *resolve.Module, ending string) string {
	base, _ := modules.SplitTarget(m.Source.Files[0].Path)
	return strings.TrimSuffix(base, ".rex") + ending
}

func writeGenerated(path, text string) error {
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		return errorf("cannot write %s: %v", path, err)
	}
	return nil
}
