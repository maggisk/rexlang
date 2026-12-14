package codegen

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/maggisk/rexlang/internal/ir"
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
  ok = await runTests(process.argv[2] ?? "");
} catch (e) {
  console.error("FAIL: the compiled tests did not load — " + e);
}
process.stdout.write("", () => process.exit(ok ? 0 : 1));
`, jsString("./"+testModule))
}

func (g *jsGen) emitDTest(d ir.DTest) {
	i := slices.IndexFunc(g.testFuncs, func(t testFuncInfo) bool { return t.name == d.Name })
	g.w("%s %s() {", functionWord(d.Waits || g.usesActors), g.testFuncs[i].funcName)
	g.startFunction()
	g.inFunction(d.Waits || g.usesActors, func() { g.emitExpr(d.Body, jsDest{}) })
	g.w("}\n")
}

// emitTestRunner emits runTests, which prints what the native test runner
// prints (see rexTests in runtime.go).
func (g *jsGen) emitTestRunner() {
	g.w("const $tests = [")
	for _, tf := range g.testFuncs {
		g.w("  [%s, %s, %s],", jsString(tf.name), cmp.Or(tf.funcName, "null"), jsString(tf.skip))
	}
	g.w("];\n")
	run, constants := "$catch(test)", ""
	if g.usesActors { // a test can have to wait, so each is a task
		run = "await $outcome(test())"
		g.buf.WriteString(`function $outcome(gen) {
  return new Promise((resolve) => $start(gen, (isError, value) => resolve(isError ? $describe(value) : "")));
}

`)
		if len(g.late) > 0 {
			constants = "\n  if ($broken === \"\") $broken = await $outcome($constants());"
		}
	}
	fmt.Fprintf(g.buf, `export async function runTests(only) {%s
  if ($broken !== "") {
    console.error("FAIL: the tests did not start — " + $broken);
    return false;
  }
  let passed = 0, failed = 0, skipped = 0;
  for (const [name, test, skip] of $tests) {
    if (only !== "" && !name.includes(only)) { skipped++; continue; }
    if (skip !== "") { skipped++; console.error("SKIP: " + name + " — " + skip); continue; }
    const problem = %s;
    if (problem === "") { passed++; continue; }
    failed++;
    console.error("FAIL: " + name + " — " + problem);
  }
  console.log(passed + " passed, " + failed + " failed" + (skipped > 0 ? ", " + skipped + " skipped" : ""));
  return failed === 0;
}
`, constants, run)
}

// jsString returns s as a JavaScript string literal.
func jsString(s string) string {
	data, err := json.Marshal(s)
	if err != nil {
		panic(err) // a string always marshals
	}
	return string(data)
}
