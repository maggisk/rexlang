package resolve

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/symbol"
)

// This file is about platform name : Type in Foo.rex, which says what both Foo.native.rex and Foo.browser.rex
// define. docs/platform-spec.md has the rules. A program has one of these files, so only that one is looked at.
//
// The name stands for the definition or external in that file, which has a symbol like any other. The type
// checker gives it the type of the declaration.

// fileOf returns the file that a line of the module is in, and the target if the file is only for one.
func (r *resolver) fileOf(line int) (*modules.File, string) {
	file, _ := r.Source.Locate(line)
	_, only := modules.SplitTarget(file.Name)
	return file, only
}

// nextFile returns the name of the file for a target, "" for all of them.
func (r *resolver) nextFile(target string) string {
	base, _ := modules.SplitTarget(r.Source.Files[0].Name)
	if target == "" {
		return base
	}
	return strings.TrimSuffix(base, ".rex") + "." + target + ".rex"
}

// declaredAt says where a declaration is, for a message about another line.
func (r *resolver) declaredAt(p *ast.PlatformDecl, here int) string {
	return r.Source.LineFrom(here, p.Line)
}

// platforms makes sure that everything that is declared with platform is defined where it has to be. The imports
// of the module are known, and nothing else.
func (r *resolver) platforms(d *declarations) error {
	declared := map[string]*ast.PlatformDecl{}
	for _, p := range d.platforms {
		if _, only := r.fileOf(p.Line); only != "" {
			return errorAt(p.Line, "'platform' says what the files for both targets define, so it belongs in %s, and not in a file for one target. Move this declaration there", r.nextFile(""))
		}
		if first := declared[p.Name]; first != nil {
			return errorAt(p.Line, "'%s' is declared twice (first at %s)", p.Name, r.declaredAt(first, p.Line))
		}
		declared[p.Name] = p
		if s := r.top.names.values[p.Name]; s != nil {
			if err := r.importedPlatform(p, s); err != nil {
				return err
			}
		}
	}
	defined := map[string]bool{}
	define := func(name string, line int) error {
		p := declared[name]
		if _, only := r.fileOf(line); p != nil && only == "" {
			return errorAt(line, "'%s' is declared with 'platform' (%s), so %s and %s define it, and this file cannot. Move this definition there, or leave out the declaration",
				name, r.declaredAt(p, line), r.nextFile("native"), r.nextFile("browser"))
		}
		defined[name] = true
		return nil
	}
	for _, l := range d.lets {
		if err := define(l.Name, l.Line); err != nil {
			return err
		}
	}
	for _, e := range d.externals {
		if err := define(e.Name, e.Line); err != nil {
			return err
		}
	}
	for _, t := range d.traits {
		for _, m := range t.Methods {
			if p := declared[m.Name]; p != nil {
				return errorAt(m.Line, "'%s' is a method of the trait %s, but %s declares it with 'platform'. One of them needs another name", m.Name, t.Name, r.declaredAt(p, m.Line))
			}
		}
	}
	for _, p := range d.platforms {
		if !defined[p.Name] {
			return r.noPlatform(p)
		}
	}
	return nil
}

// importedPlatform is the error for a name that is declared and also imported.
func (r *resolver) importedPlatform(p *ast.PlatformDecl, s *symbol.Symbol) error {
	from := r.top.origins[s]
	module := r.spelling(from.from)
	alias := r.top.freeAlias(module, nil)
	if _, only := r.fileOf(from.line); only == "" {
		return errorAt(p.Line, "%s, so this declaration needs another name. Or give the module a name, as in: import %s as %s. Then %s.%s is the imported one",
			r.importedFrom(p.Name, from, p.Line), module, alias, alias, p.Name)
	}
	return errorAt(from.line, "%s declares '%s' (%s), so this file has to define it, and an import does not. Give the module a name and define it:\n\n    import %s as %s\n\n    %[2]s = %[5]s.%[2]s",
		r.nextFile(""), p.Name, r.declaredAt(p, from.line), module, alias)
}

// noPlatform is the error for a declaration that the file for the target does not follow.
func (r *resolver) noPlatform(p *ast.PlatformDecl) error {
	file := r.nextFile(r.program.Source.Target)
	missing := fmt.Sprintf("%s does not define '%s', which %s declares for every platform. Write it there", file, p.Name, r.nextFile(""))
	if len(r.Source.Files) == 1 {
		missing = fmt.Sprintf("there is no file %s to define '%s', which %s declares for every platform. Make one with this in it", file, p.Name, r.nextFile(""))
	}
	name := p.Name
	ty := p.Type
	for {
		if c, ok := ty.(ast.TyConstrained); ok {
			ty = c.Inner
			continue
		}
		f, ok := ty.(ast.TyFun)
		if !ok {
			break
		}
		name, ty = name+" _", f.Ret
	}
	return errorAt(p.Line, "%s:\n\n    %s =\n        todo \"%s\"", missing, name, p.Name)
}

// definePlatforms connects the declarations with what defines them.
func (r *resolver) definePlatforms(d *declarations) error {
	exportedBy := map[string]int{} // the line of a list
	for _, list := range d.exports {
		for _, name := range list.Names {
			exportedBy[name] = list.Line
		}
	}
	r.Platforms = map[*symbol.Symbol]*ast.PlatformDecl{}
	for _, p := range d.platforms {
		s := r.all.values[p.Name]
		r.Platforms[s] = p
		export := func(exported *bool, line int) error {
			if list := exportedBy[p.Name]; list != 0 {
				*exported, line = true, list
			}
			if *exported && !p.Exported {
				return errorAt(line, "this exports '%s', but its declaration (%s) does not. That one decides, for both targets. Write 'export platform %[1]s : ...' there, or leave out the export here", p.Name, r.declaredAt(p, line))
			}
			*exported = p.Exported
			return nil
		}
		for i := range r.Externals {
			if e := &r.Externals[i]; e.Sym == s {
				if err := export(&e.Exported, e.Line); err != nil {
					return err
				}
			}
		}
		for _, def := range r.Definitions {
			if def.Sym == s {
				if err := export(&def.Exported, def.Line); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// platformTypes resolves the types of the declarations. They mean the same on both targets, so everything in them
// has to be from the file for both.
func (r *resolver) platformTypes(d *declarations) error {
	for _, p := range d.platforms {
		var err error
		if p.Type, err = r.typ(p.Type, p.Line); err != nil {
			return err
		}
		if err := r.sameOnBoth(p.Type, p.Line, nil); err != nil {
			return err
		}
	}
	return nil
}

// sameOnBoth looks for something in a type that only the file for one target knows. An alias is what it stands
// for. through has the aliases that lead to this type.
func (r *resolver) sameOnBoth(syntax ast.TySyntax, line int, through []string) error {
	var err error
	check := func(name string, s *symbol.Symbol) {
		if err != nil || s == nil || slices.Contains(through, name) {
			return
		}
		at, imported := r.broughtBy(name, s)
		if _, only := r.fileOf(at); at != 0 && only != "" {
			where := r.Source.LineFrom(line, at)
			how := "Define it"
			if imported != nil {
				how = "Import it"
			}
			how += " in " + r.nextFile("")
			if imported != nil {
				how += ": " + r.importLike(*imported, name)
			}
			const both = "but what is declared with 'platform' has the same type on both targets"
			if len(through) > 0 {
				err = errorAt(line, "the type '%s' stands for something with '%s', which is from %s, %s. %s", through[0], name, where, both, how)
			} else {
				err = errorAt(line, "the %s '%s' is from %s, %s. %s", kindName(s.Kind), name, where, both, how)
			}
			return
		}
		for _, t := range r.Types {
			if t.Sym == s && t.AliasType != nil {
				err = r.sameOnBoth(t.AliasType, line, append(slices.Clone(through), name))
			}
		}
	}
	ast.WalkType(syntax, check)
	return err
}

// broughtBy returns the line that gives the module a name for a type or trait, and the import if it is one. The
// line is 0 for what exists everywhere.
func (r *resolver) broughtBy(name string, s *symbol.Symbol) (line int, imported *ast.Import) {
	alias, _, isQualified := strings.Cut(name, ".")
	if !isQualified {
		from, ok := r.top.origins[s]
		if !ok || from.from == nil {
			return from.line, nil
		}
		line = from.line
	}
	for _, decl := range r.Source.Decls {
		if imp, ok := decl.(ast.Import); ok && (isQualified && imp.Alias == alias || !isQualified && imp.Line == line) {
			return imp.Line, &imp // the file for both targets comes first
		}
	}
	return line, nil
}

// importLike returns an import statement that brings in one name of another one.
func (r *resolver) importLike(imp ast.Import, name string) string {
	if imp.Alias != "" {
		return fmt.Sprintf("import %s as %s", imp.Module, imp.Alias)
	}
	return fmt.Sprintf("import %s (%s)", imp.Module, name)
}
