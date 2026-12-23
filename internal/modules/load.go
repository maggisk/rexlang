package modules

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/manifest"
	"github.com/maggisk/rexlang/internal/stdlib"
	"github.com/maggisk/rexlang/internal/symbol"
)

// Config says what to load.
type Config struct {
	Target string // native or browser
	// Entries are the files that were asked for. Their tests count.
	Entries []string
	// Dir is the directory that relative paths start from, or "" for the current
	// one.
	Dir string
	// Contents replaces what is on disk, by absolute path. An editor has files
	// that are not saved yet.
	Contents map[string]string
}

type loader struct {
	Config
	cwd       string
	root      string // of the project that is being compiled
	std       *Package
	packages  []*Package        // but not the standard library
	overrides map[string]string // of the project, see manifest.Overrides
	listings  map[string]map[string]bool

	modules  map[moduleKey]*Module
	loading  []*Module // from the entry to the module that is being loaded
	order    []*Module
	forTests bool
	warnings []*diag.Diagnostic
	errs     []*diag.Diagnostic
}

type moduleKey struct {
	pkg  *Package
	path string
}

const importError = "Import error"

// Load loads a program. An error is a *diag.Diagnostic or diag.Errors: what is wrong in one file says nothing about
// others. Then the program has the modules that were found, in any order and without what is missing.
func Load(config Config) (*Program, error) {
	cwd := config.Dir
	if cwd == "" {
		var err error
		if cwd, err = os.Getwd(); err != nil {
			return &Program{Target: config.Target}, diag.Of(err)
		}
	}
	std := &Package{Name: symbol.StdPackage}
	l := &loader{
		Config:   config,
		cwd:      cwd,
		std:      std,
		listings: map[string]map[string]bool{},
		modules:  map[moduleKey]*Module{},
	}
	incomplete := func() *Program {
		return &Program{Target: config.Target, Modules: slices.Collect(maps.Values(l.modules)), Warnings: l.warnings}
	}
	var entries []*Module
	for _, name := range config.Entries {
		m, err := l.entry(name)
		if err != nil {
			l.errs = append(l.errs, diag.All(err)...)
			continue
		}
		entries = append(entries, m)
	}
	if len(l.errs) > 0 {
		return incomplete(), diag.Together(l.errs)
	}
	// A test can import a module that imports the one it tests. So this comes
	// when all entries are complete.
	l.forTests = true
	for _, m := range entries {
		l.imports(m, true)
	}
	if len(l.errs) > 0 {
		return incomplete(), diag.Together(l.errs)
	}
	p := &Program{Target: config.Target, Modules: l.order, Entries: entries, Warnings: l.warnings}
	p.Prelude = l.modules[moduleKey{std, symbol.PreludePath}]
	for _, m := range l.order {
		if pkg := m.Package; !pkg.isStd() && !slices.Contains(p.Packages, pkg) {
			p.Packages = append(p.Packages, pkg)
		}
	}
	return p, nil
}

// entry loads the module in a file that was asked for.
func (l *loader) entry(name string) (*Module, error) {
	fail := func(err error) error {
		return &diag.Diagnostic{Kind: "Error", Msg: err.Error(), File: name}
	}
	if filepath.Ext(name) != ".rex" {
		return nil, fail(fmt.Errorf("this is not a Rex file: its name does not end with .rex"))
	}
	path := filepath.Clean(name)
	if !filepath.IsAbs(path) {
		path = filepath.Join(l.cwd, path)
	}
	if _, ok := l.Contents[path]; !ok {
		if _, err := os.Stat(path); err != nil {
			return nil, fail(fmt.Errorf("cannot read the file: %w", unwrapPathError(err)))
		}
	}
	pkg, module, err := l.projectOf(path)
	if err != nil {
		return nil, fail(err)
	}
	if !pkg.isStd() || module != symbol.PreludePath {
		if _, err := l.load(l.std, symbol.PreludePath); err != nil {
			return nil, err
		}
	}
	var m *Module
	if pkg.Src == "" {
		var files []*File
		if files, err = l.filesNextTo(path, name); err != nil {
			return nil, fail(err)
		}
		m, err = l.loadFiles(pkg, module, files)
	} else {
		m, err = l.load(pkg, module)
	}
	if err != nil {
		if diag.Of(err).File == "" {
			return nil, fail(err)
		}
		return nil, err
	}
	m.Entry = true
	for _, f := range m.Files {
		if f.Path == path {
			f.Name = name
		}
	}
	return m, nil
}

func unwrapPathError(err error) error {
	if pathErr, ok := err.(*fs.PathError); ok {
		return pathErr.Err
	}
	return err
}

// filesNextTo returns the files of the module that a file outside of any src
// directory is part of. name is what the user calls the file.
func (l *loader) filesNextTo(path, name string) ([]*File, error) {
	base, _ := SplitTarget(path)
	baseName, _ := SplitTarget(name)
	var files []*File
	for _, ending := range []string{".rex", "." + l.Target + ".rex"} {
		f, err := l.read(strings.TrimSuffix(base, ".rex")+ending, strings.TrimSuffix(baseName, ".rex")+ending)
		if err != nil {
			return nil, err
		}
		if f != nil {
			files = append(files, f)
		}
	}
	return files, nil
}

// load returns a module of a package, with everything it imports. If there is an
// error, the module can be incomplete or nil. Errors in what it imports are only in l.errs.
func (l *loader) load(pkg *Package, path string) (*Module, error) {
	if m := l.modules[moduleKey{pkg, path}]; m != nil {
		if i := slices.Index(l.loading, m); i >= 0 {
			return m, l.circular(append(slices.Clone(l.loading[i:]), m))
		}
		return m, nil
	}
	rel := strings.ReplaceAll(path, ".", "/")
	var files []*File
	for _, ending := range []string{".rex", "." + l.Target + ".rex"} {
		f, err := l.readFile(pkg, rel+ending)
		if err != nil {
			return nil, err
		}
		if f != nil {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		return nil, l.notFound(pkg, path)
	}
	return l.loadFiles(pkg, path, files)
}

func (l *loader) loadFiles(pkg *Package, path string, files []*File) (*Module, error) {
	m := &Module{
		ID:       &symbol.Module{Package: pkg.Name, Path: path, Own: pkg.Own},
		Package:  pkg,
		Files:    files,
		Imports:  map[string]*Module{},
		ForTests: l.forTests,
	}
	l.modules[moduleKey{pkg, path}] = m
	if err := m.parse(); err != nil {
		return m, err
	}
	if hasExternals(m.Decls) {
		var err error
		if m.Companion, m.CompanionName, err = l.companion(pkg, path); err != nil {
			return m, err
		}
	}
	l.loading = append(l.loading, m)
	l.imports(m, false)
	l.loading = l.loading[:len(l.loading)-1]
	l.order = append(l.order, m)
	return m, nil
}

// imports loads what a module imports, or what its tests do. Errors go to l.errs.
func (l *loader) imports(m *Module, inTests bool) {
	for _, imp := range importsOf(m.Decls, inTests) {
		if m.Imports[imp.Module] != nil {
			continue
		}
		imported, err := l.imported(m, imp)
		m.Imports[imp.Module] = imported
		if err != nil {
			if diag.Of(err).File != "" { // in another file
				l.errs = append(l.errs, diag.All(err)...)
				continue
			}
			var other *otherTarget
			errors.As(err, &other)
			file, _ := m.Locate(imp.Line)
			if base, only := SplitTarget(file.Name); only == "" && other != nil {
				err = fmt.Errorf("%w. What needs it belongs in %s.%s.rex", err, strings.TrimSuffix(base, ".rex"), other.only)
			}
			l.errs = append(l.errs, m.Report(&diag.Diagnostic{Kind: importError, Msg: err.Error(), Line: imp.Line, At: imp.ModuleAt, NotHere: other != nil}))
		}
	}
}

// imported returns the module that an import statement names.
func (l *loader) imported(m *Module, imp ast.Import) (*Module, error) {
	pkg, path := m.Package, imp.Module
	if name, rest, ok := strings.Cut(imp.Module, ":"); ok {
		var err error
		if pkg, err = l.dependency(m.Package, name); err != nil {
			return nil, err
		}
		path = rest
	} else if pkg.Src == "" && !pkg.isStd() {
		if src := srcAround(m, path); src != "" {
			dir := filepath.Dir(src)
			return nil, fmt.Errorf("cannot import %s: it is in %s, but %s has no rex.toml, which makes it a project. 'rex init' there creates one", path, l.display(src), l.display(dir))
		}
		return nil, fmt.Errorf("cannot import %s: the modules of a project are files in its src directory, and this file is not in one", imp.Module)
	}
	return l.load(pkg, path)
}

// srcAround returns the directory src around a module that has the file of another one, or "". It is for modules that
// belong to no project.
func srcAround(m *Module, path string) string {
	file := m.Files[0].Path
	for dir := filepath.Dir(file); filepath.Dir(dir) != dir; dir = filepath.Dir(dir) {
		if filepath.Base(dir) != "src" {
			continue
		}
		base := filepath.Join(dir, filepath.FromSlash(strings.ReplaceAll(path, ".", "/")))
		for _, end := range []string{".rex", ".native.rex", ".browser.rex"} {
			if _, err := os.Stat(base + end); err == nil {
				return dir
			}
		}
	}
	return ""
}

// circular describes modules that import each other. The last one is the first
// one again.
func (l *loader) circular(cycle []*Module) error {
	names := make([]string, len(cycle))
	for i, m := range cycle {
		names[i] = m.ID.String()
	}
	return fmt.Errorf("circular import: %s. Modules cannot import each other, so move what they both need to another module", strings.Join(names, " -> "))
}

// otherTarget is the error for a module that only exists for the other target.
type otherTarget struct{ module, only, target string }

func (e *otherTarget) Error() string {
	return fmt.Sprintf("the module %s is only for the %s target, and this is the %s target", e.module, e.only, e.target)
}

// notFound explains why a module cannot be loaded.
func (l *loader) notFound(pkg *Package, path string) error {
	id := symbol.Module{Package: pkg.Name, Path: path, Own: pkg.Own}
	rel := strings.ReplaceAll(path, ".", "/")
	for _, t := range Targets {
		if f, _ := l.readFile(pkg, rel+"."+t+".rex"); t != l.Target && f != nil {
			return &otherTarget{module: id.String(), only: t, target: l.Target}
		}
	}
	if pkg.isStd() {
		return fmt.Errorf("unknown module: there is no %s in the standard library%s", &id, diag.DidYouMean(path, stdlib.Modules()))
	}
	looked := l.display(filepath.Join(pkg.Src, filepath.FromSlash(rel)+".rex"))
	return fmt.Errorf("module not found: %s should be in %s%s", &id, looked, diag.DidYouMean(path, modulesIn(pkg.Src)))
}

// modulesIn returns the modules in a src directory.
func modulesIn(src string) []string {
	found := map[string]bool{}
	filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".rex") {
			base, _ := SplitTarget(path)
			found[modulePath(src, base)] = true
		}
		return nil
	})
	return slices.Collect(maps.Keys(found))
}

// companion returns the file that implements the externals of a module, or nil,
// and what it should be called.
func (l *loader) companion(pkg *Package, path string) (*File, string, error) {
	rel := strings.ReplaceAll(path, ".", "/")
	switch {
	case l.Target == "browser":
		rel += ".mjs"
	case pkg.isStd():
		rel = strings.ToLower(path) + ".go"
	default:
		rel += ".go"
	}
	name := ""
	if pkg.Src != "" {
		name = l.display(filepath.Join(pkg.Src, filepath.FromSlash(rel)))
	}
	file, err := l.readFile(pkg, rel)
	return file, name, err
}

// ModulesOf returns the files of all modules in the project in a directory, for
// Config.Entries.
func ModulesOf(dir, target string) ([]string, error) {
	if _, err := manifest.Read(dir); err != nil {
		return nil, err
	}
	src := filepath.Join(dir, "src")
	if !isDir(src) {
		return nil, fmt.Errorf("no src/ directory found")
	}
	files := map[string]string{} // by module
	others := false              // there are files for the other target
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".rex") {
			return err
		}
		base, only := SplitTarget(path)
		if only == "" || only == target && files[modulePath(src, base)] == "" {
			files[modulePath(src, base)] = path
		}
		others = others || only != "" && only != target
		return nil
	})
	if err != nil {
		return nil, err
	}
	switch {
	case len(files) == 0 && others:
		return nil, fmt.Errorf("no .rex files for the %s target found in src/", target)
	case len(files) == 0:
		return nil, fmt.Errorf("no .rex files found in src/")
	}
	entries := slices.Sorted(maps.Values(files))
	return entries, nil
}
