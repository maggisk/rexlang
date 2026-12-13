package typechecker

import (
	"fmt"
	"maps"
	"testing"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/programtest"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/types"
)

// checkedProgram is a program that has been checked.
type checkedProgram struct {
	*Result
	main *resolve.Module
}

// typeOf returns the type of a definition in the main module.
func (p *checkedProgram) typeOf(t *testing.T, name string) types.Scheme {
	t.Helper()
	for _, d := range p.main.Definitions {
		if d.Sym.Name == name {
			return p.Program.SchemeOf(d.Sym)
		}
	}
	for _, e := range p.main.Externals {
		if e.Name == name {
			return p.Program.SchemeOf(e.Sym)
		}
	}
	t.Fatalf("there is no %s", name)
	return types.Scheme{}
}

// binding returns a definition of the main module in the typed program.
func (p *checkedProgram) binding(t *testing.T, name string) *core.Binding {
	t.Helper()
	for _, step := range p.Program.Entries[0].Steps {
		if step.Group == nil {
			continue
		}
		for _, b := range step.Group.Bindings {
			if b.Sym.Name == name {
				return b
			}
		}
	}
	t.Fatalf("there is no %s", name)
	return nil
}

// checkWith checks a program that is going to run. library holds the sources of
// its other modules by name.
func checkWith(library map[string]string, code string) (*checkedProgram, error) {
	p, err := resolved(library, code)
	if err != nil {
		return nil, err
	}
	result, err := Check(p, func(*resolve.Module) bool { return true })
	if err == nil {
		if problem := core.Verify(result.Program); problem != nil {
			panic(fmt.Sprintf("the typed tree makes no sense:\n%v\n\n%s", problem, code))
		}
	}
	return &checkedProgram{result, p.Entries[0]}, err
}

func resolved(library map[string]string, code string) (*resolve.Program, error) {
	sources := maps.Clone(library)
	if sources == nil {
		sources = map[string]string{}
	}
	sources["Main"] = code
	return programtest.Resolve("native", sources)
}

// typecheck checks a program of one module.
func typecheck(code string) error {
	_, err := checkWith(nil, code)
	return err
}

// warningsOf typechecks a program that is right and returns its warnings.
func warningsOf(t *testing.T, code string) []*diag.Diagnostic {
	t.Helper()
	p, err := checkWith(nil, code)
	if err != nil {
		t.Fatal(err)
	}
	return p.Warnings
}

func getScheme(t *testing.T, code, name string) types.Scheme {
	t.Helper()
	p, err := checkWith(nil, code)
	if err != nil {
		t.Fatal(err)
	}
	return p.typeOf(t, name)
}
