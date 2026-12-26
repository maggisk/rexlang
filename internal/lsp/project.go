package lsp

import (
	"cmp"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/maggisk/rexlang/internal/compile"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/lexer"
	"github.com/maggisk/rexlang/internal/manifest"
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/symbol"
)

// This file is about what needs all files of a project: every use of a name, and another name for something.
//
// A project is checked for each target, as rex check does. A place in the source is the same in both programs, and that
// is what connects them: if two programs, or two things in one of them, share a place, then they need the same name
// there. That is so for the two definitions of something that is declared with platform, and for a type and a trait
// that one word imports.

// place is where a name stands in a file.
type place struct {
	path      string
	line, col int32 // from 1
	name      string
}

func (p place) compare(q place) int {
	return cmp.Or(strings.Compare(p.path, q.path), cmp.Compare(p.line, q.line), cmp.Compare(p.col, q.col), cmp.Compare(len(p.name), len(q.name)))
}

// project has the names in all files of a project.
type project struct {
	texts    map[string][]string // the lines of each file
	problems []*diag.Diagnostic  // errors, so that some names can be missing
	declares map[place]bool      // the places that are the declaration of something
	leader   map[place]place     // what a place means: those with the same leader mean the same
}

// thing returns what something with a name is, in a form that can be compared. A type and its constructor of the same
// name are one thing. So is what another package has, in all programs.
func (n *named) thing() any {
	type elsewhere struct {
		pkg, module, name string
		kind              symbol.Kind
	}
	type field struct {
		of   any
		name string
	}
	switch {
	case n.field != nil:
		return field{(&named{sym: n.field.Of}).thing(), n.field.Name}
	case n.module != nil:
		return elsewhere{pkg: n.module.ID.Package, module: n.module.ID.Path}
	}
	s := n.sym
	if s.Kind == symbol.Constructor && s.Owner != nil && s.Owner.Name == s.Name {
		s = s.Owner
	}
	if s.Module != nil && !s.Module.Own {
		return elsewhere{s.Module.Package, s.Module.Path, s.Name, s.Kind}
	}
	return s
}

// nameOnly returns the place of the name itself, which can have a module in front of it, and what it is called.
func (n *named) nameOnly() (diag.Span, string) {
	at, name := n.at, ""
	switch {
	case n.field != nil:
		name = n.field.Name
	case n.sym != nil:
		name = n.sym.Name
	default:
		return at, "" // a module
	}
	at.Col = max(at.EndCol-int32(utf8.RuneCountInString(name)), 1)
	return at, name
}

// check adds what a file and the others of its project name in the program for a target.
func (p *project) check(entries []string, target string, contents map[string]string) {
	options := compile.Options{Target: target, For: compile.Editing, Contents: contents}
	r, err := compile.CheckAll(options, entries)
	if err != nil && (r.Program == nil || isOnlyElsewhere(err)) {
		// Some files need what only the other target has, or have a mistake that hides all others
		var good []string
		for _, entry := range entries {
			_, wrong := compile.CheckAll(options, []string{entry})
			if wrong == nil || r.Program != nil && !isOnlyElsewhere(wrong) {
				good = append(good, entry)
			} else if !isOnlyElsewhere(wrong) {
				p.report(wrong)
			}
		}
		if len(good) == 0 {
			return
		}
		r, err = compile.CheckAll(options, good)
	}
	if err != nil {
		p.report(err)
	}
	if r.Program == nil {
		return
	}
	first := map[any]place{} // a place of each thing in this program
	for _, m := range r.Program.Entries {
		for _, f := range m.Source.Files {
			p.texts[f.Path] = strings.Split(f.Text, "\n")
		}
		for _, n := range namesIn(r, m) {
			at, name := n.nameOnly()
			file, line := m.Source.Locate(int(at.Line))
			if at.Line == 0 || at.Line != at.EndLine || line > len(p.texts[file.Path]) {
				continue
			}
			text := []rune(p.texts[file.Path][line-1])
			if int(at.EndCol)-1 > len(text) {
				continue
			}
			here := place{file.Path, int32(line), at.Col, string(text[at.Col-1 : at.EndCol-1])}
			if name != "" && here.name != name {
				continue // such as int, which is another name for Int
			}
			if n.sym != nil && n.sym.At == at || n.field != nil && fieldAt(m, n.field) == at {
				p.declares[here] = true
			}
			thing := n.thing()
			if _, seen := first[thing]; !seen {
				first[thing] = here
			}
			p.join(here, first[thing])
		}
	}
}

// isOnlyElsewhere reports whether all that is wrong is that the other target has something and this one does not.
func isOnlyElsewhere(err error) bool {
	return !slices.ContainsFunc(diag.All(err), func(d *diag.Diagnostic) bool { return !d.NotHere })
}

func (p *project) report(err error) {
	for _, d := range diag.All(err) {
		if !d.NotHere {
			p.problems = append(p.problems, d)
		}
	}
}

// leaderOf returns the place that stands for all that mean the same: the first of them.
func (p *project) leaderOf(at place) place {
	for {
		up, ok := p.leader[at]
		if !ok || up == at {
			return at
		}
		at = up
	}
}

// join notes that two places mean the same.
func (p *project) join(a, b place) {
	a, b = p.leaderOf(a), p.leaderOf(b)
	if b.compare(a) < 0 {
		a, b = b, a
	}
	p.leader[a], p.leader[b] = a, a
}

// all returns the places that mean the same as one of them, in order.
func (p *project) all(at place) []place {
	var places []place
	for other := range p.leader {
		if p.leaderOf(other) == p.leaderOf(at) {
			places = append(places, other)
		}
	}
	slices.SortFunc(places, place.compare)
	return places
}

// rangeOf returns a place for the editor.
func (p *project) rangeOf(at place) diagRange {
	from := int(at.col) - 1
	return rangeIn(p.texts[at.path][at.line-1], int(at.line), from, from+utf8.RuneCountInString(at.name))
}

// projectOf checks all files of the project that a file belongs to. A file outside of src is alone.
func projectOf(path string, contents map[string]string) *project {
	p := &project{texts: map[string][]string{}, declares: map[place]bool{}, leader: map[place]place{}}
	_, only := modules.SplitTarget(path)
	dir := manifest.FindProjectRoot(filepath.Dir(path))
	targets := modules.Targets
	inProject := dir != "" && strings.HasPrefix(path, filepath.Join(dir, "src")+string(filepath.Separator))
	if m, err := manifest.Read(dir); inProject && err == nil {
		targets = m.Package.Targets
	}
	for _, target := range modules.Targets {
		if target != only && !slices.Contains(targets, target) {
			continue
		}
		entries := []string{path}
		if inProject {
			var err error
			if entries, err = modules.ModulesOf(dir, target); err != nil {
				continue // nothing is for this target
			}
		} else if only != "" && target != only {
			continue
		}
		p.check(entries, target, contents)
	}
	return p
}

// contents returns the text of all open files by path.
func (s *server) contents() map[string]string {
	contents := map[string]string{}
	for uri, text := range s.docs {
		if path, ok := pathOf(uri); ok {
			contents[path] = text
		}
	}
	return contents
}

// place returns the place of something that a file names.
func (f *file) place(n *named) place {
	at, _ := n.nameOnly()
	source, line := f.module().Source.Locate(int(at.Line))
	text := []rune(lineOf(source, line))
	return place{f.path, int32(line), at.Col, string(text[at.Col-1 : at.EndCol-1])}
}

// ---------------------------------------------------------------------------
// All uses
// ---------------------------------------------------------------------------

func (s *server) references(f *file, pos diagPos, withDeclaration bool) any {
	type location struct {
		URI   string    `json:"uri"`
		Range diagRange `json:"range"`
	}
	found := []location{}
	m := f.module()
	if m == nil {
		return found
	}
	n := f.at(m, pos)
	if n == nil {
		return found
	}
	p := projectOf(f.path, s.contents())
	for _, at := range p.all(f.place(n)) {
		if withDeclaration || !p.declares[at] {
			found = append(found, location{uriOf(at.path), p.rangeOf(at)})
		}
	}
	return found
}

// ---------------------------------------------------------------------------
// Another name
// ---------------------------------------------------------------------------

// refusal is why a request cannot be answered, in words for the user.
type refusal string

func refuse(format string, args ...any) refusal { return refusal(fmt.Sprintf(format, args...)) }

// renamable returns what stands at a place if it can get another name, or else why it cannot.
func (f *file) renamable(pos diagPos) (*named, refusal) {
	m := f.module()
	if m == nil {
		return nil, refuse("this file has a mistake, so rex does not know what its names mean. Correct that first")
	}
	n := f.at(m, pos)
	if n == nil {
		return nil, refuse("there is no name here that can be changed")
	}
	if n.module != nil {
		return nil, refuse("a module is called like its file. Rename the file, and then change the imports")
	}
	s, name := n.sym, ""
	if n.field != nil {
		s, name = n.field.Of, n.field.Name
	} else {
		name = s.Name
	}
	switch {
	case s.Kind == symbol.Local:
	case s.Module == nil:
		return nil, refuse("'%s' is a part of the language, so it keeps its name", name)
	case !s.Module.Own:
		return nil, refuse("'%s' belongs to %s, which is not in this project", name, s.Module)
	case s.Kind == symbol.External:
		return nil, refuse("'%s' is an external, so its name is also in a file in Go or JavaScript. Change it by hand in all of them", name)
	case s.Kind == symbol.Value && name == "main":
		return nil, refuse("a program starts with 'main', so it keeps its name")
	}
	return n, ""
}

func (s *server) prepareRename(f *file, pos diagPos) any {
	n, no := f.renamable(pos)
	if no != "" {
		return no
	}
	at, name := n.nameOnly()
	_, where := placeIn(f.module().Source, at)
	return map[string]any{"range": where, "placeholder": name}
}

type textEdit struct {
	Range   diagRange `json:"range"`
	NewText string    `json:"newText"`
}

// rename gives something another name in all files of the project. Then it checks the result: there must be no mistake
// in it, and every other name must mean what it did before. So nothing has to know here how names can hide each other.
func (s *server) rename(f *file, pos diagPos, name string, out io.Writer) any {
	n, no := f.renamable(pos)
	if no != "" {
		return no
	}
	at := f.place(n)
	if no := fits(name, at.name); no != "" {
		return no
	}
	if name == at.name {
		return map[string]any{"changes": map[string]any{}}
	}
	contents := s.contents()
	before := projectOf(f.path, contents)
	if len(before.problems) > 0 {
		return refuse("all uses are only known in a project without mistakes. Correct this first: %s", inWords(before.problems[0]))
	}
	places := before.all(at)
	if !slices.Contains(places, at) {
		return refuse("rex.toml says that the project is not for the target of this file")
	}
	edits := map[string][]textEdit{}
	for path, lines := range changed(before, places, name) {
		contents[path] = lines
	}
	for _, p := range places {
		edits[uriOf(p.path)] = append(edits[uriOf(p.path)], textEdit{before.rangeOf(p), name})
	}
	after := projectOf(f.path, contents)
	if len(after.problems) > 0 {
		return refuse("'%s' does not work as the name. %s", name, inWords(after.problems[0]))
	}
	if wrong, ok := differs(before, after, places, name); ok {
		return refuse("'%s' does not work as the name. %s, line %d: '%s' would mean something else there", name, display(wrong.path), wrong.line, wrong.name)
	}
	if n.field != nil || n.sym.Kind == symbol.Type || n.sym.Kind == symbol.Constructor {
		if files := companionsWith(f.path, at.name); len(files) > 0 {
			writeMessage(out, map[string]any{"jsonrpc": "2.0", "method": "window/showMessage", "params": map[string]any{
				"type":    2, // a warning
				"message": fmt.Sprintf("The name %s is also in %s. If that means the same, change it there too.", at.name, strings.Join(files, " and ")),
			}})
		}
	}
	return map[string]any{"changes": edits}
}

// fits returns what is wrong with a new name, or "".
func fits(name, old string) refusal {
	tokens, err := lexer.Tokenize(name)
	if err != nil || len(tokens) == 0 || tokens[0].Kind != lexer.TokIdent || tokens[0].Value != name || name == "_" {
		return refuse("'%s' is not a name", name)
	}
	first := func(name string) string {
		if r, _ := utf8.DecodeRuneInString(name); unicode.IsUpper(r) {
			return "an uppercase"
		}
		return "a lowercase"
	}
	if first(name) != first(old) {
		return refuse("'%s' starts with %s letter, and '%s' does not. That letter says what kind of name it is", name, first(name), old)
	}
	return ""
}

func inWords(d *diag.Diagnostic) string {
	return fmt.Sprintf("%s, line %d: %s", display(cmp.Or(d.Path, d.File)), d.Line, d.Msg)
}

// display returns a path for a message, from the project on.
func display(path string) string {
	if dir := manifest.FindProjectRoot(filepath.Dir(path)); dir != "" {
		if rel, err := filepath.Rel(dir, path); err == nil {
			return filepath.ToSlash(rel)
		}
	}
	return path
}

// changed returns the new text of the files in which some places, which are in order, get another name.
func changed(p *project, places []place, name string) map[string]string {
	lines := map[string][]string{}
	for _, at := range slices.Backward(places) {
		if lines[at.path] == nil {
			lines[at.path] = slices.Clone(p.texts[at.path])
		}
		line := []rune(lines[at.path][at.line-1])
		end := int(at.col) - 1 + utf8.RuneCountInString(at.name)
		lines[at.path][at.line-1] = string(line[:at.col-1]) + name + string(line[end:])
	}
	texts := map[string]string{}
	for path, l := range lines {
		texts[path] = strings.Join(l, "\n")
	}
	return texts
}

// differs compares what all names mean before and after some places got another name, and returns the first place where
// that is not the same.
func differs(before, after *project, renamed []place, name string) (place, bool) {
	longer := int32(utf8.RuneCountInString(name) - utf8.RuneCountInString(renamed[0].name))
	inLine := map[place]([]place){} // the renamed places of a line, by its start
	for _, at := range renamed {
		start := place{path: at.path, line: at.line}
		inLine[start] = append(inLine[start], at)
	}
	moved := func(at place) place {
		to := at
		for _, r := range inLine[place{path: at.path, line: at.line}] {
			if r.col < at.col {
				to.col += longer
			} else if r == at {
				to.name = name
			}
		}
		return to
	}
	expected := map[place]place{}
	for at := range before.leader {
		expected[moved(at)] = moved(before.leaderOf(at))
	}
	places := slices.Collect(maps.Keys(expected))
	for at := range after.leader {
		if _, ok := expected[at]; !ok {
			places = append(places, at)
		}
	}
	slices.SortFunc(places, place.compare)
	for _, at := range places {
		if _, ok := after.leader[at]; !ok || after.leaderOf(at) != expected[at] {
			return at, true
		}
	}
	return place{}, false
}

// companionsWith returns the files in Go and JavaScript of a project that somebody wrote and that have a word in them.
func companionsWith(path, word string) []string {
	dir := manifest.FindProjectRoot(filepath.Dir(path))
	if dir == "" {
		return nil
	}
	isPart := func(r rune) bool { return r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	var found []string
	filepath.WalkDir(filepath.Join(dir, "src"), func(path string, d fs.DirEntry, err error) error {
		name := filepath.Base(path)
		ending := filepath.Ext(name)
		if err != nil || d.IsDir() || ending != ".go" && ending != ".mjs" {
			return nil
		}
		if strings.HasSuffix(name, ".types"+ending) || name == "rex_prelude.mjs" || name == "rex_runtime.go" {
			return nil // rex check writes these
		}
		data, err := os.ReadFile(path)
		if err == nil && slices.Contains(strings.FieldsFunc(string(data), func(r rune) bool { return !isPart(r) }), word) {
			found = append(found, display(path))
		}
		return nil
	})
	return found
}
