package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// folders are throwaway projects and Git repositories in one temporary
// directory. Nothing in these tests may point to anywhere else: installing
// replaces directories.
type folders struct {
	t   *testing.T
	dir string
}

// newFolders writes files, or makes a directory for a name with / at its end. In
// files called rex.toml, $DIR is the directory of all
// the folders.
func newFolders(t *testing.T, files map[string]string) folders {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	f := folders{t, t.TempDir()}
	for name, text := range files {
		f.write(name, text)
	}
	return f
}

func (f folders) path(name string) string { return filepath.Join(f.dir, name) }

func (f folders) write(name, text string) {
	f.t.Helper()
	if strings.HasSuffix(name, ".toml") {
		text = strings.ReplaceAll(text, "$DIR", f.dir)
	}
	if strings.HasSuffix(name, "/") {
		if err := os.MkdirAll(f.path(name), 0755); err != nil {
			f.t.Fatal(err)
		}
		return
	}
	if err := os.MkdirAll(filepath.Dir(f.path(name)), 0755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(f.path(name), []byte(text), 0644); err != nil {
		f.t.Fatal(err)
	}
}

func (f folders) read(name string) string {
	data, err := os.ReadFile(f.path(name))
	if err != nil {
		return err.Error()
	}
	return string(data)
}

// commit makes a folder a repository, if it is none yet, and commits everything
// in it with a tag.
func (f folders) commit(name, tag string) {
	f.t.Helper()
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"commit", "-qm", tag}, {"tag", tag}} {
		settings := []string{"-C", f.path(name), "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "init.defaultBranch=main", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}
		if out, err := exec.Command("git", append(settings, args...)...).CombinedOutput(); err != nil {
			f.t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

// modules returns what is in rex_modules of the app.
func (f folders) modules() string {
	entries, _ := os.ReadDir(f.path("app/rex_modules"))
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return strings.Join(names, " ")
}

func rexToml(name string, deps ...string) string {
	return fmt.Sprintf("[package]\nname = %q\n\n[dependencies]\n%s\n", name, strings.Join(deps, "\n"))
}

func gitDep(name, repo, ref string) string {
	return fmt.Sprintf("%q = { git = \"$DIR/%s\", ref = %q }", name, repo, ref)
}

const mainPrintingPage = "import Std:IO (println)\nimport lib:Page (page)\n\nexport\nmain _ =\n    let _ = println page\n    in 0\n"

// A package can have dependencies of its own. Installing the project gets those
// too.
func TestInstallDependenciesOfDependencies(t *testing.T) {
	f := newFolders(t, map[string]string{
		"util/rex.toml":     rexToml("util"),
		"util/src/Text.rex": "export\nexclaim s = s ++ \"!\"\n",
		"lib/rex.toml":      rexToml("lib", gitDep("util", "util", "v1")),
		"lib/src/Page.rex":  "import util:Text (exclaim)\n\nexport\npage = exclaim \"hi\"\n",
		"app/rex.toml":      rexToml("app", gitDep("lib", "lib", "v1")),
		"app/src/Main.rex":  mainPrintingPage,
	})
	f.commit("util", "v1")
	f.commit("lib", "v1")

	app := f.path("app")
	if r := rex(t, app, "src/Main.rex"); r.exit != 1 || !strings.Contains(r.stderr, "'lib' is not installed yet. Run: rex install") {
		t.Errorf("before: %+v", r)
	}
	if r := rex(t, app, "install"); r.exit != 0 || !strings.Contains(r.stdout, "lib@v1 ... ok") || !strings.Contains(r.stdout, "util@v1 ... ok") {
		t.Fatalf("install: %+v", r)
	}
	if r := rex(t, app, "src/Main.rex"); r.exit != 0 || r.stdout != "hi!\n" {
		t.Errorf("after: %+v", r)
	}
	if r := rex(t, app, "install"); r.exit != 0 || !strings.Contains(r.stdout, "lib@v1 (up to date)") || !strings.Contains(r.stdout, "util@v1 (up to date)") {
		t.Errorf("again: %+v", r)
	}
}

// The names in the rex.toml of a package become names of directories that
// installing replaces. A package is somebody else's, so it must not be able to
// choose any but its own.
func TestInstallStaysInItsDirectory(t *testing.T) {
	for _, name := range []string{"../src", "../../precious", "..", ".", "", "a/../../src", "a/b", "a\\b", ".git", "-x", "1a", "a b", "ä"} {
		t.Run(name, func(t *testing.T) {
			f := newFolders(t, map[string]string{
				"evil/rex.toml":        rexToml("evil"),
				"evil/src/E.rex":       "x = 1\n",
				"lib/rex.toml":         rexToml("lib", gitDep(name, "evil", "v1")),
				"lib/src/Page.rex":     "export\npage = \"hi\"\n",
				"app/rex.toml":         rexToml("app", gitDep("lib", "lib", "v1")),
				"app/src/Main.rex":     mainPrintingPage,
				"app/.git/config":      "mine",
				"precious/novel.txt":   "mine",
				"app/rex_modules/keep": "mine",
			})
			f.commit("evil", "v1")
			f.commit("lib", "v1")
			r := rex(t, f.path("app"), "install")
			if r.exit != 1 || !strings.Contains(r.stderr, "cannot be the name of a package") || !strings.Contains(r.stderr, filepath.Join("lib", "rex.toml")) {
				t.Errorf("%+v", r)
			}
			for _, file := range []string{"app/.git/config", "precious/novel.txt", "app/rex_modules/keep"} {
				if f.read(file) != "mine" {
					t.Errorf("%s is gone", file)
				}
			}
			if f.read("app/src/Main.rex") != mainPrintingPage || f.modules() != "keep lib" {
				t.Errorf("changed the project. rex_modules has: %s", f.modules())
			}
			// Other commands say so too
			if r := rex(t, f.path("app"), "src/Main.rex"); r.exit != 1 || !strings.Contains(r.stderr, "cannot be the name of a package") {
				t.Errorf("running: %+v", r)
			}
		})
	}
}

// The check of names is not the only one.
func TestInstallGitDepChecksItsTarget(t *testing.T) {
	f := newFolders(t, map[string]string{"evil/src/E.rex": "x = 1\n", "app/src/Main.rex": "mine", "novel.txt": "mine"})
	f.commit("evil", "v1")
	for _, name := range []string{"../src", "..", "../..", ".", "", "a/b", "a/../../src"} {
		if err := installGitDep(f.path("app"), name, f.path("evil"), "v1"); err == nil {
			t.Errorf("%q was installed", name)
		}
	}
	if f.read("app/src/Main.rex") != "mine" || f.read("novel.txt") != "mine" || f.modules() != "" {
		t.Error("something changed")
	}
}

// rex_modules can be a link in a project that somebody else made. Then installing
// would replace directories where it points to.
func TestInstallThroughLinkedModules(t *testing.T) {
	for what, link := range map[string]string{"parent": "..", "absolute": "$DIR/precious", "inside": "src", "nowhere": "missing"} {
		f := newFolders(t, map[string]string{
			"taxes/2025.txt":          "mine",
			"precious/taxes/2025.txt": "mine",
			"lib/src/Page.rex":        "export\npage = \"hi\"\n",
			"app/rex.toml":            rexToml("app", gitDep("taxes", "lib", "v1")),
			"app/src/taxes/2025.txt":  "mine",
		})
		f.commit("lib", "v1")
		if err := os.Symlink(strings.ReplaceAll(link, "$DIR", f.dir), f.path("app/rex_modules")); err != nil {
			t.Fatal(err)
		}
		r := rex(t, f.path("app"), "install")
		if r.exit != 1 || !strings.Contains(r.stderr, "rex_modules is a link to "+strings.ReplaceAll(link, "$DIR", f.dir)) {
			t.Errorf("%s: %+v", what, r)
		}
		if err := replaceWithClone(f.path("app/rex_modules"), f.path("app/rex_modules/taxes"), f.path("lib"), "v1"); err == nil {
			t.Errorf("%s: replaceWithClone does not check by itself", what)
		}
		for _, file := range []string{"taxes/2025.txt", "precious/taxes/2025.txt", "app/src/taxes/2025.txt"} {
			if f.read(file) != "mine" {
				t.Errorf("%s: %s is gone", what, file)
			}
		}
		if _, err := os.Stat(f.path("app/missing")); err == nil {
			t.Errorf("%s: something was created where the link points to", what)
		}
	}
	// A file is not a directory either
	f := newFolders(t, map[string]string{"lib/src/Page.rex": "x = 1\n", "app/rex.toml": rexToml("app", gitDep("lib", "lib", "v1")), "app/rex_modules": "mine"})
	f.commit("lib", "v1")
	if r := rex(t, f.path("app"), "install"); r.exit != 1 || !strings.Contains(r.stderr, "rex_modules is a file") || f.read("app/rex_modules") != "mine" {
		t.Errorf("%+v", r)
	}
}

// Git reads what starts with - as an option, and some of those run programs.
func TestInstallHasNoOptionsForGit(t *testing.T) {
	for _, dep := range []string{
		`lib = { git = "--upload-pack=touch $DIR/owned;", ref = "v1" }`,
		`lib = { git = "$DIR/lib", ref = "--upload-pack=touch $DIR/owned;" }`,
		`lib = { git = "$DIR/lib", ref = "-v" }`,
	} {
		f := newFolders(t, map[string]string{
			"lib/src/Page.rex": "export\npage = \"hi\"\n",
			"app/rex.toml":     rexToml("app", dep),
		})
		f.commit("lib", "v1")
		if r := rex(t, f.path("app"), "install"); r.exit != 1 || !strings.Contains(r.stderr, "cannot start with -") || !strings.Contains(r.stderr, "rex.toml") {
			t.Errorf("%s: %+v", dep, r)
		}
		if r := rex(t, f.path("app"), "install", f.path("lib"), "--quiet"); r.exit != 1 || !strings.Contains(r.stderr, "cannot start with -") {
			t.Errorf("as an argument: %+v", r)
		}
		if r := rex(t, f.path("app"), "install", "--quiet", "v1"); r.exit != 1 || !strings.Contains(r.stderr, "cannot start with -") {
			t.Errorf("as an argument: %+v", r)
		}
		if _, err := os.Stat(f.path("owned")); err == nil {
			t.Errorf("%s ran a program", dep)
		}
	}
}

// A package can be a link, as for somebody who works on it. The link is replaced,
// and not what it points to.
func TestInstallReplacesLinkedPackage(t *testing.T) {
	f := newFolders(t, map[string]string{
		"mine/novel.txt":   "mine",
		"lib/src/Page.rex": "export\npage = \"hi\"\n",
		"app/rex.toml":     rexToml("app", gitDep("lib", "lib", "v1")),
		"app/rex_modules/": "",
	})
	f.commit("lib", "v1")
	if err := os.Symlink(f.path("mine"), f.path("app/rex_modules/lib")); err != nil {
		t.Fatal(err)
	}
	if r := rex(t, f.path("app"), "install"); r.exit != 0 || f.read("app/rex_modules/lib/src/Page.rex") != "export\npage = \"hi\"\n" {
		t.Errorf("%+v", r)
	}
	if f.read("mine/novel.txt") != "mine" || f.modules() != "lib" {
		t.Errorf("rex_modules has: %s", f.modules())
	}
}

// If the new version cannot take its place and the old one cannot go back, the old
// one is still somewhere.
func TestReplaceDir(t *testing.T) {
	for _, tt := range []struct {
		name   string
		fails  []int // which of the moves do not work
		exists bool  // there is an old version
		err    string
		dest   string // what is there in the end
		old    string
	}{
		{"works", nil, true, "", "new", "old"},
		{"first time", nil, false, "", "new", ""},
		{"old one cannot move", []int{1}, true, "move 1", "old", ""},
		{"new one cannot move", []int{2}, true, "move 2", "old", ""},
		{"nothing can move any more", []int{2, 3}, true, "The version that was in DEST is now in OLD", "", "old"},
		{"nothing was there", []int{2, 3}, false, "move 2", "", ""},
	} {
		f := newFolders(t, map[string]string{"fresh/text": "new"})
		if tt.exists {
			f.write("dest/text", "old")
		}
		moves := 0
		err := replaceDir(f.path("dest"), f.path("fresh"), f.path("old"), func(from, to string) error {
			moves++
			if slices.Contains(tt.fails, moves) {
				return fmt.Errorf("move %d", moves)
			}
			return os.Rename(from, to)
		})
		want := strings.NewReplacer("DEST", f.path("dest"), "OLD", f.path("old")).Replace(tt.err)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: want %q, got %v", tt.name, want, err)
		}
		for folder, text := range map[string]string{"dest": tt.dest, "old": tt.old} {
			if got := f.read(folder + "/text"); got != text && (text != "" || !strings.Contains(got, "no such file")) {
				t.Errorf("%s: %s has %q, want %q", tt.name, folder, got, text)
			}
		}
	}
}

// Another repository can have the same tag.
func TestInstallFromAnotherRepository(t *testing.T) {
	f := newFolders(t, map[string]string{
		"one/src/Page.rex": "export\npage = \"one\"\n",
		"two/src/Page.rex": "export\npage = \"two\"\n",
		"app/src/Main.rex": mainPrintingPage,
	})
	f.commit("one", "v1")
	f.commit("two", "v1")
	for _, step := range []struct{ git, says, prints string }{
		{"$DIR/one", "ok", "one\n"},
		{"$DIR/one", "(up to date)", "one\n"},
		{"../one", "(up to date)", "one\n"},
		{"$DIR/two", "ok", "two\n"},
		{"file://$DIR/two", "ok", "two\n"},
		{"file://$DIR/two", "(up to date)", "two\n"},
	} {
		f.write("app/rex.toml", rexToml("app", `lib = { git = "`+step.git+`", ref = "v1" }`))
		if r := rex(t, f.path("app"), "install"); r.exit != 0 || !strings.Contains(r.stdout, step.says) {
			t.Errorf("%s: %+v", step.git, r)
		}
		if r := rex(t, f.path("app"), "src/Main.rex"); r.stdout != step.prints {
			t.Errorf("%s: %+v", step.git, r)
		}
	}
}

// Two packages that need different things in one directory cannot both be
// installed. Some file systems take Text and text for one name.
func TestInstallTwoPackagesInOneDirectory(t *testing.T) {
	for _, second := range []string{gitDep("Text", "text2", "v1"), gitDep("text", "text2", "v1"), gitDep("text", "text1", "v2")} {
		f := newFolders(t, map[string]string{
			"text1/src/T.rex": "x = 1\n",
			"text2/src/T.rex": "x = 2\n",
			"lib/rex.toml":    rexToml("lib", second),
			"lib/src/L.rex":   "x = 1\n",
			"app/rex.toml":    rexToml("app", gitDep("text", "text1", "v1"), `lib = { path = "../lib" }`),
		})
		f.commit("text1", "v1")
		f.commit("text2", "v1")
		if r := rex(t, f.path("app"), "install"); r.exit != 1 || !strings.Contains(r.stderr, "the rex.toml files have to agree") || f.read("app/rex_modules/text/src/T.rex") != "x = 1\n" {
			t.Errorf("%s: %+v", second, r)
		}
	}
}

// What is installed stays until the new version is complete.
func TestInstallKeepsOldVersionWhenDownloadFails(t *testing.T) {
	f := newFolders(t, map[string]string{
		"lib/rex.toml":     rexToml("lib"),
		"lib/src/Page.rex": "export\npage = \"one\"\n",
		"app/rex.toml":     rexToml("app", gitDep("lib", "lib", "v1")),
		"app/src/Main.rex": mainPrintingPage,
	})
	f.commit("lib", "v1")
	if r := rex(t, f.path("app"), "install"); r.exit != 0 {
		t.Fatalf("%+v", r)
	}
	for what, dep := range map[string]string{"no such version": gitDep("lib", "lib", "v2"), "no such repository": gitDep("lib", "nothing", "v2")} {
		f.write("app/rex.toml", rexToml("app", dep))
		if r := rex(t, f.path("app"), "install"); r.exit != 1 || !strings.Contains(r.stderr, "v2") {
			t.Errorf("%s: %+v", what, r)
		}
		if r := rex(t, f.path("app"), "src/Main.rex"); r.stdout != "one\n" || f.modules() != "lib" {
			t.Errorf("%s: the old version is gone: %+v, rex_modules has: %s", what, r, f.modules())
		}
	}
	// And then the new version replaces it
	f.write("lib/src/Page.rex", "export\npage = \"two\"\n")
	f.commit("lib", "v2")
	f.write("app/rex.toml", rexToml("app", gitDep("lib", "lib", "v2")))
	if r := rex(t, f.path("app"), "install"); r.exit != 0 || !strings.Contains(r.stdout, "lib@v2 ... ok") {
		t.Errorf("%+v", r)
	}
	if r := rex(t, f.path("app"), "src/Main.rex"); r.stdout != "two\n" || f.modules() != "lib" {
		t.Errorf("%+v, rex_modules has: %s", r, f.modules())
	}
}

// A package from Git can be several packages in one repository, but has no
// business elsewhere on the disk.
func TestPathInGitPackageStaysInside(t *testing.T) {
	files := map[string]string{
		"secret/src/S.rex":       "export\nsecret = \"secret\"\n",
		"lib/parts/a/src/A.rex":  "import b:B (b)\n\nexport\na = \"a\" ++ b\n",
		"lib/parts/a/rex.toml":   rexToml("a", `b = { path = "../b" }`),
		"lib/parts/b/src/B.rex":  "export\nb = \"b\"\n",
		"lib/src/Page.rex":       "import a:A (a)\n\nexport\npage = a\n",
		"app/rex.toml":           rexToml("app", gitDep("lib", "lib", "v1")),
		"app/src/Main.rex":       mainPrintingPage,
		"lib/escape/rex.toml":    rexToml("escape", `secret = { path = "../../../../secret" }`),
		"lib/escape/src/Esc.rex": "import secret:S (secret)\n\nexport\na = secret\n",
	}
	for _, tt := range []struct{ name, dep, importing, want string }{
		{"inside", `a = { path = "parts/a" }`, "a:A", ""},
		{"relative", `a = { path = "../../../secret" }`, "a:S", "outside"},
		{"absolute", `a = { path = "$DIR/secret" }`, "a:S", "outside"},
		{"a link", `a = { path = "link" }`, "a:S", "outside"},
		{"in two steps", `a = { path = "escape" }`, "a:Esc", "outside"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFolders(t, files)
			f.write("lib/rex.toml", rexToml("lib", tt.dep))
			f.write("lib/src/Page.rex", strings.Replace(files["lib/src/Page.rex"], "a:A", tt.importing, 1))
			if err := os.Symlink(f.path("secret"), f.path("lib/link")); err != nil {
				t.Fatal(err)
			}
			f.commit("lib", "v1")
			r := rex(t, f.path("app"), "install")
			run := rex(t, f.path("app"), "src/Main.rex")
			if tt.want == "" {
				if r.exit != 0 || run.stdout != "ab\n" {
					t.Errorf("install: %+v\nrun: %+v", r, run)
				}
				return
			}
			if r.exit != 1 || !strings.Contains(r.stderr, tt.want) || run.exit != 1 || !strings.Contains(run.stderr, tt.want) {
				t.Errorf("install: %+v\nrun: %+v", r, run)
			}
		})
	}
	// The project itself can say where packages are, also for others
	f := newFolders(t, files)
	f.write("lib/rex.toml", rexToml("lib", `a = { path = "../../../nowhere" }`))
	f.commit("lib", "v1")
	f.write("app/rex.local.toml", "[overrides]\na = { path = \"$DIR/lib/parts/a\" }\n")
	if r := rex(t, f.path("app"), "install"); r.exit != 0 {
		t.Errorf("%+v", r)
	}
	if r := rex(t, f.path("app"), "src/Main.rex"); r.stdout != "ab\n" {
		t.Errorf("%+v", r)
	}
}

func TestInstallByURLAndPath(t *testing.T) {
	f := newFolders(t, map[string]string{
		"rex-text/rex.toml":     rexToml("text"),
		"rex-text/src/Page.rex": "export\npage = \"hi\"\n",
		"My Lib/src/Page.rex":   "export\npage = \"mine\"\n",
		"app/rex.toml":          "[package]\nname = \"app\"\n\n[go.requires]\n\"example.com/x\" = \"v1.0.0\"\n",
		"broken/rex.toml":       "[package\n",
	})
	f.commit("rex-text", "v1")
	if r := rex(t, f.path("app"), "install", "file://"+f.path("rex-text"), "v1"); r.exit != 0 || !strings.Contains(r.stdout, "Added text") || !strings.Contains(r.stdout, "text@v1 ... ok") {
		t.Errorf("by URL: %+v", r)
	}
	if r := rex(t, f.path("app"), "install", "https://example.com/lib.git"); r.exit != 1 || !strings.Contains(r.stderr, "rex install https://example.com/lib.git <ref>") {
		t.Errorf("a URL without a version: %+v", r)
	}
	if r := rex(t, f.path("app"), "install", "../My Lib"); r.exit != 0 || !strings.Contains(r.stdout, "Added My_Lib") {
		t.Errorf("by path: %+v", r)
	}
	if got := f.read("app/rex.toml"); !strings.Contains(got, "example.com/x") || !strings.Contains(got, "[dependencies.text]") || !strings.Contains(got, "[dependencies.My_Lib]") {
		t.Errorf("rex.toml:\n%s", got)
	}
	if r := rex(t, f.path("broken"), "install", "../My Lib"); r.exit != 1 || f.read("broken/rex.toml") != "[package\n" {
		t.Errorf("a broken rex.toml was replaced: %+v", r)
	}
}

func TestInitMakesUpAName(t *testing.T) {
	for folder, want := range map[string]string{"shop": "shop", "my-shop": "my-shop", "My Shop": "My_Shop", "2024 shop": "shop", "日本": "app", "Std": "app"} {
		f := newFolders(t, map[string]string{folder + "/src/Main.rex": "main _ = 0\n"})
		if r := rex(t, f.path(folder), "init"); r.exit != 0 || !strings.Contains(f.read(folder+"/rex.toml"), fmt.Sprintf("name = %q\n", want)) {
			t.Errorf("%s: %+v\n%s", folder, r, f.read(folder+"/rex.toml"))
		}
		if r := rex(t, f.path(folder), "src/Main.rex"); r.exit != 0 {
			t.Errorf("%s: %+v", folder, r)
		}
	}
}

// In a program, - is a minus. So a package called lib-a is imported as lib_a.
func TestPackageWithMinus(t *testing.T) {
	f := newFolders(t, map[string]string{
		"lib-a/rex.toml":      "[package]\nname = \"lib-a\"\n",
		"lib-a/src/Page.rex":  "import Text as T\nimport lib_a:Text (text)\n\nexport\npage = text ++ T.text\n",
		"lib-a/src/Text.rex":  "export\ntext = \"hi\"\n\nhidden = 1\n",
		"other-b/src/B.rex":   "export\nb = \"b\"\n",
		"my-app/rex.toml":     "[package]\nname = \"my-app\"\n",
		"my-app/src/Main.rex": "import Std:IO (println)\nimport lib_a:Page (page)\nimport other_b:B (b)\n\nexport\nmain _ =\n    let _ = println (page ++ b)\n    in 0\n",
		"my-app/run.rex":      "import Std:IO (println)\nimport my_app:Own (own)\n\nexport\nmain _ =\n    let _ = println own\n    in 0\n",
		"my-app/src/Own.rex":  "export\nown = \"own\"\n",
	})
	f.commit("lib-a", "v1")
	app := f.path("my-app")
	if r := rex(t, app, "install", "../lib-a", "v1"); r.exit != 0 || !strings.Contains(r.stdout, "Added lib_a = ") || !strings.Contains(r.stdout, "lib_a@v1 ... ok") {
		t.Errorf("by address: %+v", r)
	}
	if r := rex(t, app, "install", "../other-b"); r.exit != 0 || !strings.Contains(r.stdout, "Added other_b = ") {
		t.Errorf("by path: %+v", r)
	}
	for file, want := range map[string]string{"src/Main.rex": "hihib\n", "run.rex": "own\n"} {
		if r := rex(t, app, file); r.stdout != want {
			t.Errorf("%s: %+v", file, r)
		}
	}
	f.write("my-app/src/Bad.rex", "import lib_a:Text (hidden)\n")
	if r := rex(t, app, "--types", "src/Bad.rex"); !strings.Contains(r.stderr, "'hidden' is not exported by module 'lib_a:Text'") {
		t.Errorf("%+v", r)
	}

	// The error shows what to write, and that works
	for _, tt := range []struct{ file, text, line string }{
		{"rex.toml", "[package]\nname = \"my-app\"\n\n[dependencies]\nother_b = { path = \"../other-b\" }\n", "lib-a = { path = \"../lib-a\" }"},
		{"rex.toml", "[package]\nname = \"my-app\"\n\n[dependencies]\nother_b = { path = \"../other-b\" }\n", "lib-a = { git = \"../lib-a\", ref = \"v1\" }"},
		{"rex.local.toml", "[overrides]\n", "lib-a = { path = \"../lib-a\" }"},
	} {
		before := f.read("my-app/" + tt.file)
		f.write("my-app/"+tt.file, tt.text+tt.line+"\n")
		r := rex(t, app, "src/Main.rex")
		line := strings.Replace(tt.line, "lib-a", "lib_a", 1)
		if r.exit != 1 || !strings.Contains(r.stderr, tt.file) || !strings.Contains(r.stderr, "\n    "+line+"\n") {
			t.Errorf("%s: %+v", tt.line, r)
		}
		f.write("my-app/"+tt.file, tt.text+line+"\n")
		if r := rex(t, app, "src/Main.rex"); r.stdout != "hihib\n" {
			t.Errorf("%s: %+v", line, r)
		}
		if strings.HasPrefix(before, "[") {
			f.write("my-app/"+tt.file, before)
		} else if err := os.Remove(f.path("my-app/" + tt.file)); err != nil {
			t.Fatal(err)
		}
	}
}

// Every command reads rex.toml, so each finds these.
func TestProblemsInManifests(t *testing.T) {
	tests := []struct{ name, text, want string }{
		{"name of the package", "[package]\nname = \"a/b\"\n", "'a/b' cannot be the name of a package"},
		{"called like the standard library", "[package]\nname = \"Std\"\n", "the standard library"},
		{"dependency called like the standard library", rexToml("app", `Std = { path = "x" }`), "the standard library"},
		{"dependency called like the package", rexToml("app", `app = { path = "x" }`), "has the name of the package itself"},
	}
	for _, tt := range tests {
		f := newFolders(t, map[string]string{"app/rex.toml": tt.text, "app/src/Main.rex": "export\nmain _ = 0\n", "app/src/M.rex": "external f : Int -> Int\n"})
		for _, args := range [][]string{{"src/Main.rex"}, {"build", "src/Main.rex"}, {"--types", "src/Main.rex"}, {"check"}, {"install"}} {
			if r := rex(t, f.path("app"), args...); r.exit != 1 || !strings.Contains(r.stderr, tt.want) || !strings.Contains(r.stderr, "rex.toml") {
				t.Errorf("%s: rex %v: %+v", tt.name, args, r)
			}
		}
	}
}

// A section or key that rex does not know would do nothing, and then a program runs with something
// else than its author thinks.
func TestUnknownSections(t *testing.T) {
	const app = "[package]\nname = \"app\"\nversion = \"0.1.0\"\nauthor = \"me\"\n\n"
	for _, tt := range []struct{ name, file, text, want string }{
		{"known ones", "rex.toml", app + "[dependencies]\nlib = { path = \"../lib\" }\n\n[go.requires]\n\"example.com/x\" = \"v1.0.0\"\n", ""},
		{"known one", "rex.local.toml", "[overrides]\nlib = { path = \"../lib\" }\n", ""},
		{"empty", "rex.local.toml", "", ""},
		{"dependencies in the other file", "rex.local.toml", "[dependencies]\nlib = { path = \"../lib\" }\n",
			"there is no section [dependencies] in a rex.local.toml. It is called [overrides]:\n\n    [overrides]\n    lib = { path = \"../lib\" }"},
		{"typo", "rex.local.toml", "[override]\nlib = { path = \"../lib\" }\n", "no section [override] in a rex.local.toml. It is called [overrides]:"},
		{"a section for one dependency", "rex.local.toml", "[dependencies.lib]\npath = \"../lib\"\n", "no section [dependencies] in a rex.local.toml. It is called [overrides]:"},
		{"a section for one override", "rex.local.toml", "[overrides.lib]\npath = \"../lib\"\nwhy = \"I work on it\"\n", ""},
		{"a section for one dependency", "rex.toml", app + "[dependencies.lib]\npath = \"../lib\"\nwhy = \"I need it\"\n", ""},
		{"overrides in the other file", "rex.toml", app + "[overrides]\nlib = { path = \"../lib\" }\n", "[overrides] belongs in rex.local.toml"},
		{"typo", "rex.toml", app + "[dependencys]\nlib = { path = \"../lib\" }\n",
			"there is no section [dependencys] in a rex.toml. Did you mean 'dependencies'? The sections are [package], [dependencies] and [go.requires]"},
		{"part of a section", "rex.toml", app + "[go.require]\n\"example.com/x\" = \"v1.0.0\"\n", "no section [go.require] in a rex.toml. Did you mean 'go.requires'?"},
		{"a list of sections", "rex.toml", app + "[[bin]]\nname = \"x\"\n", "there is no section [bin] in a rex.toml. The sections are"},
		{"a key of go", "rex.toml", app + "[go]\nversion = \"1.24\"\n", "[go] has no 'version'. There is only the section [go.requires]"},
		{"outside of a section", "rex.toml", "name = \"app\"\n", "'name' is outside of the sections"},
		{"not only a path", "rex.local.toml", "[overrides]\nlib = { git = \"../lib\", ref = \"v1\" }\n", "the override of 'lib' needs a path"},
		{"line break in a version", "rex.toml", app + "[go.requires]\n\"example.com/x\" = \"v1.0.0\\nreplace a => b\"\n", "[go.requires] has \"v1.0.0\\nreplace a => b\""},
		{"blank in a path", "rex.toml", app + "[go.requires]\n\"example.com/x v1.0.0\" = \"v1.0.0\"\n", "[go.requires] has \"example.com/x v1.0.0\""},
		{"no version", "rex.toml", app + "[go.requires]\n\"example.com/x\" = \"\"\n", "[go.requires] has \"\""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFolders(t, map[string]string{"app/rex.toml": app, "app/src/Main.rex": "main _ = 0\n", "lib/src/L.rex": "x = 1\n"})
			f.write("app/"+tt.file, tt.text)
			for _, args := range [][]string{{"--types", "src/Main.rex"}, {"install"}} {
				r := rex(t, f.path("app"), args...)
				if tt.want == "" && r.exit != 0 || tt.want != "" && (r.exit != 1 || !strings.Contains(r.stderr, tt.want) || !strings.Contains(r.stderr, tt.file)) {
					t.Errorf("rex %v: want %q: %+v", args, tt.want, r)
				}
			}
		})
	}
	// Nobody can repair the file of somebody else, so there it is a warning, once
	t.Run("in a dependency", func(t *testing.T) {
		f := newFolders(t, map[string]string{
			"text/rex.toml":    rexToml("text") + "\n[scripts]\ntest = \"make\"\n",
			"text/src/T.rex":   "export\ntext = \"one\"\n",
			"lib/rex.toml":     rexToml("lib", "text = { path = \"../text\" }"),
			"lib/src/Page.rex": "import text:T (text)\n\nexport\npage = text\n",
			"app/rex.toml":     rexToml("app"),
			"app/src/Main.rex": mainPrintingPage,
		})
		const want = "there is no section [scripts] in a rex.toml. The sections are [package], [dependencies] and [go.requires]\n"
		f.commit("text", "v1")
		for _, args := range [][]string{{"install", f.path("text"), "v1"}, {"install", "../text"}, {"install", "../lib"}, {"install"}, {"src/Main.rex"}, {"check"}} {
			r := rex(t, f.path("app"), args...)
			if r.exit != 0 || strings.Count(r.stderr, want) != 1 || !strings.Contains(r.stderr, "Warning: ") || !strings.Contains(r.stderr, "rex.toml: ") {
				t.Errorf("rex %v: %+v", args, r)
			}
		}
		if r := rex(t, f.path("text"), "check"); r.exit != 1 || !strings.Contains(r.stderr, want) {
			t.Errorf("its own project: %+v", r)
		}
	})
	// One that cannot be read is not the same as none
	f := newFolders(t, map[string]string{"app/rex.toml": app, "app/src/Main.rex": "main _ = 0\n", "app/rex.local.toml/": ""})
	if r := rex(t, f.path("app"), "--types", "src/Main.rex"); r.exit != 1 || !strings.Contains(r.stderr, "rex.local.toml") {
		t.Errorf("unreadable: %+v", r)
	}
}

// Installing finds two versions of a package before it changes rex.toml, and says who needs which.
func TestInstallTwoVersions(t *testing.T) {
	newApp := func(t *testing.T) folders {
		f := newFolders(t, map[string]string{
			"text/rex.toml":    rexToml("text"),
			"text/src/T.rex":   "export\ntext = \"one\"\n",
			"lib/rex.toml":     rexToml("lib", gitDep("text", "text", "v1")),
			"lib/src/Page.rex": "import text:T (text)\n\nexport\npage = text\n",
			"app/rex.toml":     rexToml("app"),
			"app/src/Main.rex": mainPrintingPage,
		})
		f.commit("text", "v1")
		f.write("text/src/T.rex", "export\ntext = \"two\"\n")
		f.commit("text", "v2")
		f.commit("lib", "v1")
		return f
	}
	// says requires that a command fails with the names and versions, and leaves rex.toml alone
	says := func(t *testing.T, f folders, args ...string) {
		t.Helper()
		before, modules := f.read("app/rex.toml"), f.modules()
		r := rex(t, f.path("app"), args...)
		text := f.path("text")
		one, two := "lib needs text from "+text+" at v1", "app needs text from "+text+" at v2"
		if r.exit != 1 || !strings.Contains(r.stderr, one) || !strings.Contains(r.stderr, two) || !strings.Contains(r.stderr, "the rex.toml files have to agree") {
			t.Errorf("rex %v: %+v", args, r)
		}
		if got := f.read("app/rex.toml"); got != before || f.modules() != modules {
			t.Errorf("rex %v changed rex.toml, or rex_modules from %s to %s:\n%s", args, modules, f.modules(), got)
		}
	}
	runs := func(t *testing.T, f folders, args ...string) {
		t.Helper()
		if r := rex(t, f.path("app"), args...); r.exit != 0 {
			t.Fatalf("rex %v: %+v", args, r)
		}
	}
	t.Run("the package last", func(t *testing.T) {
		f := newApp(t)
		runs(t, f, "install", f.path("lib"), "v1")
		says(t, f, "install", f.path("text"), "v2")
		if r := rex(t, f.path("app"), "src/Main.rex"); r.stdout != "one\n" {
			t.Errorf("rex_modules changed: %+v", r)
		}
	})
	t.Run("the one that needs it last", func(t *testing.T) {
		f := newApp(t)
		runs(t, f, "install", f.path("text"), "v2")
		says(t, f, "install", f.path("lib"), "v1")
	})
	t.Run("the one that needs it by its path", func(t *testing.T) {
		f := newApp(t)
		runs(t, f, "install", f.path("text"), "v2")
		says(t, f, "install", "../lib")
	})
	t.Run("a package of the project with another version", func(t *testing.T) {
		f := newApp(t)
		runs(t, f, "install", f.path("text"), "v1")
		runs(t, f, "install", f.path("lib"), "v1")
		runs(t, f, "src/Main.rex")
		// By hand. Then what is in rex_modules is not what rex.toml asks for
		f.write("app/rex.toml", rexToml("app", gitDep("text", "text", "v2"), gitDep("lib", "lib", "v1")))
		f.write("app/src/Text.rex", "import text:T (text)\n\nmain _ = 0\n")
		r := rex(t, f.path("app"), "src/Text.rex")
		if want := "Warning: rex.toml: rex_modules has the package text from " + f.path("text") + " at v1, but app needs it from " + f.path("text") + " at v2. Run: rex install\n"; r.exit != 0 || !strings.Contains(r.stderr, want) {
			t.Errorf("want %s: %+v", want, r)
		}
		if r := rex(t, f.path("app"), "install"); r.exit != 1 || !strings.Contains(r.stderr, "the rex.toml files have to agree") {
			t.Errorf("%+v", r)
		}
	})
	t.Run("another version by hand", func(t *testing.T) {
		f := newApp(t)
		runs(t, f, "install", f.path("text"), "v1")
		f.write("app/src/Text.rex", "import Std:IO (println)\nimport text:T (text)\n\nmain _ =\n    let _ = println text\n    in 0\n")
		f.write("app/rex.toml", strings.Replace(f.read("app/rex.toml"), "\"v1\"", "\"v2\"", 1))
		if r := rex(t, f.path("app"), "src/Text.rex"); r.stdout != "one\n" || strings.Count(r.stderr, "Run: rex install") != 1 {
			t.Errorf("%+v", r)
		}
		// Also if the other version is the reason for an error
		f.write("app/src/More.rex", "import text:T (text, more)\n\nmain _ = 0\n")
		if r := rex(t, f.path("app"), "src/More.rex"); r.exit != 1 || strings.Count(r.stderr, "Run: rex install") != 1 || !strings.Contains(r.stderr, "'more'") {
			t.Errorf("%+v", r)
		}
		runs(t, f, "install")
		if r := rex(t, f.path("app"), "src/Text.rex"); r.stdout != "two\n" || r.stderr != "" {
			t.Errorf("%+v", r)
		}
	})
	t.Run("by its path and from Git", func(t *testing.T) {
		// refuses requires that a command names both places, and leaves rex.toml alone
		refuses := func(f folders, args ...string) {
			t.Helper()
			before := f.read("app/rex.toml")
			r := rex(t, f.path("app"), args...)
			for _, want := range []string{"lib needs text from " + f.path("text") + " at v1", "app needs text from ", "/text, and lib", "the rex.toml files have to agree"} {
				if r.exit != 1 || !strings.Contains(r.stderr, want) {
					t.Errorf("rex %v: want %q: %+v", args, want, r)
				}
			}
			if got := f.read("app/rex.toml"); got != before {
				t.Errorf("rex %v: rex.toml changed:\n%s", args, got)
			}
		}
		f := newApp(t)
		runs(t, f, "install", "../lib")
		refuses(f, "install", "../text")
		runs(t, f, "install")
		refuses(f, "install", "../text")

		f = newApp(t)
		runs(t, f, "install", "../text")
		refuses(f, "install", "../lib")
		refuses(f, "install", f.path("lib"), "v1")
		f.write("app/rex.local.toml", "[overrides]\ntext = { path = \"../text\" }\n")
		runs(t, f, "install", f.path("lib"), "v1")

		// lib has another name for it. That can only be seen once it is there
		f = newApp(t)
		f.write("lib/rex.toml", rexToml("lib", gitDep("words", "text", "v1")))
		runs(t, f, "install", "../text")
		runs(t, f, "install", "../lib")
		refuses(f, "install")
	})
	t.Run("rex.local.toml decides", func(t *testing.T) {
		f := newApp(t)
		runs(t, f, "install", f.path("lib"), "v1")
		f.write("app/rex.local.toml", "[overrides]\ntext = { path = \"../text\" }\n")
		runs(t, f, "install", f.path("text"), "v2")
		if r := rex(t, f.path("app"), "src/Main.rex"); r.stdout != "two\n" {
			t.Errorf("%+v", r)
		}
	})
}
