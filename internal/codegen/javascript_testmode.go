package codegen

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/typechecker"
	"github.com/maggisk/rexlang/internal/types"
)

// This file holds what the JavaScript backend emits only for
// `rex --test --target=browser`. The module it produces exports
// runTests(only) and is started by JSTestLauncher.

// JSTestLauncher returns the script that node runs. It imports the compiled
// tests dynamically so that a module that fails to load is reported as a
// failure instead of a raw stack trace. The optional argument is the --only
// pattern.
func JSTestLauncher(testModule string) string {
	return fmt.Sprintf(`let ok = false;
try {
  const { runTests } = await import(%s);
  ok = runTests(process.argv[2] ?? "");
} catch (e) {
  console.error("FAIL: the compiled tests did not load — " + e);
}
process.stdout.write("", () => process.exit(ok ? 0 : 1));
`, jsString("./"+testModule))
}

func (g *jsGen) emitDTest(d ir.DTest) error {
	for _, tf := range g.testFuncs {
		if tf.name != d.Name {
			continue
		}
		g.w("function %s() {", tf.funcName)
		g.indent = 1
		g.locals = make(map[string]bool)
		if err := g.emitExprStmt(d.Body, false); err != nil {
			return err
		}
		g.indent = 0
		g.w("}\n")
	}
	return nil
}

// emitTestRunner emits runTests, which prints what the native test runner
// prints (see emitTestMain in golang.go).
func (g *jsGen) emitTestRunner() {
	g.w("const $tests = [")
	for _, tf := range g.testFuncs {
		g.w("  [%s, %s],", jsString(tf.name), tf.funcName)
	}
	g.w("];\n")
	resetActors := ""
	if g.usesConcurrency {
		resetActors = "\n    _currentPid = $mainPid;"
		g.w("const $mainPid = _currentPid;\n")
	}
	fmt.Fprintf(g.buf, `export function runTests(only) {
  let passed = 0, failed = 0, skipped = 0;
  for (const [name, test] of $tests) {
    if (only !== "" && !name.includes(only)) { skipped++; continue; }%s
    try {
      test();
      passed++;
    } catch (e) {
      failed++;
      const reason = !(e instanceof Error) ? String(e) : e.name === "Error" ? e.message : e.name + ": " + e.message;
      console.error("FAIL: " + name + " — " + reason);
    }
  }
  console.log(passed + " passed, " + failed + " failed" + (skipped > 0 ? ", " + skipped + " skipped" : ""));
  return failed === 0;
}
`, resetActors)
}

// emitMissingExternals defines every external that has no JavaScript
// implementation as something that fails with a readable message. Without it a
// test would fail on a ReferenceError that names generated code, or, when the
// external shares its name with a string builtin, silently run that instead.
func (g *jsGen) emitMissingExternals(prog *ir.Program) string {
	var b strings.Builder
	for _, d := range prog.Decls {
		ext, ok := d.(ir.DExternal)
		if !ok || g.hasJSImplementation(ext.Name) {
			continue
		}
		g.companionHandled[ext.Name] = true // keep builtin interception away
		name := jsVarName(ext.Name)
		throw := fmt.Sprintf("{ throw new Error(%s); }", jsString(externalDisplayName(ext.Name)+" is not available on the browser target"))
		if g.externalIsFunction(ext.Name) {
			fmt.Fprintf(&b, "const %s = () => %s;\n", name, throw)
		} else {
			fmt.Fprintf(&b, "Object.defineProperty(globalThis, %s, { get() %s });\n", jsString(name), throw)
		}
	}
	if b.Len() > 0 {
		b.WriteString("\n")
	}
	return b.String()
}

// hasJSImplementation reports whether a companion file or the code generator
// itself provides an external.
func (g *jsGen) hasJSImplementation(name string) bool {
	if g.companionHandled[name] || jsFfiBuiltin(name) != "" {
		return true
	}
	for _, b := range g.jsBindings {
		if b.MangledName == name {
			return true
		}
	}
	switch name {
	case "Std$Process$spawn", "Std$Process$send", "Std$Process$receive", "Std$Process$call":
		return true
	}
	return false
}

// externalIsFunction reports whether an external takes arguments. When its type
// is unknown the answer is no, which makes any use of it fail.
func (g *jsGen) externalIsFunction(name string) bool {
	entry, ok := g.typeEnv[name]
	if !ok {
		entry, ok = g.typeEnv[shortName(name)]
	}
	if !ok {
		entry = typechecker.LookupModuleType(name)
	}
	scheme, ok := entry.(types.Scheme)
	return ok && paramType(scheme.Ty) != nil
}

// externalDisplayName turns "Std$Http$Server$httpServe" into
// "Std:Http.Server.httpServe".
func externalDisplayName(name string) string {
	module := externalModule(name)
	if module == "" {
		return name
	}
	return externalNamespace(name) + ":" + module + "." + shortName(name)
}

// jsString returns s as a JavaScript string literal.
func jsString(s string) string {
	data, err := json.Marshal(s)
	if err != nil {
		panic(err) // a string always marshals
	}
	return string(data)
}
