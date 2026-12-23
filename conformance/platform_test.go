package conformance

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// These are about platform name : Type. What programs do with it is in cases/platform.

var platformProject = map[string]string{
	"rex.toml": "[package]\nname = \"lib\"\n",
	"src/Host.rex": `import Std:List as L

export type Size = Size Int

-- | How large a text is
export platform size : String -> Size

export
platform empty : [a]

export
total texts =
    match texts
        when [] ->
            0
        when [text | rest] ->
            let (Size n) = size text
            in n + total rest

test "in the file for both" =
    assert (total ["a", "bc"] == 3)
    assert (L.length empty == 0)
`,
	"src/Host.native.rex":  "import Std:String (length)\n\nsize text = Size (length text)\n\nempty = []\n\ntest \"native\" =\n    assert (size \"abc\" == Size 3)\n",
	"src/Host.browser.rex": "import Std:String (length)\n\nsize : String -> Size\nsize text =\n    let n = length text\n    in Size n\n\nempty = none\n\nnone = []\n\ntest \"browser\" =\n    assert (total [\"\"] == 0)\n",
}

func with(files, more map[string]string) map[string]string {
	all := maps.Clone(files)
	maps.Copy(all, more)
	return all
}

func TestCommandsWithPlatformDeclarations(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ args, want string }{
		{"--test src/Host.rex", "2 passed, 0 failed\n"},
		{"--test src/Host.native.rex", "2 passed, 0 failed\n"},
		{"--test --only=native src/Host.rex", "1 passed, 0 failed, 1 skipped\n"},
		{"--test --target=browser src/Host.rex", "2 passed, 0 failed\n"},
		{"--test src/Host.browser.rex", "2 passed, 0 failed\n"},
		{"--types src/Host.rex", "total : [String] -> Int\nsize : String -> Size\nempty : [a]\n"},
		{"--types --target=browser src/Host.rex", "total : [String] -> Int\nsize : String -> Size\nempty : [a]\nnone : [a]\n"},
		{"--graph src/Host.rex", `"total" -> "size"`},
		{"--graph src/Host.browser.rex", `"empty" -> "none"`},
	} {
		if _, r := command(t, platformProject, strings.Fields(tt.args)...); r.exit != 0 || !strings.HasSuffix(r.stdout, tt.want) && !strings.Contains(r.stdout, tt.want) {
			t.Errorf("rex %s: want %q\n%s", tt.args, tt.want, r)
		}
	}
}

// rex fmt leaves declarations as they are.
func TestFormatPlatformDeclarations(t *testing.T) {
	t.Parallel()
	const want = "import A (a)\nimport B (b)\n\nexport platform f : Int\n    -> Int\n\nexport\nplatform g : Int\n"
	dir, r := command(t, map[string]string{"a.rex": "import B (b)\nimport A (a)\n\nexport platform f : Int  \n\t-> Int\n\nexport\nplatform g : Int"}, "fmt", "a.rex")
	if got, _ := os.ReadFile(filepath.Join(dir, "a.rex")); r.exit != 0 || string(got) != want {
		t.Errorf("%s\n%s", got, r)
	}
}

// What the error says to write works, for a file that is there and for one that is not.
func TestWriteWhatIsDeclared(t *testing.T) {
	t.Parallel()
	const declarations = "export platform size : String -> Int -> Int\n\nplatform name : Show a => (a -> b) -> [b]\n\nplatform least : Int\n"
	for _, target := range targets {
		for _, start := range []string{"", "-- nothing yet\n"} {
			file := "src/Main." + target + ".rex"
			files := map[string]string{"rex.toml": "[package]\nname = \"lib\"\n", "src/Main.rex": declarations}
			if start != "" {
				files[file] = start
			}
			for range 3 {
				_, r := command(t, files, "--types", "--target="+target, "src/Main.rex")
				found := regexp.MustCompile(`(?s)\n    (\w[^\n]* =\n)    (    todo "\w+"\n)`).FindStringSubmatch(r.stderr)
				if r.exit != 1 || found == nil || !strings.Contains(r.stderr, file) || !strings.Contains(r.stderr, "── src/Main.rex") {
					t.Fatalf("%s", r)
				}
				files[file] += "\n" + found[1] + found[2]
			}
			if _, r := command(t, files, "--types", "--target="+target, "src/Main.rex"); r.exit != 0 {
				t.Errorf("%s\n%s", files[file], r)
			}
		}
	}
}
