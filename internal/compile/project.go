package compile

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/codegen"
	"github.com/maggisk/rexlang/internal/diag"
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

// manifestOf returns the rex.toml of a project that can be checked.
func manifestOf(dir string) (*manifest.Manifest, error) {
	m, err := manifest.Read(dir)
	if err != nil {
		return nil, errorf("%v", err)
	}
	if m.Package.Name == "" {
		return nil, errorf("rex.toml must have [package] name for rex check")
	}
	return m, nil
}

// TargetsOf returns the targets that the project in a directory is for, and which of them it has any module for. It is
// an error if there is none.
func TargetsOf(dir string) (targets, withModules []string, err error) {
	m, err := manifestOf(dir)
	if err != nil {
		return nil, nil, err
	}
	var problem error
	for _, target := range modules.Targets {
		if !slices.Contains(m.Package.Targets, target) {
			continue
		}
		targets = append(targets, target)
		if _, err := modules.ModulesOf(dir, target); err != nil {
			problem = errorf("%v", err)
		} else {
			withModules = append(withModules, target)
		}
	}
	if len(withModules) == 0 {
		return nil, nil, problem
	}
	return targets, withModules, nil
}

// CheckProject checks every module of the project in a directory.
func CheckProject(dir, target string) (*Project, error) {
	m, err := manifestOf(dir)
	if err != nil {
		return nil, err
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

// companionDirs returns the directories with companion files. Those have a certain ending, and rex check writes others
// that have it too: one that is called runtime, and one for the types of each module.
func (p *Project) companionDirs(ending, runtime string) []string {
	dirs := map[string]bool{}
	filepath.WalkDir(filepath.Join(p.Dir, "src"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ending) && d.Name() != runtime && !strings.HasSuffix(path, ".types"+ending) {
			dirs[filepath.Dir(path)] = true
		}
		return nil
	})
	return slices.Sorted(maps.Keys(dirs))
}

// CheckGo writes what the Go companion files refer to next to them, and builds
// them. It returns false if there are none.
func (p *Project) CheckGo() (bool, error) {
	dirs := p.companionDirs(".go", "rex_runtime.go")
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
	for _, dir := range dirs {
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
		path := nextTo(m.Source, ".types.go")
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

// CheckExternals looks at the externals that the target does not have. It returns those that only the other target has, sorted by name. If no
// target has one, or this one does not have one that is declared with platform, that is an error.
func (p *Project) CheckExternals() ([]string, error) {
	var others, problems []string
	var promised error
	for _, m := range p.Program.Entries {
		missing := ""
		for _, e := range m.Externals {
			switch {
			case p.isHere(e.Sym):
			case m.Platforms[e.Sym] != nil:
				if promised == nil {
					promised = p.promised(m, e)
				}
			case p.isForOtherTarget(e.Sym):
				others = append(others, e.Sym.Qualified())
			default:
				missing += "    " + e.Name + "\n"
			}
		}
		if missing != "" {
			base := strings.TrimSuffix(strings.TrimSuffix(m.Source.CompanionName, ".go"), ".mjs")
			problems = append(problems, fmt.Sprintf("The module %s has externals that neither %s.go nor %s.mjs has:\n\n%s\nWrite each of them for at least one target.", m.ID.Path, base, base, missing))
		}
	}
	slices.Sort(others)
	if promised != nil {
		return others, promised
	}
	if len(problems) > 0 {
		return others, errorf("%s", strings.Join(problems, "\n\n"))
	}
	return others, nil
}

// promised is the error for an external that a declaration promises and that the target does not have.
func (p *Project) promised(m *resolve.Module, e ast.ExternalDecl) error {
	var ext ir.DExternal
	for _, checked := range p.Types.Program.Entries {
		for _, x := range checked.Externals {
			if x.Sym == e.Sym {
				ext = ir.DExternal{Sym: x.Sym, Scheme: x.Scheme}
			}
		}
	}
	where, text := p.notWritten(ext)
	err := diag.Errorf("Not available", e.Line, "'%s' is declared with 'platform', so each target needs it, but %s. Write it:\n\n%s", e.Name, where, text)
	err.NotHere = true
	return m.Source.Report(err)
}

// CheckJavaScript writes the files that companion files in JavaScript can import. It returns their paths. If there are no
// companion files, it writes nothing.
func (p *Project) CheckJavaScript() ([]string, error) {
	const runtime = "rex_prelude.mjs"
	if len(p.companionDirs(".mjs", runtime)) == 0 {
		return nil, nil
	}
	prelude := filepath.Join(p.Dir, "src", runtime)
	written := []string{prelude}
	if err := writeGenerated(prelude, codegen.GenerateJSPrelude()); err != nil {
		return nil, err
	}
	for _, m := range p.Program.Entries {
		if text := codegen.GenerateJSTypes(m.ID.Path, p.types[m.ID]); text != "" {
			path := nextTo(m.Source, ".types.mjs")
			if err := writeGenerated(path, text); err != nil {
				return nil, err
			}
			written = append(written, path)
		}
	}
	return written, nil
}

// nextTo returns the path of a file that belongs to a module.
func nextTo(m *modules.Module, ending string) string {
	base, _ := modules.SplitTarget(m.Files[0].Path)
	return strings.TrimSuffix(base, ".rex") + ending
}

func writeGenerated(path, text string) error {
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		return errorf("cannot write %s: %v", path, err)
	}
	return nil
}
