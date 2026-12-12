// Command rex is the RexLang compiler and runtime.
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/callgraph"
	"github.com/maggisk/rexlang/internal/codegen"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/lsp"
	"github.com/maggisk/rexlang/internal/manifest"
	"github.com/maggisk/rexlang/internal/parser"
	"github.com/maggisk/rexlang/internal/stdlib"
	"github.com/maggisk/rexlang/internal/typechecker"
	"github.com/maggisk/rexlang/internal/types"
)

// version is set at build time via -ldflags "-X main.version=v1.2.3".
// Falls back to "dev" for development builds and go install without ldflags.
var version = "dev"

// safeMode is set by the --safe flag; it promotes warnings (todo usage) to errors.
var safeMode bool

// strictTodo is set automatically for build, test, and compile commands;
// todo usage becomes a compile error.
var strictTodo bool

// targetMode is set by the --target flag; defaults to "native".
var targetMode = "native"

// moduleMode is set by the --module flag; defaults to "global:Rex".
var moduleMode = "global:Rex"

// packageRoots maps package names to their src/ directories (from rex.toml).
var packageRoots map[string]string

// compileTiming tracks per-phase timing when --time is active.
var compileTiming = timing{}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: rex <file.rex> [args...]")
		fmt.Fprintln(os.Stderr, "       rex --test [--target=browser] <file.rex> [file.rex ...]")
		fmt.Fprintln(os.Stderr, "       rex --types <file.rex>")
		fmt.Fprintln(os.Stderr, "       rex --graph <file.rex>")
		fmt.Fprintln(os.Stderr, "       rex build [--out=<path>] <file.rex>")
		fmt.Fprintln(os.Stderr, "       rex --compile-go <file.rex>")
		fmt.Fprintln(os.Stderr, "       rex --compile --target=browser <file.rex>")
		fmt.Fprintln(os.Stderr, "       rex init | install")
		os.Exit(1)
	}

	if args[0] == "--version" || args[0] == "-v" {
		fmt.Printf("rex %s\n", version)
		return
	}

	// Strip global flags before dispatching.
	var filtered []string
	for _, a := range args {
		if a == "--safe" {
			safeMode = true
		} else if strings.HasPrefix(a, "--target=") {
			targetMode = strings.TrimPrefix(a, "--target=")
		} else if strings.HasPrefix(a, "--module=") {
			moduleMode = strings.TrimPrefix(a, "--module=")
		} else if a == "--time" {
			compileTiming.enabled = true
			compileTiming.start = time.Now()
		} else {
			filtered = append(filtered, a)
		}
	}
	args = filtered

	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: rex <file.rex> [args...]")
		os.Exit(1)
	}
	if args[0] == "init" {
		runInit()
		return
	}
	if args[0] == "fmt" {
		runFmt(args[1:])
		return
	}
	if args[0] == "lsp" {
		lsp.Run()
		return
	}
	if args[0] == "check" {
		runCheck()
		return
	}
	if args[0] == "install" {
		runInstall(args[1:])
		return
	}
	if args[0] == "build" {
		var outPath string
		var buildArgs []string
		for _, a := range args[1:] {
			if strings.HasPrefix(a, "--out=") {
				outPath = strings.TrimPrefix(a, "--out=")
			} else {
				buildArgs = append(buildArgs, a)
			}
		}
		if len(buildArgs) != 1 {
			fmt.Fprintln(os.Stderr, "Usage: rex build [--out=<path>] <file.rex>")
			os.Exit(1)
		}
		strictTodo = true
		buildBinary(buildArgs[0], outPath)
		return
	}
	if args[0] == "--compile" {
		if targetMode != "browser" {
			fmt.Fprintln(os.Stderr, "Usage: rex --compile --target=browser [--out=<dir>] <file.rex>")
			os.Exit(1)
		}
		var outDir string
		var compileArgs []string
		for _, a := range args[1:] {
			if strings.HasPrefix(a, "--out=") {
				outDir = strings.TrimPrefix(a, "--out=")
			} else {
				compileArgs = append(compileArgs, a)
			}
		}
		if len(compileArgs) != 1 {
			fmt.Fprintln(os.Stderr, "Usage: rex --compile --target=browser [--out=<dir>] <file.rex>")
			os.Exit(1)
		}
		if outDir == "" {
			outDir = "dist"
		}
		strictTodo = true
		// Browser target always uses ESM output
		if moduleMode == "global:Rex" {
			moduleMode = "esm"
		}
		compileJSFile(compileArgs[0], outDir)
		return
	}
	if args[0] == "--compile-go" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: rex --compile-go <file.rex>")
			os.Exit(1)
		}
		strictTodo = true
		compileGoFile(args[1])
		return
	}
	if args[0] == "--types" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: rex --types <file.rex>")
			os.Exit(1)
		}
		showTypes(args[1])
		return
	}
	if args[0] == "--graph" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: rex --graph <file.rex>")
			os.Exit(1)
		}
		graphFile(args[1])
		return
	}
	if args[0] == "--test" {
		var only string
		var files []string
		for _, a := range args[1:] {
			if strings.HasPrefix(a, "--only=") {
				only = strings.TrimPrefix(a, "--only=")
			} else {
				files = append(files, a)
			}
		}
		if len(files) == 0 {
			fmt.Fprintln(os.Stderr, "Usage: rex --test [--target=browser] [--safe] [--only=<pattern>] <file.rex> [file.rex ...]")
			os.Exit(1)
		}
		strictTodo = true
		if !runTestFiles(files, only) {
			os.Exit(1)
		}
		return
	}
	runFile(args[0], args[1:])
}

// ---------------------------------------------------------------------------
// Color helpers (TTY-aware)
// ---------------------------------------------------------------------------

func stderrIsTTY() bool {
	fi, err := os.Stderr.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

var (
	colorRed    string
	colorYellow string
	colorReset  string
)

func initColors() {
	if stderrIsTTY() {
		colorRed = "\033[31m"
		colorYellow = "\033[33m"
		colorReset = "\033[0m"
	}
}

func init() {
	initColors()
}

// ---------------------------------------------------------------------------
// Warning / error printing
// ---------------------------------------------------------------------------

func printErr(kind string, err error) {
	if te, ok := err.(*types.TypeError); ok && te.Source != "" && te.Line > 0 {
		printRichTypeError(kind, te)
		return
	}
	fmt.Fprintf(os.Stderr, "%s%s%s: %v\n", colorRed, kind, colorReset, err)
}

// printErrWithSource annotates a TypeError with source text before printing.
func printErrWithSource(kind string, err error, source string) {
	if te, ok := err.(*types.TypeError); ok {
		te.Source = source
	}
	printErr(kind, err)
}

// printRichTypeError prints an Elm-style error with source snippet.
func printRichTypeError(kind string, te *types.TypeError) {
	// Build header with file path if available
	header := strings.ToUpper(kind)
	if te.File != "" {
		header += " ── " + te.File
	}
	fmt.Fprintf(os.Stderr, "\n%s-- %s %s\n\n", colorRed, header, colorReset)
	fmt.Fprintf(os.Stderr, "%s\n\n", te.Msg)
	// Show source line
	lines := strings.Split(te.Source, "\n")
	if te.Line > 0 && te.Line <= len(lines) {
		line := lines[te.Line-1]
		fmt.Fprintf(os.Stderr, "  %s%4d|%s %s\n", colorRed, te.Line, colorReset, line)
	}
	fmt.Fprintln(os.Stderr)
}

func printTestErr(path, kind string, err error) {
	fmt.Println() // blank line to separate from any preceding test output
	fmt.Fprintf(os.Stderr, "%s%s: %s%s: %v\n", colorRed, path, kind, colorReset, err)
}

func printWarnings(path string, warnings []typechecker.Warning) {
	for _, w := range warnings {
		if w.Line > 0 {
			fmt.Fprintf(os.Stderr, "%sWarning%s: %s:%d: %s\n", colorYellow, colorReset, path, w.Line, w.Msg)
		} else {
			fmt.Fprintf(os.Stderr, "%sWarning%s: %s: %s\n", colorYellow, colorReset, path, w.Msg)
		}
	}
}

// handleWarnings prints warnings and exits with an error in strict modes.
// In build/test/compile mode (strictTodo) or with --safe, todo usage is fatal.
// In dev mode (rex <file>), warnings are printed but execution continues.
func handleWarnings(path string, warnings []typechecker.Warning) {
	if len(warnings) == 0 {
		return
	}
	printWarnings(path, warnings)
	if safeMode || strictTodo {
		if safeMode {
			fmt.Fprintf(os.Stderr, "%s--safe: warnings are errors%s\n", colorRed, colorReset)
		} else {
			fmt.Fprintf(os.Stderr, "%sError%s: todo must be resolved before building or testing\n", colorRed, colorReset)
		}
		os.Exit(1)
	}
}

// ---------------------------------------------------------------------------
// setupSrcRoot
// ---------------------------------------------------------------------------

// setupSrcRoot detects a src/ directory in cwd, validates the entry file if needed,
// and returns the srcRoot path. Also detects rex.toml and populates package roots.
func setupSrcRoot(entryFile string) string {
	typechecker.SetTarget(targetMode)

	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}

	// Detect rex.toml and set up package roots
	projectRoot := manifest.FindProjectRoot(cwd)
	if projectRoot != "" {
		_, deps, err := manifest.Load(projectRoot)
		if err == nil {
			roots, err := manifest.PackageRoots(projectRoot, deps)
			if err == nil {
				packageRoots = roots
				typechecker.SetPackageRoots(roots)
			}
		}
	}

	srcDir := filepath.Join(cwd, "src")
	info, err := os.Stat(srcDir)
	if err != nil || !info.IsDir() {
		return ""
	}
	absEntry, err := filepath.Abs(entryFile)
	if err != nil {
		return ""
	}
	absSrc, _ := filepath.Abs(srcDir)
	if !strings.HasPrefix(absEntry, absSrc+string(filepath.Separator)) {
		return ""
	}
	return absSrc
}

// ---------------------------------------------------------------------------
// rex check — verify library companions compile
// ---------------------------------------------------------------------------

func runCheck() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	// Must be in a library with rex.toml + [package] name
	m, deps, err := manifest.Load(cwd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	pkgName := m.Package.Name
	if pkgName == "" {
		fmt.Fprintln(os.Stderr, "Error: rex.toml must have [package] name for rex check")
		os.Exit(1)
	}

	srcDir := filepath.Join(cwd, "src")
	if info, err := os.Stat(srcDir); err != nil || !info.IsDir() {
		fmt.Fprintln(os.Stderr, "Error: no src/ directory found")
		os.Exit(1)
	}

	// Set up package roots for dependencies (so imports resolve)
	typechecker.SetTarget(targetMode)
	if len(deps) > 0 {
		roots, err := manifest.PackageRoots(cwd, deps)
		if err == nil {
			packageRoots = roots
			typechecker.SetPackageRoots(roots)
		}
	}

	// Find all .rex files in src/
	var rexFiles []string
	filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			return nil
		}
		base := filepath.Base(path)
		if !strings.HasSuffix(base, ".rex") {
			return nil
		}
		// Skip overlay files (.browser.rex, .native.rex)
		name := strings.TrimSuffix(base, ".rex")
		if strings.Contains(name, ".") {
			return nil
		}
		rexFiles = append(rexFiles, path)
		return nil
	})

	if len(rexFiles) == 0 {
		fmt.Fprintln(os.Stderr, "Error: no .rex files found in src/")
		os.Exit(1)
	}

	// Step 1: Typecheck each .rex file and collect IR declarations per module
	var modules []checkModuleInfo

	for _, path := range rexFiles {
		source, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading %s: %v\n", path, err)
			os.Exit(1)
		}

		exprs, err := parser.Parse(string(source))
		if err != nil {
			printErrWithSource("Parse error", err, string(source))
			os.Exit(1)
		}
		if err := parser.ValidateToplevel(exprs); err != nil {
			printErrWithSource("Syntax error", err, string(source))
			os.Exit(1)
		}
		if err := parser.ValidateIndentation(exprs); err != nil {
			printErrWithSource("Indentation error", err, string(source))
			os.Exit(1)
		}

		typeEnv, warnings, err := typechecker.CheckProgram(exprs, srcDir)
		if err != nil {
			if te, ok := err.(*types.TypeError); ok {
				te.Source = string(source)
				te.File = path
			}
			printErr("Type error", err)
			os.Exit(1)
		}
		_ = typeEnv
		handleWarnings(path, warnings)

		// Lower only user declarations to IR to get DType for this module.
		// We don't need imported types — only the module's own type declarations.
		l := ir.NewLowerer()
		prog, err := l.LowerProgram(exprs)
		if err != nil {
			printErr("IR error", err)
			os.Exit(1)
		}

		// Derive module name from file path relative to src/
		rel, _ := filepath.Rel(srcDir, path)
		modName := strings.TrimSuffix(rel, ".rex")
		modName = strings.ReplaceAll(modName, string(filepath.Separator), ".")

		// Collect external declarations
		var externals []string
		for _, e := range exprs {
			if ext, ok := e.(ast.ExternalDecl); ok {
				externals = append(externals, ext.Name)
			}
		}

		modules = append(modules, checkModuleInfo{
			name:      modName,
			dir:       filepath.Dir(path),
			decls:     prog.Decls,
			externals: externals,
		})
	}

	fmt.Println("Rex type-check passed")

	// --target=browser: validate JS companions, generate prelude + types
	if targetMode == "browser" {
		runCheckBrowser(srcDir, modules)
		return
	}

	// Step 2: Find directories with companion .go files
	companionDirs := map[string]bool{}
	filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() && strings.HasSuffix(path, ".go") {
			// Skip generated files
			base := filepath.Base(path)
			if base == "rex_runtime.go" || strings.HasSuffix(base, ".types.go") {
				return nil
			}
			companionDirs[filepath.Dir(path)] = true
		}
		return nil
	})

	if len(companionDirs) == 0 {
		fmt.Println("No Go companion files found — skipping Go compilation")
		return
	}

	// Step 3: Generate rex_runtime.go in each directory with companions
	for dir := range companionDirs {
		runtimePath := filepath.Join(dir, "rex_runtime.go")
		mustWriteFile(runtimePath, codegen.GenerateLibRuntime(pkgName))
	}

	// Step 4: Generate <Module>.types.go for each module with type declarations
	for _, mod := range modules {
		typesContent := codegen.GenerateLibTypes(pkgName, mod.decls)
		if typesContent == "" {
			continue
		}
		typesPath := filepath.Join(mod.dir, mod.name+".types.go")
		mustWriteFile(typesPath, typesContent)
	}

	// Step 5: Generate go.mod at library root
	goMod := fmt.Sprintf("module rexlib/%s\n\ngo 1.24\n", pkgName)
	if len(m.Go.Requires) > 0 {
		goMod += "\nrequire (\n"
		for mod, ver := range m.Go.Requires {
			goMod += fmt.Sprintf("\t%s %s\n", mod, ver)
		}
		goMod += ")\n"
	}
	mustWriteFile(filepath.Join(cwd, "go.mod"), goMod)

	// Step 6: Run go mod tidy
	tidyCmd := exec.Command("go", "mod", "tidy")
	tidyCmd.Dir = cwd
	tidyCmd.Stdout = os.Stdout
	tidyCmd.Stderr = os.Stderr
	if err := tidyCmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "go mod tidy failed: %v\n", err)
		os.Exit(1)
	}

	// Step 7: Run go build ./src/
	buildCmd := exec.Command("go", "build", "./src/")
	buildCmd.Dir = cwd
	buildCmd.Stdout = os.Stdout
	buildCmd.Stderr = os.Stderr
	if err := buildCmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "go build failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Go compilation passed")
}

// checkModuleInfo holds data about a module collected during rex check.
type checkModuleInfo struct {
	name      string // module name (e.g. "Db")
	dir       string // directory containing the .rex file
	decls     []ir.Decl
	externals []string // external function names
}

// runCheckBrowser validates JS companions and generates prelude/types files.
func runCheckBrowser(srcDir string, modules []checkModuleInfo) {
	hasErrors := false

	for _, mod := range modules {
		if len(mod.externals) == 0 {
			continue
		}

		// Look for <Module>.mjs companion
		mjsPath := filepath.Join(mod.dir, mod.name+".mjs")
		data, err := os.ReadFile(mjsPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: Module %q has %d external declarations but no JS companion.\n", mod.name, len(mod.externals))
			fmt.Fprintf(os.Stderr, "       Expected: %s\n\n", mjsPath)
			fmt.Fprintf(os.Stderr, "       Externals without implementations:\n")
			for _, name := range mod.externals {
				fmt.Fprintf(os.Stderr, "         %s\n", name)
			}
			fmt.Fprintln(os.Stderr)
			hasErrors = true
			continue
		}

		// Scan companion for exported function names
		companionSrc := string(data)
		exported := scanJsExports(companionSrc)

		var missing []string
		for _, name := range mod.externals {
			if !exported[name] {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			exportedNames := make([]string, 0, len(exported))
			for name := range exported {
				exportedNames = append(exportedNames, name)
			}
			fmt.Fprintf(os.Stderr, "Error: %s is missing implementation for externals:\n", mjsPath)
			for _, name := range missing {
				fmt.Fprintf(os.Stderr, "         %s\n", name)
			}
			fmt.Fprintf(os.Stderr, "\n       The companion exports: %s\n", strings.Join(exportedNames, ", "))
			fmt.Fprintln(os.Stderr)
			hasErrors = true
		}
	}

	if hasErrors {
		os.Exit(1)
	}

	// Generate rex_prelude.mjs in src/
	preludePath := filepath.Join(srcDir, "rex_prelude.mjs")
	mustWriteFile(preludePath, codegen.GenerateJSPrelude())
	fmt.Printf("Generated %s\n", preludePath)

	// Generate <Module>.types.mjs for each module with type declarations
	for _, mod := range modules {
		typesContent := codegen.GenerateJSTypes(mod.name, mod.decls)
		if typesContent == "" {
			continue
		}
		typesPath := filepath.Join(mod.dir, mod.name+".types.mjs")
		mustWriteFile(typesPath, typesContent)
		fmt.Printf("Generated %s\n", typesPath)
	}

	fmt.Println("JS companion check passed")
}

// scanJsExports scans JS source for `export function name` and `export const name`
// declarations and returns a set of exported names.
func scanJsExports(src string) map[string]bool {
	exports := make(map[string]bool)
	funcRe := regexp.MustCompile(`export\s+function\s+(\w+)`)
	constRe := regexp.MustCompile(`export\s+const\s+(\w+)`)
	for _, m := range funcRe.FindAllStringSubmatch(src, -1) {
		exports[m[1]] = true
	}
	for _, m := range constRe.FindAllStringSubmatch(src, -1) {
		exports[m[1]] = true
	}
	return exports
}

// ---------------------------------------------------------------------------
// rex install
// ---------------------------------------------------------------------------

func runInit() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	manifestPath := filepath.Join(cwd, "rex.toml")
	if _, err := os.Stat(manifestPath); err == nil {
		fmt.Fprintln(os.Stderr, "rex.toml already exists")
		os.Exit(1)
	}
	name := filepath.Base(cwd)
	content := fmt.Sprintf("[package]\nname = %q\nversion = \"0.1.0\"\n", name)
	if err := os.WriteFile(manifestPath, []byte(content), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Created rex.toml (package: %s)\n", name)
}

func runInstall(args []string) {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if len(args) >= 1 {
		target := args[0]
		if isLocalPath(target) {
			// rex install <path> — add a local path dependency
			addPathDep(cwd, target)
		} else if len(args) >= 2 {
			// rex install <url> <ref> — add a git dependency
			addAndInstallDep(cwd, target, args[1])
		} else {
			fmt.Fprintln(os.Stderr, "Usage: rex install <path>")
			fmt.Fprintln(os.Stderr, "       rex install <git-url> <ref>")
			fmt.Fprintln(os.Stderr, "       rex install")
			os.Exit(1)
		}
		return
	}

	// rex install — fetch all deps from rex.toml
	installAllDeps(cwd)
}

func isLocalPath(s string) bool {
	return strings.HasPrefix(s, ".") || strings.HasPrefix(s, "/") || strings.Contains(s, string(filepath.Separator))
}

func addPathDep(projectRoot, path string) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	// Check it exists and has src/
	srcDir := filepath.Join(absPath, "src")
	if _, err := os.Stat(srcDir); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s has no src/ directory\n", absPath)
		os.Exit(1)
	}

	// Read package name from its rex.toml
	pkgName := ""
	if data, err := os.ReadFile(filepath.Join(absPath, "rex.toml")); err == nil {
		var pm manifest.Manifest
		if err := toml.Unmarshal(data, &pm); err == nil && pm.Package.Name != "" {
			pkgName = pm.Package.Name
		}
	}
	if pkgName == "" {
		pkgName = filepath.Base(absPath)
	}

	// Make path relative to project root if possible
	relPath, err := filepath.Rel(projectRoot, absPath)
	if err != nil {
		relPath = absPath
	}

	// Read or create rex.toml
	manifestPath := filepath.Join(projectRoot, "rex.toml")
	var m manifest.Manifest
	if data, err := os.ReadFile(manifestPath); err == nil {
		toml.Unmarshal(data, &m)
	}
	if m.Deps == nil {
		m.Deps = make(map[string]manifest.Dependency)
	}
	m.Deps[pkgName] = manifest.Dependency{Path: relPath}

	f, err := os.Create(manifestPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error writing rex.toml: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()
	if err := toml.NewEncoder(f).Encode(m); err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding rex.toml: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Added %s = { path = \"%s\" }\n", pkgName, relPath)
}

func installAllDeps(projectRoot string) {
	_, deps, err := manifest.Load(projectRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if len(deps) == 0 {
		fmt.Println("No dependencies to install.")
		return
	}

	for _, dep := range deps {
		if dep.Path != "" {
			fmt.Printf("  %s → %s (local)\n", dep.Name, dep.Path)
			continue
		}
		installGitDep(projectRoot, dep.Name, dep.Git, dep.Ref)
	}
}

func installGitDep(projectRoot, name, gitURL, ref string) {
	destDir := filepath.Join(projectRoot, "rex_modules", name)

	// Check if already installed at correct ref
	if info, err := os.Stat(destDir); err == nil && info.IsDir() {
		// Check the current ref
		cmd := exec.Command("git", "-C", destDir, "describe", "--tags", "--exact-match", "HEAD")
		if out, err := cmd.Output(); err == nil && strings.TrimSpace(string(out)) == ref {
			fmt.Printf("  %s@%s (up to date)\n", name, ref)
			return
		}
		// Check if it's a commit SHA
		cmd = exec.Command("git", "-C", destDir, "rev-parse", "HEAD")
		if out, err := cmd.Output(); err == nil && strings.HasPrefix(strings.TrimSpace(string(out)), ref) {
			fmt.Printf("  %s@%s (up to date)\n", name, ref)
			return
		}
		// Different version — remove and re-clone
		os.RemoveAll(destDir)
	}

	fmt.Printf("  %s@%s ... ", name, ref)

	// Clone at specific ref
	if err := os.MkdirAll(filepath.Dir(destDir), 0755); err != nil {
		fmt.Printf("error: %v\n", err)
		os.Exit(1)
	}
	cmd := exec.Command("git", "clone", "--depth=1", "--branch", ref, gitURL, destDir)
	cmd.Stdout = nil
	cmd.Stderr = nil
	if out, err := cmd.CombinedOutput(); err != nil {
		// Try as a commit SHA — need full clone then checkout
		cmd = exec.Command("git", "clone", gitURL, destDir)
		cmd.Stdout = nil
		cmd.Stderr = nil
		if out2, err := cmd.CombinedOutput(); err != nil {
			fmt.Printf("error: git clone failed\n%s\n%s\n", out, out2)
			os.Exit(1)
		}
		cmd = exec.Command("git", "-C", destDir, "checkout", ref)
		if out, err := cmd.CombinedOutput(); err != nil {
			os.RemoveAll(destDir)
			fmt.Printf("error: git checkout %s failed\n%s\n", ref, out)
			os.Exit(1)
		}
	}
	fmt.Println("ok")
}

func addAndInstallDep(projectRoot, gitURL, ref string) {
	manifestPath := filepath.Join(projectRoot, "rex.toml")

	// Clone to a temp dir to read the package's rex.toml for its name
	tmpDir, err := os.MkdirTemp("", "rex-install-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmpDir)

	cmd := exec.Command("git", "clone", "--depth=1", "--branch", ref, gitURL, tmpDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		// Try as commit SHA
		cmd = exec.Command("git", "clone", gitURL, tmpDir)
		os.RemoveAll(tmpDir)
		os.MkdirAll(tmpDir, 0755)
		if out2, err := cmd.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "Error cloning: %s\n%s\n", out, out2)
			os.Exit(1)
		}
		cmd = exec.Command("git", "-C", tmpDir, "checkout", ref)
		if out, err := cmd.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "Error checking out %s: %s\n", ref, out)
			os.Exit(1)
		}
	}

	// Read the package's name from its rex.toml
	pkgName := ""
	pkgManifestPath := filepath.Join(tmpDir, "rex.toml")
	if data, err := os.ReadFile(pkgManifestPath); err == nil {
		var pm manifest.Manifest
		if err := toml.Unmarshal(data, &pm); err == nil && pm.Package.Name != "" {
			pkgName = pm.Package.Name
		}
	}
	if pkgName == "" {
		// Fall back to deriving from URL
		base := filepath.Base(gitURL)
		pkgName = strings.TrimSuffix(base, ".git")
		pkgName = strings.TrimPrefix(pkgName, "rex-")
	}

	// Read or create rex.toml
	var m manifest.Manifest
	if data, err := os.ReadFile(manifestPath); err == nil {
		toml.Unmarshal(data, &m)
	}
	if m.Deps == nil {
		m.Deps = make(map[string]manifest.Dependency)
	}
	m.Deps[pkgName] = manifest.Dependency{Git: gitURL, Ref: ref}

	// Write rex.toml
	f, err := os.Create(manifestPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error writing rex.toml: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()
	enc := toml.NewEncoder(f)
	if err := enc.Encode(m); err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding rex.toml: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Added %s = { git = \"%s\", ref = \"%s\" }\n", pkgName, gitURL, ref)

	// Now install it
	installGitDep(projectRoot, pkgName, gitURL, ref)
}

// ---------------------------------------------------------------------------
// readSourceWithOverlay reads the entry file and, if a target-specific overlay
// exists (e.g. Foo.browser.rex for --target=browser), concatenates it.
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// showTypes
// ---------------------------------------------------------------------------

func showTypes(path string) {
	path = resolveOverlayEntry(path)
	srcRoot := setupSrcRoot(path)

	source, err := readSourceWithOverlay(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading file: %v\n", err)
		os.Exit(1)
	}

	exprs, err := parser.Parse(source)
	if err != nil {
		printErr("Parse error", err)
		os.Exit(1)
	}
	if err := parser.ValidateToplevel(exprs); err != nil {
		printErr("Syntax error", err)
		os.Exit(1)
	}
	if err := parser.ValidateIndentation(exprs); err != nil {
		printErr("Indentation error", err)
		os.Exit(1)
	}
	exprs, err = typechecker.ReorderToplevel(exprs)
	if err != nil {
		printErr("Type error", err)
		os.Exit(1)
	}

	absPath, _ := filepath.Abs(path)
	extraTypeEnv := stdlibExtraTypeEnv(absPath)

	var typeEnv typechecker.TypeEnv
	var warnings []typechecker.Warning
	if extraTypeEnv != nil {
		typeEnv, warnings, err = typechecker.CheckProgramWithExtraEnv(exprs, extraTypeEnv, srcRoot)
	} else {
		typeEnv, warnings, err = typechecker.CheckProgram(exprs, srcRoot)
	}
	if err != nil {
		printErr("Type error", err)
		os.Exit(1)
	}
	handleWarnings(path, warnings)

	// Collect top-level names in source order
	var names []string
	seen := map[string]bool{}
	for _, e := range exprs {
		switch e := e.(type) {
		case ast.Let:
			if e.InExpr == nil && e.Name != "_" && !seen[e.Name] {
				names = append(names, e.Name)
				seen[e.Name] = true
			}
		case ast.LetRec:
			if e.InExpr == nil {
				for _, b := range e.Bindings {
					if !seen[b.Name] {
						names = append(names, b.Name)
						seen[b.Name] = true
					}
				}
			}
		}
	}

	for _, name := range names {
		v, ok := typeEnv[name]
		if !ok {
			continue
		}
		if scheme, ok := v.(types.Scheme); ok {
			fmt.Printf("%s : %s\n", name, types.SchemeToString(scheme))
		}
	}
}

func graphFile(path string) {
	path = resolveOverlayEntry(path)
	srcRoot := setupSrcRoot(path)

	source, err := readSourceWithOverlay(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading file: %v\n", err)
		os.Exit(1)
	}

	exprs, err := parser.Parse(source)
	if err != nil {
		printErr("Parse error", err)
		os.Exit(1)
	}
	if err := parser.ValidateToplevel(exprs); err != nil {
		printErr("Syntax error", err)
		os.Exit(1)
	}
	if err := parser.ValidateIndentation(exprs); err != nil {
		printErr("Indentation error", err)
		os.Exit(1)
	}
	exprs, err = typechecker.ReorderToplevel(exprs)
	if err != nil {
		printErr("Type error", err)
		os.Exit(1)
	}

	absPath, _ := filepath.Abs(path)
	extraTypeEnv := stdlibExtraTypeEnv(absPath)

	var warnings []typechecker.Warning
	if extraTypeEnv != nil {
		_, warnings, err = typechecker.CheckProgramWithExtraEnv(exprs, extraTypeEnv, srcRoot)
	} else {
		_, warnings, err = typechecker.CheckProgram(exprs, srcRoot)
	}
	if err != nil {
		printErr("Type error", err)
		os.Exit(1)
	}
	handleWarnings(path, warnings)

	importInfo, err := ir.ResolveImports(exprs, srcRoot, targetMode, packageRoots)
	if err != nil {
		printErr("Import resolution error", err)
		os.Exit(1)
	}
	userExprs := ir.ApplyAliases(exprs, importInfo.Aliases)
	allExprs := append(importInfo.Decls, userExprs...)

	l := ir.NewLowerer()
	prog, err := l.LowerProgram(allExprs)
	if err != nil {
		printErr("IR error", err)
		os.Exit(1)
	}

	// Shake from user-defined functions only (no $ in name) to remove
	// unreachable stdlib internals while keeping all user code.
	var roots []string
	for _, d := range prog.Decls {
		switch dl := d.(type) {
		case ir.DLet:
			if callgraph.IsUserFunc(dl.Name) {
				roots = append(roots, dl.Name)
			}
		case ir.DLetRec:
			for _, b := range dl.Bindings {
				if callgraph.IsUserFunc(b.Name) {
					roots = append(roots, b.Name)
				}
			}
		}
	}
	if len(roots) > 0 {
		prog = ir.ShakeFrom(prog, roots...)
	}

	g := callgraph.Build(prog)
	g.WriteDot(os.Stdout)
}

// compileToIR runs the frontend pipeline: parse → validate → typecheck → IR.
// Errors are printed to stderr. The import info names the JS companion files
// the program needs; only the browser target uses it.
func compileToIR(source, path string, testMode bool, srcRoot string) (*ir.Program, typechecker.TypeEnv, *ir.ImportInfo, error) {
	done := compileTiming.phase("Parse + validate")
	exprs, err := parser.Parse(source)
	if err != nil {
		done()
		printErr("Parse error", err)
		return nil, nil, nil, err
	}
	if err := parser.ValidateToplevel(exprs); err != nil {
		done()
		printErr("Syntax error", err)
		return nil, nil, nil, err
	}
	if err := parser.ValidateIndentation(exprs); err != nil {
		done()
		printErr("Indentation error", err)
		return nil, nil, nil, err
	}
	if targetMode == "browser" {
		// JavaScript initializes constants in source order
		exprs, err = typechecker.ReorderToplevel(exprs)
		if err != nil {
			done()
			printErr("Type error", err)
			return nil, nil, nil, err
		}
	}
	done()

	// Detect if this is a stdlib file for extra type env
	absPath, _ := filepath.Abs(path)
	extraTypeEnv := stdlibExtraTypeEnv(absPath)

	done = compileTiming.phase("Typecheck")
	var typeEnv typechecker.TypeEnv
	var warnings []typechecker.Warning
	if extraTypeEnv != nil {
		typeEnv, warnings, err = typechecker.CheckProgramWithExtraEnv(exprs, extraTypeEnv, srcRoot)
	} else {
		typeEnv, warnings, err = typechecker.CheckProgram(exprs, srcRoot)
	}
	done()
	if err != nil {
		if te, ok := err.(*types.TypeError); ok {
			te.Source = source
			te.File = path
		}
		printErr("Type error", err)
		return nil, nil, nil, err
	}
	handleWarnings(path, warnings)

	done = compileTiming.phase("Import resolution")
	importInfo, err := ir.ResolveImports(exprs, srcRoot, targetMode, packageRoots)
	done()
	if err != nil {
		printErr("Import resolution error", err)
		return nil, nil, nil, err
	}
	userExprs := ir.ApplyAliases(exprs, importInfo.Aliases)
	allExprs := append(importInfo.Decls, userExprs...)

	done = compileTiming.phase("IR lowering")
	l := ir.NewLowerer()
	prog, err := l.LowerProgram(allExprs)
	done()
	if err != nil {
		printErr("IR error", err)
		return nil, nil, nil, err
	}

	// If testing a stdlib file directly, prefix bare external names with module qualifier
	if stdlibModName := stdlibModuleName(path); stdlibModName != "" {
		ir.PrefixExternals(prog, stdlibModName)
		if targetMode == "browser" {
			importInfo.JsCompanions = append(importInfo.JsCompanions, ir.StdlibJsCompanion(stdlibModName, exprs)...)
		}
	}

	if testMode {
		prog = ir.ShakeForTests(prog)
	} else {
		prog = ir.Shake(prog)
	}

	return prog, typeEnv, importInfo, nil
}

// stdlibModuleName returns the stdlib module name for a file path, or "" if not a stdlib file.
// e.g., ".../rexfiles/Bitwise.rex" → "Bitwise", ".../rexfiles/Http.Server.rex" → "Http.Server"
func stdlibModuleName(path string) string {
	absPath, _ := filepath.Abs(path)
	if !strings.HasSuffix(absPath, ".rex") {
		return ""
	}
	base := strings.TrimSuffix(filepath.Base(absPath), ".rex")
	if typechecker.TypeEnvForModule(base) != nil {
		return base
	}
	dir := filepath.Base(filepath.Dir(absPath))
	dotted := dir + "." + base
	if typechecker.TypeEnvForModule(dotted) != nil {
		return dotted
	}
	return ""
}

// stdlibExtraTypeEnv returns extra type environment for stdlib module testing.
func stdlibExtraTypeEnv(absPath string) typechecker.TypeEnv {
	if !strings.HasSuffix(absPath, ".rex") {
		return nil
	}
	base := strings.TrimSuffix(filepath.Base(absPath), ".rex")
	if typechecker.TypeEnvForModule(base) != nil {
		return typechecker.TypeEnvForModule(base)
	}
	dir := filepath.Base(filepath.Dir(absPath))
	dotted := dir + "." + base
	if typechecker.TypeEnvForModule(dotted) != nil {
		return typechecker.TypeEnvForModule(dotted)
	}
	return nil
}

// buildGoProgram compiles an IR program to a Go binary in .cache/rex-build/.
// Returns the binary path. The build dir is a stable location so that Go's
// own content-based build cache makes repeated runs fast.
func buildGoProgram(prog *ir.Program, typeEnv typechecker.TypeEnv, path string, testMode bool) string {
	// Emit Go source
	doneCodegen := compileTiming.phase("Go codegen")
	var goSrc string
	var err error
	if testMode {
		goSrc, err = codegen.EmitGoTests(prog, typeEnv)
	} else {
		goSrc, err = codegen.EmitGo(prog, typeEnv)
	}
	doneCodegen()
	if err != nil {
		printErr("Codegen error", err)
		os.Exit(1)
	}

	// Determine build directory: .cache/rex-build/ under project root (or cwd)
	cwd, _ := os.Getwd()
	root := manifest.FindProjectRoot(cwd)
	if root == "" {
		root = cwd
	}
	buildDir := filepath.Join(root, ".cache", "rex-build")

	// Create build dir (preserve existing for Go build cache)
	if err := os.MkdirAll(buildDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating build dir: %v\n", err)
		os.Exit(1)
	}

	// Track which files we write so we can clean up stale ones
	written := map[string]bool{}

	// Write main.go
	goFile := filepath.Join(buildDir, "main.go")
	mustWriteFile(goFile, goSrc)
	written[goFile] = true

	// Write go.mod (with Go requires from rex.toml if any)
	base := strings.TrimSuffix(filepath.Base(path), ".rex")
	goRequires := collectGoRequires()
	goMod := fmt.Sprintf("module rex_%s\n\ngo 1.24\n", base)
	if len(goRequires) > 0 {
		goMod += "\nrequire (\n"
		for mod, ver := range goRequires {
			goMod += fmt.Sprintf("\t%s %s\n", mod, ver)
		}
		goMod += ")\n"
	}
	goModPath := filepath.Join(buildDir, "go.mod")
	mustWriteFile(goModPath, goMod)
	written[goModPath] = true

	// Extract runtime
	runtimePath := filepath.Join(buildDir, "runtime.go")
	mustWriteFile(runtimePath, codegen.RuntimeSource())
	written[runtimePath] = true

	// Extract companion files for needed stdlib modules
	modules := codegen.NeededModules(prog, typeEnv)
	for _, mod := range modules {
		src := stdlib.GoCompanion(mod)
		if src != "" {
			p := filepath.Join(buildDir, "stdlib_"+strings.ToLower(strings.ReplaceAll(mod, ".", "_"))+".go")
			mustWriteFile(p, src)
			written[p] = true
		}
	}

	// Extract companion files for needed user package modules
	pkgCompanions := codegen.NeededPackageCompanions(prog, typeEnv)
	for _, pc := range pkgCompanions {
		pkgSrc, ok := packageRoots[pc.Namespace]
		if !ok {
			continue
		}
		modPath := strings.ReplaceAll(pc.Module, ".", "/")
		companionPath := filepath.Join(pkgSrc, modPath+".go")
		data, err := os.ReadFile(companionPath)
		if err != nil {
			continue // no companion file — externals may be provided by user code
		}
		src := rewriteCompanionPkg(string(data))
		destName := "pkg_" + pc.Namespace + "_" + strings.ToLower(strings.ReplaceAll(pc.Module, ".", "_")) + ".go"
		p := filepath.Join(buildDir, destName)
		mustWriteFile(p, src)
		written[p] = true
	}

	// Remove stale .go files from previous builds
	entries, _ := os.ReadDir(buildDir)
	for _, e := range entries {
		p := filepath.Join(buildDir, e.Name())
		if strings.HasSuffix(e.Name(), ".go") && !written[p] {
			os.Remove(p)
		}
	}

	// Fetch Go dependencies if needed
	if len(goRequires) > 0 {
		doneTidy := compileTiming.phase("go mod tidy")
		tidyCmd := exec.Command("go", "mod", "tidy")
		tidyCmd.Dir = buildDir
		if tidyOut, tidyErr := tidyCmd.CombinedOutput(); tidyErr != nil {
			fmt.Fprintf(os.Stderr, "go mod tidy failed: %v\n%s\n", tidyErr, tidyOut)
			os.Exit(1)
		}
		doneTidy()
	}

	// Build
	binaryPath := filepath.Join(buildDir, "program")
	doneBuild := compileTiming.phase("go build")
	cmd := exec.Command("go", "build", "-o", binaryPath, ".")
	cmd.Dir = buildDir
	out, err := cmd.CombinedOutput()
	doneBuild()
	if err != nil {
		fmt.Fprintf(os.Stderr, "go build failed: %v\n%s\nGenerated Go source: %s\n", err, out, goFile)
		os.Exit(1)
	}

	return binaryPath
}

// collectGoRequires gathers [go.requires] from the project and all dependency rex.toml files.
func collectGoRequires() map[string]string {
	requires := map[string]string{}

	// Collect from the project's own rex.toml
	cwd, _ := os.Getwd()
	projectRoot := manifest.FindProjectRoot(cwd)
	if projectRoot != "" {
		m, _, err := manifest.Load(projectRoot)
		if err == nil {
			for mod, ver := range m.Go.Requires {
				requires[mod] = ver
			}
		}
	}

	// Collect from each dependency package's rex.toml
	for _, srcDir := range packageRoots {
		pkgRoot := filepath.Dir(srcDir) // src/ → package root
		m, _, err := manifest.Load(pkgRoot)
		if err != nil {
			continue
		}
		for mod, ver := range m.Go.Requires {
			if _, exists := requires[mod]; !exists {
				requires[mod] = ver
			}
		}
	}
	return requires
}

func mustWriteFile(path, content string) {
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing %s: %v\n", path, err)
		os.Exit(1)
	}
}

// rewriteCompanionPkg rewrites a companion .go file's package declaration to
// "package main" for inclusion in the flat build directory. Handles both the
// old format (//go:build ignore + package main) and the new format (package <name>).
var pkgDeclRe = regexp.MustCompile(`(?m)^package\s+\w+`)

func rewriteCompanionPkg(src string) string {
	// Strip old-style build tag if present (backwards compat)
	if strings.HasPrefix(src, "//go:build ignore\n") {
		src = src[len("//go:build ignore\n"):]
	}
	// Rewrite package declaration to main
	return pkgDeclRe.ReplaceAllString(src, "package main")
}

// resolveOverlayEntry detects when the user passes a target-overlay file
// (e.g., Foo.browser.rex or Foo.native.rex) and resolves to the base file.
// If no base file exists, treats it as a target-only module (like Std:Js).
// Returns the (possibly resolved) path and switches targetMode to match.
func resolveOverlayEntry(path string) string {
	knownTargets := []string{"native", "browser"}
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for _, t := range knownTargets {
		suffix := "." + t
		if strings.HasSuffix(base, suffix) {
			basePath := strings.TrimSuffix(base, suffix) + ext
			if _, err := os.Stat(basePath); err == nil {
				fmt.Fprintf(os.Stderr, "Note: resolved %s → %s + %s overlay\n", filepath.Base(path), filepath.Base(basePath), t)
				targetMode = t
				return basePath
			}
			// No base file — target-only module (e.g., browser-only). Just set target mode.
			targetMode = t
			return path
		}
	}
	return path
}

func readSourceWithOverlay(path string) (string, error) {
	base, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	src := string(base)

	// Build overlay path: Foo.rex -> Foo.<target>.rex
	ext := filepath.Ext(path)
	overlayPath := strings.TrimSuffix(path, ext) + "." + targetMode + ext
	if overlayPath == path {
		return src, nil
	}
	overlay, err := os.ReadFile(overlayPath)
	if err != nil {
		return src, nil // no overlay, that's fine
	}
	return src + "\n" + string(overlay), nil
}

// ---------------------------------------------------------------------------
// compileGoFile
// ---------------------------------------------------------------------------

func compileGoFile(path string) {
	path = resolveOverlayEntry(path)
	srcRoot := setupSrcRoot(path)

	source, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading file: %v\n", err)
		os.Exit(1)
	}

	prog, typeEnv, _, err := compileToIR(string(source), path, false, srcRoot)
	if err != nil {
		os.Exit(1)
	}

	goSrc, err := codegen.EmitGo(prog, typeEnv)
	if err != nil {
		printErr("Codegen error", err)
		os.Exit(1)
	}

	base := strings.TrimSuffix(filepath.Base(path), ".rex")
	goDir := base + "_go"
	goFile := filepath.Join(goDir, "main.go")
	binaryPath := base

	if err := os.MkdirAll(goDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating directory: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(goFile, []byte(goSrc), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing Go source: %v\n", err)
		os.Exit(1)
	}

	// Extract runtime
	if err := os.WriteFile(filepath.Join(goDir, "runtime.go"), []byte(codegen.RuntimeSource()), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing runtime.go: %v\n", err)
		os.Exit(1)
	}

	// Extract companion files
	modules := codegen.NeededModules(prog, typeEnv)
	for _, mod := range modules {
		src := stdlib.GoCompanion(mod)
		if src != "" {
			p := filepath.Join(goDir, "stdlib_"+strings.ToLower(mod)+".go")
			if err := os.WriteFile(p, []byte(src), 0644); err != nil {
				fmt.Fprintf(os.Stderr, "Error writing companion file: %v\n", err)
				os.Exit(1)
			}
		}
	}

	// Extract companion files for needed user package modules
	pkgCompanions := codegen.NeededPackageCompanions(prog, typeEnv)
	for _, pc := range pkgCompanions {
		pkgSrc, ok := packageRoots[pc.Namespace]
		if !ok {
			continue
		}
		modPath := strings.ReplaceAll(pc.Module, ".", "/")
		companionPath := filepath.Join(pkgSrc, modPath+".go")
		data, err := os.ReadFile(companionPath)
		if err != nil {
			continue
		}
		src := rewriteCompanionPkg(string(data))
		destName := "pkg_" + pc.Namespace + "_" + strings.ToLower(strings.ReplaceAll(pc.Module, ".", "_")) + ".go"
		p := filepath.Join(goDir, destName)
		if err := os.WriteFile(p, []byte(src), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing package companion file: %v\n", err)
			os.Exit(1)
		}
	}

	goRequires := collectGoRequires()
	goMod := fmt.Sprintf("module rex_%s\n\ngo 1.24\n", base)
	if len(goRequires) > 0 {
		goMod += "\nrequire (\n"
		for mod, ver := range goRequires {
			goMod += fmt.Sprintf("\t%s %s\n", mod, ver)
		}
		goMod += ")\n"
	}
	if err := os.WriteFile(filepath.Join(goDir, "go.mod"), []byte(goMod), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing go.mod: %v\n", err)
		os.Exit(1)
	}

	// Fetch Go dependencies if needed
	if len(goRequires) > 0 {
		tidyCmd := exec.Command("go", "mod", "tidy")
		tidyCmd.Dir = goDir
		if tidyOut, tidyErr := tidyCmd.CombinedOutput(); tidyErr != nil {
			fmt.Fprintf(os.Stderr, "go mod tidy failed: %v\n%s\n", tidyErr, tidyOut)
			os.Exit(1)
		}
	}

	absOutput, _ := filepath.Abs(binaryPath)
	cmd := exec.Command("go", "build", "-o", absOutput, ".")
	cmd.Dir = goDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "go build failed: %v\n%s\nGenerated Go source: %s\n", err, out, goFile)
		os.Exit(1)
	}

	fmt.Printf("Compiled %s → %s (%s)\n", path, binaryPath, goFile)
}

// ---------------------------------------------------------------------------
// compileJSFile
// ---------------------------------------------------------------------------

func compileJSFile(path string, outDir string) {
	path = resolveOverlayEntry(path)
	srcRoot := setupSrcRoot(path)

	source, err := readSourceWithOverlay(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading file: %v\n", err)
		os.Exit(1)
	}

	exprs, err := parser.Parse(source)
	if err != nil {
		printErr("Parse error", err)
		os.Exit(1)
	}

	if err := parser.ValidateToplevel(exprs); err != nil {
		printErr("Syntax error", err)
		os.Exit(1)
	}

	if err := parser.ValidateIndentation(exprs); err != nil {
		printErr("Indentation error", err)
		os.Exit(1)
	}

	exprs, err = typechecker.ReorderToplevel(exprs)
	if err != nil {
		printErr("Type error", err)
		os.Exit(1)
	}

	typeEnv, warnings, err := typechecker.CheckProgram(exprs, srcRoot)
	if err != nil {
		if te, ok := err.(*types.TypeError); ok {
			te.File = path
		}
		printErrWithSource("Type error", err, source)
		os.Exit(1)
	}
	handleWarnings(path, warnings)

	importInfo, err := ir.ResolveImports(exprs, srcRoot, targetMode, packageRoots)
	if err != nil {
		printErr("Import resolution error", err)
		os.Exit(1)
	}
	userExprs := ir.ApplyAliases(exprs, importInfo.Aliases)
	allExprs := append(importInfo.Decls, userExprs...)

	l := ir.NewLowerer()
	prog, err := l.LowerProgram(allExprs)
	if err != nil {
		printErr("IR error", err)
		os.Exit(1)
	}

	prog = ir.Shake(prog)

	jsSrc, err := codegen.EmitJS(prog, typeEnv, importInfo.JsBindings, moduleMode, importInfo.JsCompanions)
	if err != nil {
		printErr("Codegen error", err)
		os.Exit(1)
	}

	// Create output directory
	if err := os.MkdirAll(outDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating output directory: %v\n", err)
		os.Exit(1)
	}

	if err := writeJSProgram(outDir, jsSrc, importInfo.JsCompanions); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	htmlFile := filepath.Join(outDir, "index.html")
	htmlSrc := codegen.EmitBrowserHTML("Main.mjs")
	if err := os.WriteFile(htmlFile, []byte(htmlSrc), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing HTML file: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Compiled %s → %s/\n", path, outDir)
}

// writeJSProgram writes a compiled program as Main.mjs, with the companion
// files it imports next to it.
func writeJSProgram(dir, jsSrc string, companions []ir.JsCompanion) error {
	files := map[string]string{"Main.mjs": jsSrc}
	for _, c := range companions {
		files[c.Filename] = c.Source
	}
	if len(companions) > 0 {
		files["rex_prelude.mjs"] = codegen.GenerateJSPrelude()
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
			return fmt.Errorf("cannot write the compiled program: %w", err)
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// runFile
// ---------------------------------------------------------------------------

func runFile(path string, programArgs []string) {
	path = resolveOverlayEntry(path)
	srcRoot := setupSrcRoot(path)

	source, err := readSourceWithOverlay(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading file: %v\n", err)
		os.Exit(1)
	}

	// Frontend: parse → typecheck → IR
	prog, typeEnv, _, err := compileToIR(source, path, false, srcRoot)
	if err != nil {
		os.Exit(1) // errors already printed by compileToIR
	}

	// Validate main exists and unifies with List String -> Int
	mainScheme, ok := typeEnv["main"]
	if !ok {
		printErr("Type error", fmt.Errorf("no main function — add 'export main args = ...'"))
		os.Exit(1)
	}
	scheme, ok := mainScheme.(types.Scheme)
	if !ok {
		printErr("Type error", fmt.Errorf("main must be a function"))
		os.Exit(1)
	}
	mainTy := typechecker.Instantiate(scheme)
	expectedTy := types.TFun(types.TList(types.TString), types.TInt)
	if _, err := types.Unify(mainTy, expectedTy); err != nil {
		printErr("Type error", fmt.Errorf("main must have type List String -> Int, got %s", types.TypeToString(scheme.Ty)))
		os.Exit(1)
	}

	// Compile to Go and execute
	binary := buildGoProgram(prog, typeEnv, path, false)
	compileTiming.print()

	cmd := exec.Command(binary, programArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// ---------------------------------------------------------------------------
// buildBinary
// ---------------------------------------------------------------------------

func buildBinary(path string, outPath string) {
	path = resolveOverlayEntry(path)
	srcRoot := setupSrcRoot(path)

	src, err := readSourceWithOverlay(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading file: %v\n", err)
		os.Exit(1)
	}

	prog, typeEnv, _, err := compileToIR(src, path, false, srcRoot)
	if err != nil {
		os.Exit(1)
	}

	binary := buildGoProgram(prog, typeEnv, path, false)
	compileTiming.print()

	// Default output: lowercase basename without extension
	if outPath == "" {
		base := strings.TrimSuffix(filepath.Base(path), ".rex")
		outPath = strings.ToLower(base)
	}

	// Copy binary to output path
	data, err := os.ReadFile(binary)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading binary: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(outPath, data, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing binary: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Built %s\n", outPath)
}

// ---------------------------------------------------------------------------
// runTestFiles
// ---------------------------------------------------------------------------

// runTestFiles runs the tests in all files on one target and reports whether
// every file compiled and passed.
func runTestFiles(files []string, only string) bool {
	requested := targetMode
	if requested != "native" && requested != "browser" {
		fmt.Fprintf(os.Stderr, "%sError%s: unknown target '%s'. Use --target=native or --target=browser.\n", colorRed, colorReset, requested)
		return false
	}

	// An overlay file such as Foo.browser.rex picks its own target.
	paths := make([]string, len(files))
	firstTarget := ""
	for i, file := range files {
		targetMode = requested
		paths[i] = resolveOverlayEntry(file)
		if i == 0 {
			firstTarget = targetMode
		} else if targetMode != firstTarget {
			fmt.Fprintf(os.Stderr, "%sError%s: %s runs on the %s target and %s on the %s target. Test them in separate runs.\n",
				colorRed, colorReset, files[0], firstTarget, file, targetMode)
			return false
		}
	}

	if targetMode == "browser" {
		node, err := exec.LookPath("node")
		if err != nil {
			fmt.Fprintf(os.Stderr, "%sError%s: browser tests run on Node.js, but 'node' was not found on your PATH. Install it from https://nodejs.org and try again.\n", colorRed, colorReset)
			return false
		}
		return runTestsBatch(paths, func(t compiledTests, stdout, stderr io.Writer) bool {
			return runBrowserTests(node, t, only, stdout, stderr)
		})
	}
	if len(paths) == 1 {
		return runTests(paths[0], only)
	}
	return runTestsBatch(paths, func(t compiledTests, stdout, stderr io.Writer) bool {
		return runNativeTests(t, only, stdout, stderr)
	})
}

// compiledTests is a test file that made it through the frontend.
type compiledTests struct {
	path    string
	prog    *ir.Program
	typeEnv typechecker.TypeEnv
	imports *ir.ImportInfo
}

// runTestsBatch compiles the files one after another (the frontend keeps
// global state) and then runs them in parallel, printing results in order.
func runTestsBatch(files []string, run func(t compiledTests, stdout, stderr io.Writer) bool) bool {
	ok := make([]bool, len(files))
	outputs := make([]strings.Builder, len(files))
	compiled := make([]*compiledTests, len(files))
	for i, path := range files {
		srcRoot := setupSrcRoot(path)
		src, err := readSourceWithOverlay(path)
		if err != nil {
			printTestErr(path, "error", err)
			continue
		}
		prog, typeEnv, imports, err := compileToIR(src, path, true, srcRoot)
		if err != nil {
			continue // already printed by compileToIR
		}
		compiled[i] = &compiledTests{path: path, prog: prog, typeEnv: typeEnv, imports: imports}
	}

	if len(files) == 1 {
		return compiled[0] != nil && run(*compiled[0], os.Stdout, os.Stderr)
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, 4) // limit parallel builds
	for i, t := range compiled {
		if t == nil {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			ok[i] = run(*t, &outputs[i], &outputs[i])
		}()
	}
	wg.Wait()

	var failed []string
	for i, path := range files {
		fmt.Print(outputs[i].String())
		if !ok[i] {
			failed = append(failed, path)
		}
	}
	if len(failed) > 0 {
		fmt.Fprintf(os.Stderr, "%s%d of %d files failed%s:\n  %s\n", colorRed, len(failed), len(files), colorReset, strings.Join(failed, "\n  "))
	}
	return len(failed) == 0
}

// runNativeTests builds one test binary in its own directory and runs it.
func runNativeTests(t compiledTests, only string, stdout, stderr io.Writer) bool {
	goSrc, err := codegen.EmitGoTests(t.prog, t.typeEnv)
	if err != nil {
		fmt.Fprintf(stderr, "Codegen error: %v\n", err)
		return false
	}
	buildDir, err := os.MkdirTemp("", "rex-test-*")
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return false
	}
	defer os.RemoveAll(buildDir)

	base := strings.TrimSuffix(filepath.Base(t.path), ".rex")
	os.WriteFile(filepath.Join(buildDir, "main.go"), []byte(goSrc), 0644)
	os.WriteFile(filepath.Join(buildDir, "go.mod"), []byte(fmt.Sprintf("module rex_%s\n\ngo 1.24\n", base)), 0644)
	os.WriteFile(filepath.Join(buildDir, "runtime.go"), []byte(codegen.RuntimeSource()), 0644)
	for _, mod := range codegen.NeededModules(t.prog, t.typeEnv) {
		src := stdlib.GoCompanion(mod)
		if src != "" {
			p := filepath.Join(buildDir, "stdlib_"+strings.ToLower(strings.ReplaceAll(mod, ".", "_"))+".go")
			os.WriteFile(p, []byte(src), 0644)
		}
	}

	binaryPath := filepath.Join(buildDir, "program")
	cmd := exec.Command("go", "build", "-o", binaryPath, ".")
	cmd.Dir = buildDir
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(stderr, "go build failed: %v\n%s\n", err, out)
		return false
	}
	return runTestProcess(t.path, binaryPath, nil, only, stdout, stderr)
}

// runBrowserTests compiles one test file to JavaScript and runs it under node.
func runBrowserTests(node string, t compiledTests, only string, stdout, stderr io.Writer) bool {
	jsSrc, err := codegen.EmitJSTests(t.prog, t.typeEnv, t.imports.JsBindings, t.imports.JsCompanions)
	if err != nil {
		fmt.Fprintf(stderr, "Codegen error: %v\n", err)
		return false
	}
	dir, err := os.MkdirTemp("", "rex-test-*")
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return false
	}
	defer os.RemoveAll(dir)
	if err := writeJSProgram(dir, jsSrc, t.imports.JsCompanions); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return false
	}
	launcher := filepath.Join(dir, "rex_tests.mjs")
	if err := os.WriteFile(launcher, []byte(codegen.JSTestLauncher("Main.mjs")), 0644); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return false
	}
	return runTestProcess(t.path, node, []string{launcher}, only, stdout, stderr)
}

// runTestProcess runs a compiled test program. Both targets take the --only
// pattern as their last argument and exit with 1 when a test failed.
func runTestProcess(path, program string, args []string, only string, stdout, stderr io.Writer) bool {
	if only != "" {
		args = append(args, only)
	}
	cmd := exec.Command(program, args...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	if err == nil {
		return true
	}
	if _, isExit := err.(*exec.ExitError); !isExit {
		printTestErr(path, "error", err)
	}
	return false
}

// ---------------------------------------------------------------------------
// runTests
// ---------------------------------------------------------------------------

// runTests builds and runs a single native test file in the project's build
// folder.
func runTests(path string, only string) bool {
	srcRoot := setupSrcRoot(path)

	src, err := readSourceWithOverlay(path)
	if err != nil {
		printTestErr(path, "error", err)
		return false
	}

	// Frontend: parse → typecheck → IR (test mode)
	prog, typeEnv, _, err := compileToIR(src, path, true, srcRoot)
	if err != nil {
		return false // errors already printed
	}

	// Compile and run tests
	binary := buildGoProgram(prog, typeEnv, path, true)
	compileTiming.print()
	return runTestProcess(path, binary, nil, only, os.Stdout, os.Stderr)
}
