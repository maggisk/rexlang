package modules

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// One directory is one package, however it is reached, or its types would not be
// the same.
func TestOnePackageByTwoPaths(t *testing.T) {
	files := map[string]string{
		"app/src/Main.rex": "import core:Types (T)\nimport left:L (l)\nimport right:R (r)\n",
		"left/src/L.rex":   "import core:Types (T)\nexport l = 1\n",
		"right/src/R.rex":  "import base:Types (T)\nexport r = 1\n",
		"core/rex.toml":    "[package]\nname = \"core\"\n",
		"left/rex.toml":    "[package]\nname = \"left\"\n\n[dependencies]\ncore = { path = \"../link\" }\n",
	}
	load := func(t *testing.T, app, right string, prepare func()) (*Program, error) {
		files["app/rex.toml"] = appToml(strings.Split(app, "\n")...)
		files["right/rex.toml"] = "[package]\nname = \"right\"\n\n[dependencies]\n" + right + "\n"
		files["core/src/Types.rex"] = "export type T = T\n"
		project(t, "app", files)
		if err := os.Symlink("core", "../link"); err != nil {
			t.Skip(err)
		}
		prepare()
		return load("native", "src/Main.rex")
	}
	want := []string{"core:Types", "left:L", "right:R", "Main"}
	expect := func(t *testing.T, p *Program, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if got := names(p); !slices.Equal(got, want) {
			t.Errorf("modules %v, want %v", got, want)
		}
		if len(p.Packages) != 4 {
			t.Errorf("%d packages", len(p.Packages))
		}
	}
	local := "core = { path = \"../core\" }\nleft = { path = \"../left\" }\nright = { path = \"../right\" }"

	t.Run("a link, and another name for the dependency", func(t *testing.T) {
		p, err := load(t, local, `base = { path = "../link/../core/." }`, func() {})
		expect(t, p, err)
	})
	t.Run("uppercase and lowercase", func(t *testing.T) {
		p, err := load(t, local, `base = { path = "../CORE" }`, func() {
			if _, err := os.Stat("../CORE"); err != nil {
				t.Skip("this file system tells them apart")
			}
		})
		expect(t, p, err)
	})
	t.Run("two names for one Git repository", func(t *testing.T) {
		git := strings.ReplaceAll(local, `core = { path = "../core" }`, `core = { git = "https://example.com/core", ref = "v1" }`)
		p, err := load(t, git, `base = { git = "https://example.com/core", ref = "v1" }`, func() {
			// This is how rex install leaves them
			os.MkdirAll("rex_modules", 0755)
			os.CopyFS("rex_modules/core", os.DirFS("../core"))
			os.CopyFS("rex_modules/base", os.DirFS("../core"))
			os.WriteFile("../left/rex.toml", []byte("[package]\nname = \"left\"\n\n[dependencies]\ncore = { git = \"https://example.com/core\", ref = \"v1\" }\n"), 0644)
		})
		expect(t, p, err)
	})
	t.Run("two versions", func(t *testing.T) {
		git := strings.ReplaceAll(local, `core = { path = "../core" }`, `core = { git = "https://example.com/core", ref = "v1" }`)
		_, err := load(t, git, `base = { git = "https://example.com/core", ref = "v2" }`, func() {
			os.MkdirAll("rex_modules", 0755)
			os.CopyFS("rex_modules/core", os.DirFS("../core"))
			os.CopyFS("rex_modules/base", os.DirFS("../core"))
			os.WriteFile("../left/rex.toml", []byte("[package]\nname = \"left\"\n\n[dependencies]\ncore = { git = \"https://example.com/core\", ref = \"v1\" }\n"), 0644)
		})
		if err == nil || !strings.Contains(err.Error(), "core at v1") || !strings.Contains(err.Error(), "core at v2") {
			t.Errorf("got %v", err)
		}
	})
}

// Some file systems find Pages/Home.rex as pages/home.rex. That would be another
// module with the same contents.
func TestUppercaseAndLowercase(t *testing.T) {
	files := map[string]string{
		"rex.toml":           "[package]\nname = \"app\"\n",
		"src/Pages/Home.rex": "export h = 1\n",
	}
	for importing, want := range map[string]string{
		"Pages.Home": "", "Pages.HOME": "module not found: Pages.HOME", "PAGES.Home": "module not found: PAGES.Home",
	} {
		files["src/Main.rex"] = "import " + importing + " (h)\n"
		project(t, ".", files)
		_, err := load("native", "src/Main.rex")
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "Did you mean 'Pages.Home'?")) {
			t.Errorf("import %s: %v", importing, err)
		}
	}
}

// A file that cannot be read is something else than one that is not there.
func TestUnreadableFiles(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read everything")
	}
	for name, lock := range map[string]string{"file": "src/Lib/Page.rex", "overlay": "src/Lib/Page.native.rex", "directory": "src/Lib"} {
		t.Run(name, func(t *testing.T) {
			project(t, ".", map[string]string{
				"rex.toml":                "[package]\nname = \"app\"\n",
				"src/Main.rex":            "\nimport Lib.Page (p)\n",
				"src/Lib/Page.rex":        "export p = 1\n",
				"src/Lib/Page.native.rex": "q = 1\n",
			})
			if err := os.Chmod(lock, 0); err != nil {
				t.Fatal(err)
			}
			defer os.Chmod(lock, 0755)
			_, err := load("native", "src/Main.rex")
			if err == nil || !strings.Contains(err.Error(), "cannot read "+filepath.FromSlash(lock)+": permission denied") {
				t.Errorf("got %v", err)
			}
		})
	}
}
