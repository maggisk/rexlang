package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/compile"
	"github.com/maggisk/rexlang/internal/diag"
)

// checkProject checks the library in the current directory, and that the files that implement its externals fit. It
// does so for the targets in rex.toml, which are both if it has none, or for the one that was asked for.
func (o options) checkProject() {
	cwd, err := os.Getwd()
	if err != nil {
		fail(err)
	}
	if o.target != "" {
		if err := checkFor(cwd, o.target, ""); err != nil {
			fail(err)
		}
		return
	}
	targets, withModules, err := compile.TargetsOf(cwd)
	if err != nil {
		fail(err)
	}
	same := func(a, b *diag.Diagnostic) bool { return *a == *b }
	var failed []string
	var first []*diag.Diagnostic // what is wrong with the files for both targets is only shown once
	for _, target := range targets {
		if !slices.Contains(withModules, target) {
			fmt.Printf("%s: No module is for this target\n", target)
			continue
		}
		err := checkFor(cwd, target, target+": ")
		if err == nil {
			continue
		}
		if failed = append(failed, target); len(failed) > 1 && slices.EqualFunc(diag.All(err), first, same) {
			fmt.Fprintf(os.Stderr, "%s: the same error\n", target)
			continue
		}
		first = diag.All(err)
		fmt.Fprintf(os.Stderr, "%s: there is an error\n", target)
		printError(err)
	}
	switch len(failed) {
	case 0:
	case 1:
		hint := ""
		if len(withModules) > 1 && slices.ContainsFunc(first, func(d *diag.Diagnostic) bool { return d.NotHere }) {
			hint = map[string]string{
				"browser": ". If the project is only meant for native, say so in the [package] section of rex.toml: targets = [\"native\"]",
				"native":  ". If the project is only meant for the browser, say so in the [package] section of rex.toml: targets = [\"browser\"]",
			}[failed[0]]
		}
		failUsage("rex check failed for the %s target%s", failed[0], hint)
	default:
		failUsage("rex check failed for both targets")
	}
}

// checkFor checks the project for a target. Every line that it prints starts with the prefix.
func checkFor(dir, target, prefix string) error {
	say := func(format string, args ...any) { fmt.Printf(prefix+format+"\n", args...) }
	p, err := compile.CheckProject(dir, target)
	if p != nil {
		for _, w := range p.Warnings {
			printWarning(w)
		}
	}
	if err != nil {
		return err
	}
	say("Rex type-check passed")

	// Those that only the other target has. That no target has one is only said when the files are written that companion files need
	others, problem := p.CheckExternals()
	if len(others) > 0 {
		other := map[string]string{"native": "browser", "browser": "native"}[target]
		say("Only for the %s target: %s", other, strings.Join(others, ", "))
	}

	if target == "browser" {
		written, err := p.CheckJavaScript()
		if err != nil {
			return err
		}
		for _, path := range written {
			say("Generated %s", path)
		}
		switch {
		case problem != nil:
			return problem
		case len(written) == 0:
			say("No JavaScript companion files found — skipping the files for them")
		default:
			say("JS companion check passed")
		}
		return nil
	}
	found, err := p.CheckGo()
	switch {
	case err != nil:
		return err
	case problem != nil:
		return problem
	case found:
		say("Go compilation passed")
	default:
		say("No Go companion files found — skipping Go compilation")
	}
	return nil
}
