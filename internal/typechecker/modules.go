package typechecker

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/parser"
	"github.com/maggisk/rexlang/internal/stdlib"
	"github.com/maggisk/rexlang/internal/types"
)

// Module is the result of checking a module.
type Module struct {
	exports map[string]*binding
	all     map[string]*binding // also the names that are not exported
	// Exported types, which can be imported by name. Their names are visible
	// to whoever imports anything of the module, so doing so changes nothing.
	typeNames map[string]bool

	// What the module declares, and what the modules it imports do
	types     map[string]*TypeInfo
	traits    map[string]*Trait
	instances map[string]*instance
}

var (
	moduleCache   = map[string]*Module{}
	moduleCacheMu sync.Mutex

	packageRoots   map[string]string // package name → abs path to package src/
	packageRootsMu sync.Mutex

	target   string // compilation target ("native", "browser", etc.)
	targetMu sync.Mutex

	importStack   []string // for circular import detection
	importStackMu sync.Mutex
)

// SetPackageRoots sets the package name → src/ path mapping for package imports.
func SetPackageRoots(roots map[string]string) {
	packageRootsMu.Lock()
	packageRoots = roots
	packageRootsMu.Unlock()
}

func getPackageRoots() map[string]string {
	packageRootsMu.Lock()
	defer packageRootsMu.Unlock()
	return packageRoots
}

// SetTarget sets the compilation target (e.g. "native", "browser").
func SetTarget(t string) {
	targetMu.Lock()
	target = t
	targetMu.Unlock()
}

func getTarget() string {
	targetMu.Lock()
	defer targetMu.Unlock()
	return target
}

// pushImport notes that a module is being loaded. It fails if it already is.
func pushImport(name string) error {
	importStackMu.Lock()
	defer importStackMu.Unlock()
	for _, s := range importStack {
		if s == name {
			return errorAt(0, "circular import: %s", strings.Join(append(importStack[:len(importStack):len(importStack)], name), " -> "))
		}
	}
	importStack = append(importStack, name)
	return nil
}

func popImport() {
	importStackMu.Lock()
	importStack = importStack[:len(importStack)-1]
	importStackMu.Unlock()
}

// ---------------------------------------------------------------------------
// Source files
// ---------------------------------------------------------------------------

// moduleSource is the source code of a module.
type moduleSource struct {
	text    string
	path    string // for error messages
	srcRoot string // where the modules that it imports are
}

// findModule reads the source of a module: Std:List, package:Module or Module.
func findModule(name, srcRoot string) (moduleSource, error) {
	namespace, rest, qualified := strings.Cut(name, ":")
	switch {
	case qualified && namespace == "Std":
		text, err := stdlib.SourceForTarget(rest, getTarget())
		if err != nil {
			return moduleSource{}, errorAt(0, "unknown module: %s", name)
		}
		return moduleSource{text: text, path: name, srcRoot: srcRoot}, nil
	case qualified:
		root, ok := getPackageRoots()[namespace]
		if !ok {
			return moduleSource{}, errorAt(0, "unknown package '%s' in '%s' (not in rex.toml?)", namespace, name)
		}
		srcRoot = root
	case srcRoot == "":
		return moduleSource{}, errorAt(0, "user module import '%s' requires a src/ directory", name)
	default:
		rest = name
	}
	base := filepath.Join(srcRoot, strings.ReplaceAll(rest, ".", string(filepath.Separator)))
	path := base + ".rex"
	text, err := readWithOverlay(base, getTarget())
	if err != nil {
		return moduleSource{}, errorAt(0, "module not found: %s (looked for %s)", name, path)
	}
	return moduleSource{text: text, path: path, srcRoot: srcRoot}, nil
}

// readWithOverlay reads base.rex followed by base.target.rex. One of them may
// be missing.
func readWithOverlay(base, target string) (string, error) {
	text, err := os.ReadFile(base + ".rex")
	if target == "" {
		return string(text), err
	}
	overlay, overlayErr := os.ReadFile(base + "." + target + ".rex")
	switch {
	case overlayErr != nil:
		return string(text), err
	case err != nil:
		return string(overlay), nil
	}
	return string(text) + "\n" + string(overlay), nil
}

// ---------------------------------------------------------------------------
// Checking modules
// ---------------------------------------------------------------------------

// CheckModule checks an imported module. The result is kept for the next time.
func CheckModule(name, srcRoot string) (*Module, error) {
	moduleCacheMu.Lock()
	m, ok := moduleCache[name]
	moduleCacheMu.Unlock()
	if ok {
		return m, nil
	}
	if err := pushImport(name); err != nil {
		return nil, err
	}
	defer popImport()

	source, err := findModule(name, srcRoot)
	if err != nil {
		return nil, err
	}
	m, err = checkSource(name, source)
	if err != nil {
		// A line number only makes sense together with the file
		var te *types.TypeError
		if errors.As(err, &te) && te.File == "" {
			te.File, te.Source = source.path, source.text
		}
		return nil, err
	}
	moduleCacheMu.Lock()
	moduleCache[name] = m
	moduleCacheMu.Unlock()
	return m, nil
}

func checkSource(name string, source moduleSource) (*Module, error) {
	exprs, err := parser.Parse(source.text)
	if err != nil {
		return nil, err
	}
	var tc *checker
	if name == preludeName {
		tc = checkerOn(builtins(), source.srcRoot)
	} else if tc, err = newChecker(source.srcRoot); err != nil {
		return nil, err
	}
	if err := tc.checkModule(exprs, false); err != nil {
		return nil, err
	}
	return tc.asModule(exprs), nil
}

const preludeName = "Std:Prelude"

// isPrelude reports whether a program is the Prelude itself, as when its tests
// run. It declares what the Prelude does, so it has to do without it.
func isPrelude(exprs []ast.Expr, prelude *Module) bool {
	own := map[string]bool{numTrait: true}
	for _, e := range exprs {
		if d, ok := e.(ast.TraitDecl); ok {
			own[d.Name] = true
		}
	}
	for name := range prelude.traits {
		if !own[name] {
			return false
		}
	}
	return true
}

// newChecker returns a checker for a module, which sees all of the Prelude.
func newChecker(srcRoot string) (*checker, error) {
	prelude, err := CheckModule(preludeName, "")
	if err != nil {
		return nil, err
	}
	return checkerOn(prelude, srcRoot), nil
}

func checkerOn(base *Module, srcRoot string) *checker {
	tc := &checker{
		base:         base,
		declarations: newDeclarations(),
		globals:      map[string]*binding{},
		groups:       map[string]*group{},
		localTypes:   map[string]bool{},
		localTraits:  map[string]bool{},
		srcRoot:      srcRoot,
	}
	tc.merge(base)
	for name, b := range base.all {
		tc.globals[name] = b
	}
	return tc
}

// importModule makes what a module exports visible. bind adds a name.
func (tc *checker) importModule(imp ast.Import, bind func(string, *binding)) error {
	m, err := CheckModule(imp.Module, tc.srcRoot)
	if err != nil {
		return err
	}
	tc.merge(m)
	if imp.Alias != "" {
		tc.modules[imp.Alias] = m
		return nil
	}
	for _, name := range imp.Names {
		if b := m.exports[name]; b != nil {
			bind(name, b)
		} else if !m.typeNames[name] {
			return errorAt(0, "'%s' is not exported by module '%s'", name, imp.Module)
		}
	}
	return nil
}

// asModule returns the checked module as others see it.
func (tc *checker) asModule(exprs []ast.Expr) *Module {
	m := &Module{
		exports:   map[string]*binding{},
		all:       tc.globals,
		typeNames: map[string]bool{},
		types:     map[string]*TypeInfo{},
		traits:    tc.traits,
		instances: tc.instances,
	}
	for name, info := range tc.types {
		if info.Opaque && !info.Private {
			outside := *info
			outside.Private = true
			info = &outside
		}
		m.types[name] = info
	}
	export := func(name string) {
		if b := tc.globals[name]; b != nil && name != "_" {
			m.exports[name] = b
		}
	}
	for _, expr := range exprs {
		switch e := expr.(type) {
		case ast.Export:
			for _, name := range e.Names {
				export(name)
			}
		case ast.Let:
			if e.Exported {
				export(e.Name)
			}
		case ast.LetRec:
			for _, b := range e.Bindings {
				if b.Exported {
					export(b.Name)
				}
			}
		case ast.ExternalDecl:
			if e.Exported {
				export(e.Name)
			}
		case ast.TypeDecl:
			if e.Exported && !e.Opaque {
				m.typeNames[e.Name] = true
				for _, c := range tc.types[e.Name].Ctors {
					export(c.Name)
				}
			}
		case ast.TraitDecl:
			if e.Exported {
				for _, method := range e.Methods {
					export(method.Name)
				}
			}
		}
	}
	return m
}

// LookupModuleType returns the type of a name in an imported module, whether it
// is exported or not. The backends write such names as Std$String$replace or
// Std$Http$Server$httpServe.
func LookupModuleType(qualifiedName string) (types.Scheme, bool) {
	parts := strings.Split(qualifiedName, "$")
	if len(parts) < 3 {
		return types.Scheme{}, false
	}
	last := len(parts) - 1
	module := parts[0] + ":" + strings.Join(parts[1:last], ".")

	moduleCacheMu.Lock()
	m := moduleCache[module]
	moduleCacheMu.Unlock()
	if m == nil {
		return types.Scheme{}, false
	}
	b := m.all[parts[last]]
	if b == nil {
		return types.Scheme{}, false
	}
	return b.scheme, true
}

// ---------------------------------------------------------------------------
// What exists without any declaration
// ---------------------------------------------------------------------------

func builtins() *Module {
	a := types.TVar{Name: "a"}
	anyA := []string{"a"}
	m := &Module{
		all: map[string]*binding{
			"not":       {scheme: types.Scheme{Ty: types.TFun(types.TBool, types.TBool)}},
			"error":     {scheme: types.Scheme{Vars: anyA, Ty: types.TFun(types.TString, a)}},
			"todo":      {scheme: types.Scheme{Vars: anyA, Ty: types.TFun(types.TString, a)}, todo: true},
			"showInt":   {scheme: types.Scheme{Ty: types.TFun(types.TInt, types.TString)}},
			"showFloat": {scheme: types.Scheme{Ty: types.TFun(types.TFloat, types.TString)}},
		},
		types:     map[string]*TypeInfo{},
		traits:    map[string]*Trait{},
		instances: map[string]*instance{},
	}
	for _, name := range []string{"Int", "Float", "String", "Bool", "Unit"} {
		m.types[name] = &TypeInfo{Name: name}
	}
	m.types["List"] = &TypeInfo{Name: "List", Params: anyA, uses: []usage{gives | holds}}
	// The backends turn what host functions return into Maybe and Result, so
	// the stdlib uses these names without importing the modules that define
	// them. Importing those would bring in all they contain, and types are told
	// apart by name only (plan step 2): a program could no longer have a Result
	// of its own and also use Std:IO.
	m.types["Maybe"] = &TypeInfo{Name: "Maybe", Params: anyA, uses: []usage{gives | holds}}
	m.types["Result"] = &TypeInfo{Name: "Result", Params: []string{"a", "e"}, uses: []usage{gives | holds, gives | holds}}
	num := &Trait{Name: numTrait, Param: "a"}
	m.traits[numTrait] = num
	for _, name := range []string{"Int", "Float"} {
		m.instances[instanceKey(numTrait, name)] = &instance{trait: num, target: m.types[name], unit: unit{state: checked}}
	}
	return m
}
