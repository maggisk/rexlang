package lsp

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/compile"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/formatter"
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/stdlib"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/typechecker"
)

// file is what is known about an open file.
type file struct {
	path, uri, text string
	result          *compile.Result
	diagnostics     []diagnostic
	// The last version of the file in which all names at top level were known. While somebody writes, there is nearly
	// always a mistake, and what can stand at a place is needed just then.
	good *file
}

// after takes over what an older version of the file knows.
func (f *file) after(older *file) {
	if m := f.module(); m != nil && m.Known() {
		f.good = f
	} else if older != nil {
		f.good = older.good
	}
}

// module returns the module that the file belongs to, or nil if the names in it are not known.
func (f *file) module() *resolve.Module {
	if f.result == nil || f.result.Program == nil {
		return nil
	}
	for _, m := range f.result.Program.Modules {
		if m.Source.Entry {
			return m
		}
	}
	return nil
}

// typeOf returns the type of a value as code, or "".
func (f *file) typeOf(m *resolve.Module, s *symbol.Symbol) string {
	if f.result.Types == nil {
		return ""
	}
	return f.result.Types.TypeOf(m, s)
}

// placeIn translates a place of a module for the editor. The zero Span is the start of the module.
func placeIn(m *modules.Module, at diag.Span) (*modules.File, diagRange) {
	source, line := m.Locate(max(int(at.Line), 1))
	if at.Line == 0 {
		return source, diagRange{}
	}
	return source, rangeIn(lineOf(source, line), line, int(at.Col)-1, int(at.EndCol)-1)
}

func lineOf(f *modules.File, line int) string {
	if lines := strings.Split(f.Text, "\n"); line <= len(lines) {
		return lines[line-1]
	}
	return ""
}

// ---------------------------------------------------------------------------
// What stands at a place
// ---------------------------------------------------------------------------

// named is something that a file names: a symbol, a module or a field.
type named struct {
	at     diag.Span
	sym    *symbol.Symbol
	module *resolve.Module
	field  *typechecker.Field
}

// names returns everything that the module of a file names, also where it is declared.
func (f *file) names(m *resolve.Module) []named {
	var all []named
	for _, mention := range m.Mentions {
		all = append(all, named{at: mention.At, sym: mention.Sym, module: mention.Module})
	}
	for _, s := range declared(m) {
		all = append(all, named{at: declaredAt(m.Source, s), sym: s})
	}
	if f.result.Types != nil {
		for _, field := range f.result.Types.FieldsNamed(m) {
			all = append(all, named{at: field.At, field: &field})
		}
	}
	return all
}

// declared returns what a module declares besides definitions.
func declared(m *resolve.Module) []*symbol.Symbol {
	var all []*symbol.Symbol
	for _, t := range m.Types {
		all = append(all, t.Sym)
		for _, c := range t.Ctors {
			all = append(all, c.Sym)
		}
	}
	for _, t := range m.Traits {
		all = append(all, t.Sym)
		for _, method := range t.Methods {
			all = append(all, method.Sym)
		}
	}
	for _, e := range m.Externals {
		all = append(all, e.Sym)
	}
	return all
}

// at returns the smallest thing with a name at a place, or nil. The place directly behind a name counts too.
func (f *file) at(m *resolve.Module, pos diagPos) *named {
	line := int32(m.Source.LineOf(f.path, pos.Line+1))
	lines := strings.Split(f.text, "\n")
	if pos.Line >= len(lines) {
		return nil
	}
	col := int32(characters(lines[pos.Line], pos.Character) + 1)
	var best *named
	for _, behind := range []int32{0, 1} {
		for _, n := range f.names(m) {
			if n.at.Line == line && n.at.EndLine == line && n.at.Col <= col && col < n.at.EndCol+behind &&
				(best == nil || n.at.EndCol-n.at.Col < best.at.EndCol-best.at.Col) {
				best = &n
			}
		}
		if best != nil {
			break
		}
	}
	return best
}

// characters returns how many characters the first units of UTF-16 in a text are.
func characters(text string, units int) int {
	n := 0
	for _, r := range text {
		if units <= 0 {
			break
		}
		units -= max(utf16.RuneLen(r), 1)
		n++
	}
	return n
}

// declaredAt returns where the name of something stands in its declaration, in lines of its module.
func declaredAt(m *modules.Module, s *symbol.Symbol) diag.Span {
	if s.At.Line > 0 {
		return s.At
	}
	source, first := m.Locate(s.Line)
	lines := declaration(source, first)
	find := func(behindEq bool) diag.Span {
		for i, text := range lines {
			text, _, _ = strings.Cut(text, "--")
			from := 0
			if behindEq {
				before, _, ok := strings.Cut(text, "=")
				if !ok {
					continue
				}
				from, behindEq = len(before), false
			}
			if at := wordIn(text, s.Name, from); at >= 0 {
				line, col := int32(s.Line+i), int32(len([]rune(text[:at]))+1)
				return diag.Span{Line: line, Col: col, EndLine: line, EndCol: col + int32(len([]rune(s.Name)))}
			}
		}
		return diag.Span{}
	}
	if s.Kind == symbol.Constructor {
		if at := find(true); at.Line > 0 { // type Card = Card String
			return at
		}
	}
	return find(false)
}

// wordIn returns where a name stands in a text, from an index, or -1.
func wordIn(text, name string, from int) int {
	part := func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	for {
		i := strings.Index(text[from:], name)
		if i < 0 {
			return -1
		}
		start, end := from+i, from+i+len(name)
		before, after := []rune(text[:start]), []rune(text[end:])
		if (len(before) == 0 || !part(before[len(before)-1])) && (len(after) == 0 || !part(after[0])) {
			return start
		}
		from = end
	}
}

// declaration returns the lines of what starts at a line: up to the next one that starts in the first column.
func declaration(f *modules.File, line int) []string {
	lines := strings.Split(f.Text, "\n")[line-1:]
	end := 1
	for i, text := range lines[1:] {
		if text = strings.TrimRight(text, " \t\r"); text == "" {
			continue
		}
		if first := text[0]; first != ' ' && first != '\t' && first != '}' && first != ')' && first != ']' {
			break
		}
		end = i + 2
	}
	return lines[:end]
}

// ---------------------------------------------------------------------------
// Types and comments
// ---------------------------------------------------------------------------

func (s *server) hover(f *file, pos diagPos) any {
	m := f.module()
	if m == nil {
		return nil
	}
	n := f.at(m, pos)
	if n == nil {
		return nil
	}
	_, where := placeIn(m.Source, n.at)
	code, comment := f.describe(m, n)
	if code == "" {
		return nil
	}
	return map[string]any{
		"contents": map[string]any{"kind": "markdown", "value": strings.TrimRight("```rex\n"+code+"\n```\n"+comment, "\n")},
		"range":    where,
	}
}

// describe returns the type or the declaration of something, and what the comment above it says.
func (f *file) describe(m *resolve.Module, n *named) (code, comment string) {
	switch {
	case n.field != nil:
		return n.field.Name + " : " + n.field.Type, ""
	case n.module != nil:
		return "import " + n.module.ID.String(), ""
	}
	from := f.moduleOf(m, n.sym)
	if n.sym.Kind == symbol.Type || n.sym.Kind == symbol.Trait {
		if from == nil {
			return "type " + n.sym.Name, ""
		}
		code = strings.Join(declarationOf(from, n.sym, from != m), "\n")
	} else if ty := f.typeOf(m, n.sym); ty != "" {
		source, line := m.Source.Locate(int(n.at.Line))
		written := []rune(lineOf(source, line))
		code = string(written[n.at.Col-1:n.at.EndCol-1]) + " : " + ty
	}
	if from == nil || n.sym.Kind == symbol.Local {
		return code, ""
	}
	comment = commentAbove(from.Source, n.sym)
	if from != m {
		comment = strings.TrimLeft(comment+"\n\nFrom `"+from.ID.String()+"`", "\n")
	}
	return code, comment
}

// moduleOf returns the module that declares something, or nil if it is built in.
func (f *file) moduleOf(m *resolve.Module, s *symbol.Symbol) *resolve.Module {
	if s.Kind == symbol.Local {
		return m
	}
	for _, other := range f.result.Program.Modules {
		if other.ID == s.Module {
			return other
		}
	}
	return nil
}

// declarationOf returns the lines that declare a type or a trait. The constructors of an opaque one are nobody else's
// business.
func declarationOf(m *resolve.Module, s *symbol.Symbol, elsewhere bool) []string {
	source, line := m.Source.Locate(s.Line)
	lines := slices.Clone(declaration(source, line))
	lines[0] = strings.TrimPrefix(lines[0], "export ")
	if head, _, ok := strings.Cut(lines[0], "="); strings.HasPrefix(head, "opaque ") && elsewhere {
		if ok {
			return []string{strings.TrimSpace(head)}
		}
		return lines[:1]
	}
	const most = 20
	if len(lines) > most {
		lines = append(lines[:most:most], "    ...")
	}
	return lines
}

var isExport = regexp.MustCompile(`^export\s*$`)

// commentAbove returns the comment that stands above the declaration of something, with its signature in between.
func commentAbove(m *modules.Module, s *symbol.Symbol) string {
	line := s.Line
	if s.At.Line > 0 {
		line = int(s.At.Line)
	}
	source, line := m.Locate(line)
	lines := strings.Split(source.Text, "\n")[:line-1]
	above := func() string {
		if len(lines) == 0 {
			return ""
		}
		return strings.TrimRight(lines[len(lines)-1], " \t\r")
	}
	if s.Kind == symbol.Value {
		// The signature can have several lines
		for i := len(lines) - 1; i >= 0; i-- {
			if strings.HasPrefix(lines[i], s.Name+" :") {
				lines = lines[:i]
				break
			}
			if !strings.HasPrefix(lines[i], " ") {
				break
			}
		}
	}
	if isExport.MatchString(above()) {
		lines = lines[:len(lines)-1]
	}
	var comment []string
	for {
		text, ok := strings.CutPrefix(strings.TrimSpace(above()), "--")
		if !ok || strings.HasPrefix(text, " #") || strings.HasPrefix(text, "--") { // a heading or a line across the file
			break
		}
		comment = append(comment, strings.TrimPrefix(strings.TrimPrefix(text, " "), "| "))
		lines = lines[:len(lines)-1]
	}
	slices.Reverse(comment)
	return strings.Trim(strings.Join(comment, "\n"), "\n")
}

// ---------------------------------------------------------------------------
// Definitions and other places with the same name
// ---------------------------------------------------------------------------

func (s *server) definition(f *file, pos diagPos) any {
	m := f.module()
	if m == nil {
		return nil
	}
	n := f.at(m, pos)
	if n == nil {
		return nil
	}
	of, at := n.module, diag.Span{}
	if n.field != nil {
		if of = f.moduleOf(m, n.field.Of); of == nil {
			return nil
		}
		at = fieldAt(of, n.field)
	} else if n.sym != nil {
		if of = f.moduleOf(m, n.sym); of == nil {
			return nil
		}
		at = declaredAt(of.Source, n.sym)
	}
	source, where := placeIn(of.Source, at)
	path := source.Path
	if path == "" {
		if path = s.libraryFile(source.Name); path == "" {
			return nil
		}
	}
	return map[string]any{"uri": uriOf(path), "range": where}
}

// fieldAt returns where a type declares a field.
func fieldAt(m *resolve.Module, field *typechecker.Field) diag.Span {
	for _, t := range m.Types {
		if t.Sym != field.Of {
			continue
		}
		for _, f := range t.RecordFields {
			if f.Name == field.Name {
				return f.At
			}
		}
	}
	return diag.Span{}
}

// libraryFile returns a file with the source of a module of the standard library, which is a part of this program. All
// of them are written at once, because an editor that opens one checks it, and that needs the others. It returns "" if
// that does not work.
func (s *server) libraryFile(name string) string {
	if s.cache == "" {
		return ""
	}
	base, target := modules.SplitTarget(strings.TrimPrefix(name, symbol.StdPackage+":") + ".rex")
	rel := strings.ReplaceAll(strings.TrimSuffix(base, ".rex"), ".", "/")
	if target != "" {
		rel += "." + target
	}
	hash := sha256.New()
	for _, path := range stdlib.Files() {
		text, _ := stdlib.ReadFile(path)
		fmt.Fprintf(hash, "%s %d\n%s", path, len(text), text)
	}
	version := filepath.Join(s.cache, fmt.Sprintf("%x", hash.Sum(nil)[:8]))
	dir := filepath.Join(version, "stdlib", "rexfiles")
	found := filepath.Join(dir, filepath.FromSlash(rel)+".rex")
	if _, err := os.Stat(found); err == nil {
		return found
	}
	for _, path := range stdlib.Files() {
		text, _ := stdlib.ReadFile(path)
		to := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(to), 0755); err != nil {
			return ""
		}
		// Nobody should think that a change here does something
		if err := os.WriteFile(to, []byte(text), 0444); err != nil && !os.IsPermission(err) {
			return ""
		}
	}
	return found
}

// same reports whether two places name the same thing.
func (n *named) same(other named) bool {
	if n.field != nil && other.field != nil {
		return n.field.Of == other.field.Of && n.field.Name == other.field.Name
	}
	return n.field == nil && other.field == nil && n.sym == other.sym && n.module == other.module
}

func (s *server) highlight(f *file, pos diagPos) any {
	m := f.module()
	if m == nil {
		return nil
	}
	n := f.at(m, pos)
	if n == nil {
		return nil
	}
	var places []diag.Span
	for _, other := range f.names(m) {
		if n.same(other) && !slices.Contains(places, other.at) {
			places = append(places, other.at)
		}
	}
	slices.SortFunc(places, func(a, b diag.Span) int { return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Col, b.Col)) })
	found := []map[string]any{}
	for _, at := range places {
		if source, where := placeIn(m.Source, at); source.Path == f.path {
			found = append(found, map[string]any{"range": where})
		}
	}
	return found
}

// ---------------------------------------------------------------------------
// Outline
// ---------------------------------------------------------------------------

// Kinds of things in an outline, with the numbers of the protocol.
const (
	aClass       = 5
	aMethod      = 6
	anEnum       = 10
	anInterface  = 11
	aFunction    = 12
	aConstant    = 14
	anEnumMember = 22
	aStruct      = 23
)

type outlineItem struct {
	Name           string        `json:"name"`
	Kind           int           `json:"kind"`
	Range          diagRange     `json:"range"`
	SelectionRange diagRange     `json:"selectionRange"`
	Children       []outlineItem `json:"children,omitempty"`
}

// outline returns what the file declares.
func (s *server) outline(f *file, _ diagPos) any {
	if f = f.good; f == nil {
		return []outlineItem{}
	}
	m := f.module()
	items := []outlineItem{}
	add := func(to *[]outlineItem, name string, kind int, at diag.Span, first int, children ...outlineItem) {
		source, where := placeIn(m.Source, at)
		if source.Path != f.path {
			return
		}
		_, start := m.Source.Locate(first)
		lines := declaration(source, start)
		last := lines[len(lines)-1]
		*to = append(*to, outlineItem{name, kind, diagRange{diagPos{start - 1, 0}, diagPos{start + len(lines) - 2, units(last, len([]rune(last)))}}, where, children})
	}
	// one adds something inside of something else, which takes one line
	one := func(to *[]outlineItem, kind int, sym *symbol.Symbol) {
		at := declaredAt(m.Source, sym)
		if source, where := placeIn(m.Source, at); source.Path == f.path {
			*to = append(*to, outlineItem{sym.Name, kind, where, where, nil})
		}
	}
	for _, t := range m.Types {
		kind := anEnum
		switch {
		case t.RecordFields != nil:
			kind = aStruct
		case t.AliasType != nil || t.External:
			kind = aClass
		}
		var ctors []outlineItem
		for _, c := range t.Ctors {
			one(&ctors, anEnumMember, c.Sym)
		}
		add(&items, t.Name, kind, declaredAt(m.Source, t.Sym), t.Line, ctors...)
	}
	for _, t := range m.Traits {
		var methods []outlineItem
		for _, method := range t.Methods {
			one(&methods, aMethod, method.Sym)
		}
		add(&items, t.Name, anInterface, declaredAt(m.Source, t.Sym), t.Line, methods...)
	}
	for _, e := range m.Externals {
		add(&items, e.Name, aFunction, declaredAt(m.Source, e.Sym), e.Line)
	}
	// lineAt is the place of something without a name: all of its first line
	lineAt := func(line int) (string, diag.Span) {
		source, n := m.Source.Locate(line)
		text := strings.TrimRight(lineOf(source, n), " \t\r")
		return text, diag.Span{Line: int32(line), Col: 1, EndLine: int32(line), EndCol: int32(len([]rune(text)) + 1)}
	}
	for _, impl := range m.Impls {
		text, at := lineAt(impl.Line)
		add(&items, strings.TrimSpace(strings.TrimSuffix(text, "where")), aClass, at, impl.Line)
	}
	for _, d := range m.Definitions {
		if d.Sym.Name == "_" || strings.HasPrefix(d.Sym.Name, ast.PatternPrefix) {
			continue
		}
		kind := aConstant
		if _, ok := d.Body.(ast.Fun); ok {
			kind = aFunction
		}
		add(&items, d.Sym.Name, kind, d.Sym.At, d.Line)
	}
	for _, t := range m.Tests {
		_, at := lineAt(t.Line)
		add(&items, fmt.Sprintf("test %q", t.Name), aFunction, at, t.Line)
	}
	slices.SortStableFunc(items, func(a, b outlineItem) int { return a.Range.Start.Line - b.Range.Start.Line })
	return items
}

// ---------------------------------------------------------------------------
// Formatting
// ---------------------------------------------------------------------------

func (s *server) format(f *file, _ diagPos) any {
	type edit struct {
		Range   diagRange `json:"range"`
		NewText string    `json:"newText"`
	}
	formatted, err := formatter.Format(f.text)
	if err != nil || formatted == f.text {
		return []edit{}
	}
	lines := strings.Split(f.text, "\n")
	last := lines[len(lines)-1]
	return []edit{{diagRange{End: diagPos{len(lines) - 1, units(last, len([]rune(last)))}}, formatted}}
}

// ---------------------------------------------------------------------------
// Completion
// ---------------------------------------------------------------------------

type completionItem struct {
	Label  string `json:"label"`
	Kind   int    `json:"kind"`
	Detail string `json:"detail"`
}

// Kinds of names that can stand somewhere, with the numbers of the protocol.
const (
	itemFunction    = 3
	itemConstructor = 4
	itemField       = 5
	itemVariable    = 6
	itemClass       = 7
	itemInterface   = 8
	itemModule      = 9
)

var pathBefore = regexp.MustCompile(`[\pL_][\pL\pN_]*(\.[\pL\pN_]*)*$`)

// complete returns what can stand at a place: names, or what comes after "L." or "model.user.". The editor finds out
// which of them fit to what is there already.
func (s *server) complete(f *file, pos diagPos) any {
	items := []completionItem{}
	lines := strings.Split(f.text, "\n")
	good := f.good
	if good == nil || pos.Line >= len(lines) {
		return items
	}
	m := good.module()
	before := string([]rune(lines[pos.Line])[:characters(lines[pos.Line], pos.Character)])
	path := strings.Split(pathBefore.FindString(before), ".")
	add := func(name string, sym *symbol.Symbol) {
		if name == "" || strings.HasPrefix(name, ast.PatternPrefix) || slices.ContainsFunc(items, func(i completionItem) bool { return i.Label == name }) {
			return
		}
		kind, detail := itemFunction, good.typeOf(m, sym)
		switch sym.Kind {
		case symbol.Local:
			kind = itemVariable
		case symbol.Constructor:
			kind = itemConstructor
		case symbol.Type, symbol.Trait:
			if kind = itemClass; sym.Kind == symbol.Trait {
				kind = itemInterface
			}
			detail = good.summary(m, sym)
		}
		items = append(items, completionItem{name, kind, detail})
	}

	// The innermost names count, and those are the last ones
	locals := good.localNames(m, m.Source.LineOf(f.path, pos.Line+1))
	slices.Reverse(locals)
	if len(path) == 1 {
		for _, sym := range locals {
			add(sym.Name, sym)
		}
		for _, n := range m.Visible() {
			add(n.Name, n.Sym)
		}
		for name, of := range m.Aliases() {
			items = append(items, completionItem{name, itemModule, of.ID.String()})
		}
		slices.SortFunc(items, func(a, b completionItem) int { return strings.Compare(a.Label, b.Label) })
		return items
	}
	if of := m.Aliases()[path[0]]; of != nil && len(path) == 2 {
		for _, n := range of.Exported() {
			add(n.Name, n.Sym)
		}
		return items
	}
	for _, n := range m.Visible() {
		if n.Sym.Kind != symbol.Type && n.Sym.Kind != symbol.Trait {
			locals = append(locals, n.Sym)
		}
	}
	i := slices.IndexFunc(locals, func(s *symbol.Symbol) bool { return s.Name == path[0] })
	if i < 0 || good.result.Types == nil {
		return items
	}
	for _, field := range good.result.Types.FieldsOf(m, locals[i], path[1:len(path)-1]) {
		items = append(items, completionItem{field.Name, itemField, field.Type})
	}
	return items
}

// localNames returns the names inside of the declaration that a line of the module belongs to.
func (f *file) localNames(m *resolve.Module, line int) []*symbol.Symbol {
	source, n := m.Source.Locate(line)
	lines := strings.Split(source.Text, "\n")
	start := min(n, len(lines))
	for start > 1 && (lines[start-1] == "" || strings.ContainsAny(lines[start-1][:1], " \t\r})]")) {
		start--
	}
	first := line - n + start
	last := max(first+len(declaration(source, start))-1, line)
	var names []*symbol.Symbol
	for _, mention := range m.Mentions {
		if s := mention.Sym; s != nil && s.Kind == symbol.Local && s.At == mention.At && first <= int(s.At.Line) && int(s.At.Line) <= last {
			names = append(names, s)
		}
	}
	return names
}

// summary returns what a type consists of, in one line.
func (f *file) summary(m *resolve.Module, s *symbol.Symbol) string {
	from := f.moduleOf(m, s)
	if from == nil || s.Kind == symbol.Trait {
		return ""
	}
	_, right, _ := strings.Cut(strings.Join(declarationOf(from, s, from != m), " "), "=")
	text := []rune(strings.Join(strings.Fields(right), " "))
	const most = 60
	if len(text) > most {
		return string(text[:most]) + "…"
	}
	return string(text)
}
