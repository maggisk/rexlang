package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A package can have dependencies of its own. Installing the project gets those
// too.
func TestInstallDependenciesOfDependencies(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := writeFiles(t, map[string]string{
		"util/rex.toml":     "[package]\nname = \"util\"\n",
		"util/src/Text.rex": "export\nexclaim s = s ++ \"!\"\n",
		"lib/src/Page.rex":  "import util:Text (exclaim)\n\nexport\npage = exclaim \"hi\"\n",
		"app/src/Main.rex":  "import Std:IO (println)\nimport lib:Page (page)\n\nexport\nmain _ =\n    let _ = println page\n    in 0\n",
	})
	repo := func(name string) string { return filepath.Join(dir, name) }
	for name, text := range map[string]string{
		"lib/rex.toml": "[package]\nname = \"lib\"\n\n[dependencies]\nutil = { git = \"" + repo("util") + "\", ref = \"v1\" }\n",
		"app/rex.toml": "[package]\nname = \"app\"\n\n[dependencies]\nlib = { git = \"" + repo("lib") + "\", ref = \"v1\" }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(name string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo(name), "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "init.defaultBranch=main", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	for _, name := range []string{"util", "lib"} {
		git(name, "init", "-q")
		git(name, "add", "-A")
		git(name, "commit", "-qm", "first")
		git(name, "tag", "v1")
	}

	app := filepath.Join(dir, "app")
	if r := rex(t, app, "src/Main.rex"); r.exit != 1 || !strings.Contains(r.stderr, "'lib' is not installed yet. Run: rex install") {
		t.Errorf("before: %+v", r)
	}
	if r := rex(t, app, "install"); r.exit != 0 || !strings.Contains(r.stdout, "lib@v1 ... ok") || !strings.Contains(r.stdout, "util@v1 ... ok") {
		t.Fatalf("install: %+v", r)
	}
	if r := rex(t, app, "src/Main.rex"); r.exit != 0 || r.stdout != "hi!\n" {
		t.Errorf("after: %+v", r)
	}
}
