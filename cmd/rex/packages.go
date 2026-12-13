package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/maggisk/rexlang/internal/manifest"
)

// ---------------------------------------------------------------------------
// rex init and rex install
// ---------------------------------------------------------------------------

// exitOnError ends the command if something went wrong.
func exitOnError(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runInit() {
	cwd, err := os.Getwd()
	exitOnError(err)
	manifestPath := filepath.Join(cwd, "rex.toml")
	if _, err := os.Stat(manifestPath); err == nil {
		fmt.Fprintln(os.Stderr, "rex.toml already exists")
		os.Exit(1)
	}
	name := manifest.NameFor(filepath.Base(cwd))
	if name == "" {
		name = "app"
	}
	content := fmt.Sprintf("[package]\nname = %q\nversion = \"0.1.0\"\n", name)
	exitOnError(os.WriteFile(manifestPath, []byte(content), 0644))
	fmt.Printf("Created rex.toml (package: %s)\n", name)
}

func runInstall(args []string) {
	cwd, err := os.Getwd()
	exitOnError(err)
	switch {
	case len(args) == 0: // everything in rex.toml
		exitOnError(installAllDeps(cwd))
	case len(args) == 2: // <url> <ref>
		exitOnError(addGitDep(cwd, args[0], args[1]))
	case len(args) == 1 && isURL(args[0]):
		exitOnError(fmt.Errorf("a package from Git needs a version, which is a tag or commit. Write: rex install %s <ref>", args[0]))
	case len(args) == 1:
		exitOnError(addPathDep(cwd, args[0]))
	default:
		fmt.Fprintln(os.Stderr, "Usage: rex install <path>")
		fmt.Fprintln(os.Stderr, "       rex install <git-url> <ref>")
		fmt.Fprintln(os.Stderr, "       rex install")
		os.Exit(1)
	}
}

// isURL reports whether an argument is the address of a repository and not a
// directory: https://host/path or git@host:path.
func isURL(s string) bool {
	if _, err := os.Stat(s); err == nil {
		return false
	}
	host, _, ok := strings.Cut(s, ":")
	return ok && !strings.ContainsAny(host, "/\\.") || ok && strings.Contains(host, "@")
}

// addPathDep adds a package in a local directory to rex.toml.
func addPathDep(projectRoot, path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(absPath, "src")); err != nil {
		return fmt.Errorf("%s has no src/ directory", absPath)
	}
	key, err := keyFor(absPath, filepath.Base(absPath))
	if err != nil {
		return err
	}
	relPath, err := filepath.Rel(projectRoot, absPath)
	if err != nil {
		relPath = absPath
	}
	if err := addDep(projectRoot, key, manifest.Dependency{Path: relPath}); err != nil {
		return err
	}
	fmt.Printf("Added %s = { path = \"%s\" }\n", key, relPath)
	return nil
}

// addGitDep adds a package in a Git repository to rex.toml, and installs it.
func addGitDep(projectRoot, url, ref string) error {
	// Its rex.toml says what it is called
	tmp, err := os.MkdirTemp("", "rex-install-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	dir := filepath.Join(tmp, "package")
	if err := clone(url, ref, dir); err != nil {
		return err
	}
	base := strings.TrimSuffix(strings.TrimRight(url, "/"), ".git")
	key, err := keyFor(dir, strings.TrimPrefix(base[strings.LastIndexAny(base, "/:")+1:], "rex-"))
	if err != nil {
		return err
	}
	if err := addDep(projectRoot, key, manifest.Dependency{Git: url, Ref: ref}); err != nil {
		return err
	}
	fmt.Printf("Added %s = { git = \"%s\", ref = \"%s\" }\n", key, url, ref)
	return installAllDeps(projectRoot)
}

// keyFor returns what the project is going to call the package in a directory:
// what its rex.toml says, or else something like the name of the place it is from.
func keyFor(dir, place string) (string, error) {
	if _, err := os.Stat(filepath.Join(dir, "rex.toml")); err == nil {
		m, err := manifest.Read(dir)
		if err != nil {
			return "", err
		}
		if m.Package.Name != "" {
			return manifest.Key(m.Package.Name), nil
		}
	}
	name := manifest.NameFor(place)
	if name == "" {
		return "", fmt.Errorf("the package has no name, and '%s' is not one either. Give it one in its rex.toml, as in:\n\n[package]\nname = \"text\"", place)
	}
	return manifest.Key(name), nil
}

// addDep writes a dependency to the rex.toml of the project.
func addDep(projectRoot, key string, dep manifest.Dependency) error {
	path := filepath.Join(projectRoot, "rex.toml")
	m := &manifest.Manifest{}
	if _, err := os.Stat(path); err == nil {
		if m, err = manifest.Read(projectRoot); err != nil {
			return err
		}
	}
	if key == manifest.Key(m.Package.Name) {
		return fmt.Errorf("the package is called %s, like this project. One of them needs another name", m.Package.Name)
	}
	if m.Deps == nil {
		m.Deps = map[string]manifest.Dependency{}
	}
	m.Deps[key] = dep
	var text bytes.Buffer
	if err := toml.NewEncoder(&text).Encode(m); err != nil {
		return fmt.Errorf("cannot write %s: %w", path, err)
	}
	return os.WriteFile(path, text.Bytes(), 0644)
}

// installAllDeps installs the dependencies of the project, and those of its
// dependencies. All of them end up in rex_modules of the project.
func installAllDeps(projectRoot string) error {
	_, deps, err := manifest.Load(projectRoot)
	if err != nil {
		return err
	}
	if len(deps) == 0 {
		fmt.Println("No dependencies to install.")
		return nil
	}
	overrides, err := manifest.Overrides(projectRoot)
	if err != nil {
		return err
	}
	// Some file systems take Text and text for one directory
	installed := map[string]manifest.ResolvedDep{}
	seen := map[string]bool{}
	for len(deps) > 0 {
		dep := deps[0]
		deps = deps[1:]
		dir := dep.Dir(projectRoot)
		if dep.Path == "" {
			other, ok := installed[strings.ToLower(dep.Name)]
			if ok && (other.Name != dep.Name || other.Source() != dep.Source()) {
				return fmt.Errorf("%s is needed from %s, and %s from %s. Both belong in %s, so the rex.toml files have to agree", other.Name, other.Source(), dep.Name, dep.Source(), dir)
			}
			installed[strings.ToLower(dep.Name)] = dep
		}
		if seen[dir] {
			continue
		}
		seen[dir] = true
		if dep.Path != "" {
			fmt.Printf("  %s → %s (local)\n", dep.Name, dep.Path)
		} else if err := installGitDep(projectRoot, dep.Name, dep.Git, dep.Ref); err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(dir, "rex.toml")); err != nil {
			continue
		}
		m, err := manifest.Read(dir)
		if err != nil {
			return err
		}
		more, err := m.Resolve(dir, overrides, dep.Boundary(projectRoot))
		if err != nil {
			return err
		}
		deps = append(deps, more...)
	}
	return nil
}

// installGitDep puts a package from Git into rex_modules. What is there stays
// until the new copy is complete.
func installGitDep(projectRoot, name, url, ref string) error {
	// This replaces a directory, so it checks again that it is the right one
	modules := filepath.Join(projectRoot, "rex_modules")
	dest := filepath.Join(modules, name)
	if err := manifest.CheckName(name); err != nil {
		return err
	}
	if filepath.Dir(dest) != modules || filepath.Base(dest) != name {
		return fmt.Errorf("the package '%s' would not be in %s", name, modules)
	}

	if err := checkModulesDir(modules); err != nil {
		return err
	}
	if hasVersion(dest, url, ref) {
		fmt.Printf("  %s@%s (up to date)\n", name, ref)
		return nil
	}
	fmt.Printf("  %s@%s ... ", name, ref)
	if err := replaceWithClone(modules, dest, url, ref); err != nil {
		fmt.Println("failed")
		return fmt.Errorf("cannot install %s: %w", name, err)
	}
	fmt.Println("ok")
	return nil
}

// hasVersion reports whether a directory is the copy of a repository at a tag or
// commit.
func hasVersion(dir, url, ref string) bool {
	// Without this, git would look at the repository of the project
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return false
	}
	out, err := exec.Command("git", "-C", dir, "config", "--get", "remote.origin.url").Output()
	if origin := strings.TrimSpace(string(out)); err != nil || origin != url && !sameDir(origin, url) {
		return false
	}
	out, err = exec.Command("git", "-C", dir, "tag", "--points-at", "HEAD").Output()
	for _, tag := range strings.Fields(string(out)) {
		if err == nil && tag == ref {
			return true
		}
	}
	out, err = exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	return err == nil && len(ref) >= 7 && strings.HasPrefix(string(out), ref)
}

// sameDir reports whether two addresses are one directory. Git writes down the
// whole path.
func sameDir(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// checkModulesDir makes sure that rex_modules is a directory of the project or
// not there yet. As a link it would lead to directories that are none of rex's
// business, and packages would replace those of the same name.
func checkModulesDir(modules string) error {
	info, err := os.Lstat(modules)
	switch {
	case os.IsNotExist(err):
		return nil
	case err != nil:
		return err
	case info.Mode()&os.ModeSymlink != 0:
		target, _ := os.Readlink(modules)
		return fmt.Errorf("%s is a link to %s, and installing would replace directories there. Remove the link, then rex install makes a directory", modules, target)
	case info.Mode().IsRegular():
		return fmt.Errorf("%s is a file, but has to be a directory. Give it another name", modules)
	case !info.IsDir():
		return fmt.Errorf("%s has to be a directory", modules)
	}
	return nil
}

// replaceWithClone puts a version of a repository in dest, which is in modules.
// If that does not work, dest stays as it is.
func replaceWithClone(modules, dest, url, ref string) error {
	if err := checkModulesDir(modules); err != nil {
		return err
	}
	if err := os.MkdirAll(modules, 0755); err != nil {
		return err
	}
	// Next to dest, because a directory cannot always be moved to another disk
	tmp, err := os.MkdirTemp(modules, ".installing-*")
	if err != nil {
		return err
	}
	fresh, old := filepath.Join(tmp, "new"), filepath.Join(tmp, "old")
	err = clone(url, ref, fresh)
	if err == nil {
		// Getting it can take a while, so look again
		err = checkModulesDir(modules)
	}
	if err == nil {
		err = replaceDir(dest, fresh, old, os.Rename)
	}
	if _, lost := err.(oldCopyMoved); !lost {
		os.RemoveAll(tmp)
	}
	return err
}

// oldCopyMoved says that a directory could neither be replaced nor put back.
type oldCopyMoved struct {
	dest, old string
	err       error
}

func (e oldCopyMoved) Error() string {
	return fmt.Sprintf("%v\nThe version that was in %s is now in %s", e.err, e.dest, e.old)
}

// replaceDir moves the directory fresh to dest. What is in dest moves to old, and
// back if something goes wrong.
func replaceDir(dest, fresh, old string, rename func(from, to string) error) error {
	moved := true
	if err := rename(dest, old); os.IsNotExist(err) {
		moved = false
	} else if err != nil {
		return err
	}
	err := rename(fresh, dest)
	if err != nil && moved && rename(old, dest) != nil {
		return oldCopyMoved{dest, old, err}
	}
	return err
}

// clone copies a version of a Git repository, which is a tag or a commit, to a
// directory that does not exist yet.
func clone(url, ref, dir string) error {
	if err := manifest.CheckGit(url, ref); err != nil {
		return err
	}
	if exec.Command("git", "clone", "--quiet", "--depth=1", "--branch", ref, "--", url, dir).Run() == nil {
		return nil
	}
	// It is no tag, so it can only be a commit, and those need everything
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if out, err := exec.Command("git", "clone", "--quiet", "--no-checkout", "--", url, dir).CombinedOutput(); err != nil {
		return fmt.Errorf("git cannot get %s at %s:\n%s", url, ref, strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command("git", "-C", dir, "checkout", "--quiet", "--detach", ref, "--").CombinedOutput(); err != nil {
		return fmt.Errorf("%s has no version %s:\n%s", url, ref, strings.TrimSpace(string(out)))
	}
	return nil
}
