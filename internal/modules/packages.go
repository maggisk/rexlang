package modules

import (
	"fmt"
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

// readFile returns the name and text of a file of the package, given its path
// in the directory of the modules.
func (l *loader) readFile(p *Package, rel string) *File {
	if p.isStd() && p.Src == "" {
		text, ok := stdlib.ReadFile(rel)
		if !ok {
			return nil
		}
		module := strings.ReplaceAll(strings.TrimSuffix(rel, ".rex"), "/", ".")
		return &File{Name: symbol.StdPackage + ":" + module, Text: text}
	}
	if p.Src == "" {
		return nil
	}
	path := filepath.Join(p.Src, filepath.FromSlash(rel))
	text, ok := l.read(path)
	if !ok {
		return nil
	}
	return &File{Name: l.display(path), Path: path, Text: text}
}

// read returns the contents of a file. It takes care that a file called Html.rex
// is not found as HTML.rex, which some file systems allow: that would be another
// module with the same contents.
func (l *loader) read(path string) (string, bool) {
	if text, ok := l.Contents[path]; ok {
		return text, true
	}
	dir, name := filepath.Split(path)
	names, ok := l.listings[dir]
	if !ok {
		names = map[string]bool{}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			names[e.Name()] = true
		}
		l.listings[dir] = names
	}
	if !names[name] {
		return "", false
	}
	text, err := os.ReadFile(path)
	return string(text), err == nil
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
	project := l.packages[""]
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
		script.deps[project.Name] = manifest.ResolvedDep{Name: project.Name, Path: project.Dir}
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
	if p := l.byDir[root]; p != nil {
		return p, nil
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
	if other := l.packages[p.Name]; other != nil && p.Name != "" {
		if other.isStd() {
			return fmt.Errorf("the package in %s cannot be called Std: that is the standard library", dir)
		}
		return fmt.Errorf("there are two packages called %s: %s uses %s, and %s uses %s. A program can only have one of them, so the rex.toml files have to agree. A rex.local.toml in the project can decide for all of them",
			p.Name, other.asker(), other.source, p.asker(), p.source)
	}
	if p.Name != "" {
		l.packages[p.Name] = p
	}
	l.byDir[dir] = p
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
	case name == from.Name:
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
	if p := l.byDir[dir]; p != nil {
		if p.source != dep.Source() && !p.Own {
			return nil, fmt.Errorf("%s uses the package %s from %s, but %s needs it from %s. A program can only have one of them, so the rex.toml files have to agree",
				p.asker(), p.Name, p.source, from.asking(), dep.Source())
		}
		return p, nil
	}
	m, err := manifest.Read(dir)
	if err != nil && l.hasManifest(dir) {
		return nil, err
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

// DependsOn reports whether the rex.toml of a package lists another one.
func DependsOn(p, other *Package) bool {
	for _, dep := range p.deps {
		if dep.Source() == other.source {
			return true
		}
	}
	return false
}
