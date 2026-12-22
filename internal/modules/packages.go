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

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/manifest"
	"github.com/maggisk/rexlang/internal/stdlib"
	"github.com/maggisk/rexlang/internal/symbol"
)

// Package is where modules come from: a project with a rex.toml, the standard
// library, or a file on its own.
type Package struct {
	Name string // as in its rex.toml, "Std", or ""
	Dir  string // the directory of its rex.toml, or ""
	// Src is the directory of its modules. It is "" for the standard library
	// that is part of the compiler, and for a file that has no modules next to
	// it.
	Src string
	Own bool // the project that is being compiled

	Requires map[string]string // Go modules that its companion files need

	deps    map[string]manifest.ResolvedDep
	source  string // what the dependency that brought it in asks for
	askedBy string // the package that did
}

func (p *Package) isStd() bool { return p.Name == symbol.StdPackage }

// readFile returns a file of the package, given its path in the directory of the
// modules, or nil if there is none.
func (l *loader) readFile(p *Package, rel string) (*File, error) {
	if p.isStd() && p.Src == "" {
		text, ok := stdlib.ReadFile(rel)
		if !ok {
			return nil, nil
		}
		module := strings.ReplaceAll(strings.TrimSuffix(rel, ".rex"), "/", ".")
		return &File{Name: symbol.StdPackage + ":" + module, Text: text}, nil
	}
	if p.Src == "" {
		return nil, nil
	}
	path := filepath.Join(p.Src, filepath.FromSlash(rel))
	if _, unsaved := l.Contents[path]; !unsaved {
		if ok, err := l.exists(p.Src, filepath.FromSlash(rel)); !ok {
			return nil, err
		}
	}
	return l.read(path, l.display(path))
}

// read returns a file with the name that it has in messages, or nil if there is
// none.
func (l *loader) read(path, name string) (*File, error) {
	text, ok := l.Contents[path]
	if !ok {
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		} else if err != nil {
			return nil, cannotRead(name, err)
		}
		text = string(data)
	}
	// Some editors start a file with a byte order mark, which is no part of the text
	return &File{Name: name, Path: path, Text: strings.TrimPrefix(text, "\ufeff")}, nil
}

func cannotRead(name string, err error) error {
	return fmt.Errorf("cannot read %s: %w", name, unwrapPathError(err))
}

// exists reports whether there is a file with exactly this path in a directory.
// Some file systems also find pages/HOME.rex if it is called Pages/Home.rex, but
// that would be another module with the same contents.
func (l *loader) exists(dir, rel string) (bool, error) {
	for _, name := range strings.Split(rel, string(filepath.Separator)) {
		names, ok := l.listings[dir]
		if !ok {
			names = map[string]bool{}
			entries, err := os.ReadDir(dir)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return false, cannotRead(l.display(dir), err)
			}
			for _, e := range entries {
				names[e.Name()] = true
			}
			l.listings[dir] = names
		}
		if !names[name] {
			return false, nil
		}
		dir = filepath.Join(dir, name)
	}
	return true, nil
}

// display returns what to call a file in messages.
func (l *loader) display(path string) string {
	rel, err := filepath.Rel(l.cwd, path)
	if err != nil || strings.HasPrefix(rel, filepath.Join("..", "..", "..")) {
		return path
	}
	return rel
}

// targets that a file can be for, as in Foo.browser.rex.
var targets = []string{"native", "browser"}

// SplitTarget returns the path of the file that belongs to all targets, and the
// target if the given one is only for that: Foo.rex and browser for
// Foo.browser.rex.
func SplitTarget(path string) (base, target string) {
	name := strings.TrimSuffix(path, ".rex")
	for _, t := range targets {
		if rest, ok := strings.CutSuffix(name, "."+t); ok && filepath.Base(rest) != "" {
			return rest + ".rex", t
		}
	}
	return path, ""
}

// projectOf returns the package that an entry file belongs to, and the path of
// its module there.
func (l *loader) projectOf(entry string) (*Package, string, error) {
	base, _ := SplitTarget(entry)
	dir := filepath.Dir(entry)

	// A file of the standard library is the module of that name, and then the
	// other ones come from the same place.
	for d := dir; filepath.Dir(d) != d; d = filepath.Dir(d) {
		if filepath.Base(d) == "rexfiles" && filepath.Base(filepath.Dir(d)) == "stdlib" {
			l.std.Src = d
			return l.std, modulePath(d, base), nil
		}
	}

	root := manifest.FindProjectRoot(dir)
	if root == "" {
		root = manifest.FindProjectRoot(l.cwd)
	}
	project := &Package{Own: true}
	if root != "" {
		var err error
		if project, err = l.ownPackage(root); err != nil {
			return nil, "", err
		}
	}
	if project.Src != "" && inside(project.Src, entry) {
		return project, modulePath(project.Src, base), nil
	}
	// A file outside src/ is no module of the project, but can use its packages
	script := &Package{Own: true, Dir: project.Dir, deps: maps.Clone(project.deps), Requires: project.Requires}
	if project.Name != "" {
		if script.deps == nil {
			script.deps = map[string]manifest.ResolvedDep{}
		}
		key := manifest.Key(project.Name)
		script.deps[key] = manifest.ResolvedDep{Name: key, Path: project.Dir}
	}
	if src := filepath.Join(l.cwd, "src"); inside(src, entry) {
		script.Src = src
		return script, modulePath(src, base), nil
	}
	return script, modulePath(dir, base), nil
}

func inside(dir, path string) bool {
	return strings.HasPrefix(path, dir+string(filepath.Separator))
}

// modulePath returns the path of the module in a file: Pages.Home for
// src/Pages/Home.rex.
func modulePath(src, file string) string {
	rel, _ := filepath.Rel(src, strings.TrimSuffix(file, ".rex"))
	return strings.ReplaceAll(filepath.ToSlash(rel), "/", ".")
}

// ownPackage returns the project that is being compiled.
func (l *loader) ownPackage(root string) (*Package, error) {
	if i := slices.IndexFunc(l.packages, func(p *Package) bool { return p.Own && p.Dir == root }); i >= 0 {
		return l.packages[i], nil
	}
	m, err := manifest.Read(root)
	if err != nil {
		return nil, err
	}
	if l.overrides, err = manifest.Overrides(root); err != nil {
		return nil, err
	}
	l.root = root
	p := &Package{Name: m.Package.Name, Own: true, source: root, askedBy: m.Package.Name}
	return p, l.add(p, root, m, "")
}

// add registers a package with what its rex.toml says. boundary is as in
// manifest.Resolve.
func (l *loader) add(p *Package, dir string, m *manifest.Manifest, boundary string) error {
	p.Dir = dir
	if src := filepath.Join(dir, "src"); isDir(src) {
		p.Src = src
	}
	p.deps = map[string]manifest.ResolvedDep{}
	if m != nil {
		deps, err := m.Resolve(dir, l.overrides, boundary)
		if err != nil {
			return err
		}
		for _, d := range deps {
			p.deps[d.Name] = d
		}
		p.Requires = m.Go.Requires
	}
	if other := l.packageCalled(p.Name); other != nil {
		return fmt.Errorf("there are two packages called %s: %s uses %s, and %s uses %s. A program can only have one of them, so the rex.toml files have to agree. A rex.local.toml in the project can decide for all of them",
			p.Name, other.asker(), other.source, p.asker(), p.source)
	}
	l.packages = append(l.packages, p)
	return nil
}

// packageCalled returns the package with a name, or nil.
func (l *loader) packageCalled(name string) *Package {
	for _, p := range l.packages {
		if p.Name == name && name != "" {
			return p
		}
	}
	return nil
}

func (p *Package) asker() string {
	if p.askedBy == "" {
		return "the project"
	}
	return p.askedBy
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// dependency returns the package that another one calls by a name.
func (l *loader) dependency(from *Package, name string) (*Package, error) {
	switch {
	case name == symbol.StdPackage:
		return l.std, nil
	case name == manifest.Key(from.Name):
		return from, nil
	}
	dep, ok := from.deps[name]
	if !ok {
		where := "rex.toml"
		if from.Dir == "" {
			return nil, fmt.Errorf("unknown package '%s': there is no rex.toml that says where it is", name)
		}
		where = l.display(filepath.Join(from.Dir, where))
		return nil, fmt.Errorf("unknown package '%s': it is not in the [dependencies] of %s%s", name, where,
			diag.DidYouMean(name, slices.Collect(maps.Keys(from.deps))))
	}
	dir := dep.Dir(l.root)
	if !isDir(filepath.Join(dir, "src")) {
		if dep.Path == "" {
			return nil, fmt.Errorf("the package '%s' is not installed yet. Run: rex install", name)
		}
		return nil, fmt.Errorf("the package '%s' should be in %s, but there is no src directory in it", name, l.display(dir))
	}
	for _, p := range l.packages {
		if p.is(dep) {
			return p, nil
		}
		if sameDir(p.Dir, dir) { // of rex_modules, where only one version fits
			return nil, fmt.Errorf("%s uses the package %s from %s, but %s needs it from %s. A program can only have one of them, so the rex.toml files have to agree",
				p.asker(), p.Name, p.source, from.asking(), dep.Source())
		}
	}
	if dep.Path == "" {
		// Somebody can have changed rex.toml since, also by changing to another branch
		if source := manifest.InstalledSource(dir); source != "" && source != dep.Source() {
			path := filepath.Join(from.Dir, "rex.toml")
			l.warnings = append(l.warnings, &diag.Diagnostic{Severity: diag.Warning, Path: path, File: l.display(path),
				Msg: fmt.Sprintf("rex_modules has the package %s from %s, but %s needs it from %s. Run: rex install", name, source, from.asking(), dep.Source())})
		}
	}
	m, unknown, err := manifest.ReadPackage(dir)
	if err != nil && l.hasManifest(dir) {
		return nil, err
	}
	if unknown != nil {
		path := filepath.Join(dir, "rex.toml")
		l.warnings = append(l.warnings, &diag.Diagnostic{Severity: diag.Warning, Path: path, File: l.display(path), Msg: unknown.Error()})
	}
	p := &Package{Name: name, source: dep.Source(), askedBy: from.asking()}
	if m != nil && m.Package.Name != "" {
		p.Name = m.Package.Name
	}
	return p, l.add(p, dir, m, dep.Boundary(l.root))
}

// asking returns what to call a package that has dependencies.
func (p *Package) asking() string {
	if p.Name == "" {
		return "the project"
	}
	return p.Name
}

func (l *loader) hasManifest(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "rex.toml"))
	return err == nil
}

// is reports whether a dependency is this package. Two dependencies on one
// directory or on one version of a repository are the same package, whatever they
// call it.
func (p *Package) is(dep manifest.ResolvedDep) bool {
	if dep.Path == "" {
		return p.source == dep.Source()
	}
	return sameDir(p.Dir, dep.Path)
}

func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return a == b || errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// Spelling returns what a module writes to import another one, or "" if it
// cannot: its package has to depend on the one of the other module.
func (m *Module) Spelling(other *Module) string {
	from, to := m.Package, other.Package
	switch {
	case to.isStd():
		return symbol.StdPackage + ":" + other.ID.Path
	case from == to:
		return other.ID.Path
	}
	for _, name := range slices.Sorted(maps.Keys(from.deps)) {
		if to.is(from.deps[name]) {
			return name + ":" + other.ID.Path
		}
	}
	return ""
}
