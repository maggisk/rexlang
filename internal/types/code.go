package types

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/symbol"
)

// Import is what a module can write to get a name for something.
type Import struct {
	Module string // as in an import statement
	// Alias is a name for the module that is still free. ByName says that the thing
	// can also be imported by its own name, which nothing else has.
	Alias  string
	ByName bool
	InTest bool // the import has to stand in the test, and not at the top
}

// Code is code that a message tells somebody to write. It only uses names that
// mean the right thing where it is going to stand. If the module has no name for
// something yet, Imports has what to import first.
type Code struct {
	in       Names
	modules  []string            // to import, in the order in which they came up
	names    map[string][]string // by module: what to import by name
	aliases  map[string]string   // by module
	given    map[string]string   // the module that each name is imported from
	inTest   bool
	nameless []*symbol.Symbol // what the module cannot have a name for
}

// Code starts a new piece of code for the module.
func (o Printer) Code() *Code {
	return &Code{in: o.In, names: map[string][]string{}, aliases: map[string]string{}, given: map[string]string{}}
}

// Name returns what to write for a type in a type, or for a trait or constructor.
func (c *Code) Name(s *symbol.Symbol) string {
	// int always means the built-in type
	lowercase := slices.Contains([]*symbol.Symbol{symbol.Int, symbol.Float, symbol.String, symbol.Bool}, s)
	if lowercase && c.in != nil && c.in.Meaning(s.Kind, s.Name) != s {
		return strings.ToLower(s.Name)
	}
	return c.FullName(s)
}

// FullName returns what to write for a type in Type:member, where int does not
// work.
func (c *Code) FullName(s *symbol.Symbol) string {
	if c.in == nil || c.in.Meaning(s.Kind, s.Name) == s {
		return s.Name
	}
	if name := c.in.Alias(s); name != "" {
		return name
	}
	taken := map[string]bool{}
	for _, alias := range c.aliases {
		taken[alias] = true
	}
	imp, ok := c.in.Import(s, taken)
	if !ok {
		if !slices.Contains(c.nameless, s) {
			c.nameless = append(c.nameless, s)
		}
		return s.Qualified()
	}
	c.inTest = imp.InTest
	if !slices.Contains(c.modules, imp.Module) {
		c.modules = append(c.modules, imp.Module)
	}
	if from := c.given[s.Name]; imp.ByName && (from == "" || from == imp.Module) {
		c.given[s.Name] = imp.Module
		if !slices.Contains(c.names[imp.Module], s.Name) {
			c.names[imp.Module] = append(c.names[imp.Module], s.Name)
		}
		return s.Name
	}
	if c.aliases[imp.Module] == "" {
		c.aliases[imp.Module] = imp.Alias
	}
	return c.aliases[imp.Module] + "." + s.Name
}

// Scheme returns a type as it stands in a signature.
func (c *Code) Scheme(s Scheme) string { return c.printer(s.Ty).scheme(s) }

// Type returns a type.
func (c *Code) Type(ty Type) string { return c.printer(ty).print(ty, 0) }

// Argument returns a type in parentheses, if it needs them next to another one.
func (c *Code) Argument(ty Type) string {
	if con, ok := Prune(ty).(TCon); ok && con.Sym == symbol.Fun {
		return "(" + c.Type(ty) + ")"
	}
	return c.printer(ty).print(ty, inType)
}

func (c *Code) printer(ty Type) *printer {
	p := newPrinter(c.in, ty)
	p.code = c
	return p
}

// Imports returns the imports that the code needs, after a text for the message
// such as "and import what it needs". It returns "" if it needs none.
func (c *Code) Imports(text string) string {
	if len(c.modules) == 0 {
		return ""
	}
	if c.inTest {
		text += ", at the start of the test"
	}
	text = "\n\n" + text + ":\n"
	for _, module := range c.modules {
		if names := c.names[module]; len(names) > 0 {
			text += fmt.Sprintf("\n    import %s (%s)", module, strings.Join(names, ", "))
		}
		if alias := c.aliases[module]; alias != "" {
			text += fmt.Sprintf("\n    import %s as %s", module, alias)
		}
	}
	return text
}

// Nameless returns what the code would need, but the module cannot name, because
// it is not exported or comes from a package that this one does not know. If
// there is anything, the code does not work.
func (c *Code) Nameless() []*symbol.Symbol { return c.nameless }
