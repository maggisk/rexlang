package codegen

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Companion files are written by hand, so words such as import can also be in a
// comment or in a text. What follows finds them where they are code. It knows just
// enough of JavaScript for that.

// jsKind says what a byte of a JavaScript file belongs to.
type jsKind uint8

const (
	jsNoCode  jsKind = iota // a comment
	jsLiteral               // a string, a regular expression or the text of a template
	jsOpen                  // the ${ of a template
	jsClose                 // the } for it
	jsCodeByte
)

// jsBracket is a bracket that is open.
type jsBracket struct {
	end byte // what closes it
	// isTemplate says that it is the { of a ${
	isTemplate bool
	// beforeRegexp says that a regular expression can follow its ), as in if (a) /b/.test(c). After any other ) a / is a division
	beforeRegexp bool
}

// jsKinds returns the kind of each byte, and whether it is sure of them. It is not if the file is no correct JavaScript, or if only a parser could
// tell. Then everything from some place on can be wrong.
func jsKinds(source string) (kinds []jsKind, isSure bool) {
	kinds, isSure = make([]jsKind, len(source)), true
	mark := func(from, to int, kind jsKind) int {
		to = min(to, len(source))
		for i := from; i < to; i++ {
			kinds[i] = kind
		}
		return to
	}
	inTemplate := false
	var open []jsBracket
	word := ""   // the last word or sign, which tells a division from a regular expression
	before := "" // the one before it
	follows := func(next string) { before, word = word, next }
	for i := 0; i < len(source); {
		c, rest := source[i], source[i:]
		if inTemplate {
			switch {
			case c == '\\':
				i = mark(i, i+2, jsLiteral)
			case c == '`':
				inTemplate = false
				follows("`")
				i = mark(i, i+1, jsLiteral)
			case strings.HasPrefix(rest, "${"):
				inTemplate = false
				follows("{")
				open = append(open, jsBracket{end: '}', isTemplate: true})
				i = mark(i, i+2, jsOpen)
			default:
				i = mark(i, i+1, jsLiteral)
			}
			continue
		}
		if size, _ := jsSpace(source, i); size > 0 {
			i = mark(i, i+size, jsCodeByte)
			continue
		}
		if end := endOfJSWord(source, i); end > i {
			follows(source[i:end])
			i = mark(i, end, jsCodeByte)
			continue
		}
		switch {
		case strings.HasPrefix(rest, "//"):
			for endsLine := false; i < len(source) && !endsLine; {
				var size int
				size, endsLine = jsSpace(source, i)
				i += max(size, 1)
			}
			continue
		case strings.HasPrefix(rest, "/*"):
			n := strings.Index(source[i+2:], "*/")
			if n < 0 {
				return kinds, false
			}
			i += n + 4
			continue
		case c == '"' || c == '\'':
			end, isClosed := endOfJSString(source, i)
			isSure = isSure && isClosed
			i = mark(i, end, jsLiteral)
			follows("\"")
			continue
		case c == '/' && startsJSRegexp(word, before):
			end := endOfJSRegexp(source, i)
			if word == "}" || end == 0 { // after a block it is a regular expression, and after an object a division
				isSure = false
			}
			if end > 0 {
				i = mark(i, end, jsLiteral)
				follows("\"")
				continue
			}
		case c == '`':
			inTemplate = true
			i = mark(i, i+1, jsLiteral)
			continue
		case c == '(':
			isStatement := before != "." && slices.Contains([]string{"if", "while", "for", "with"}, word) || before == "for" && word == "await"
			open = append(open, jsBracket{end: ')', beforeRegexp: isStatement})
		case c == '[':
			open = append(open, jsBracket{end: ']'})
		case c == '{':
			open = append(open, jsBracket{end: '}'})
		case c == ')' || c == ']' || c == '}':
			if len(open) == 0 || open[len(open)-1].end != c {
				isSure = false
				break
			}
			closed := open[len(open)-1]
			open = open[:len(open)-1]
			if closed.isTemplate {
				inTemplate = true
				i = mark(i, i+1, jsClose)
				continue
			}
			if closed.beforeRegexp {
				follows(")")
				follows(";") // a statement starts here
				i = mark(i, i+1, jsCodeByte)
				continue
			}
		}
		if (c == '+' || c == '-') && i > 0 && source[i-1] == c && word == string(c) {
			word += string(c)
		} else {
			follows(string(c))
		}
		i = mark(i, i+1, jsCodeByte)
	}
	return kinds, isSure && !inTemplate && len(open) == 0
}

// jsSpace returns how many bytes of white space there are at i, and whether they end the line.
func jsSpace(source string, i int) (size int, endsLine bool) {
	switch r, size := utf8.DecodeRuneInString(source[i:]); {
	case r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029':
		return size, true
	case r == '\t' || r == '\v' || r == '\f' || r == '\ufeff' || unicode.Is(unicode.Zs, r): // the last but one is also the byte order mark
		return size, false
	}
	return 0, false
}

// endOfJSWord returns where the word that starts at i ends. If there is none, that is i.
func endOfJSWord(source string, i int) int {
	for ; i < len(source) && isJSWord(source[i]); i++ {
		if size, _ := jsSpace(source, i); size > 0 {
			break
		}
	}
	return i
}

func isJSWord(c byte) bool {
	return c >= 0x80 || c == '_' || c == '$' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// startsJSRegexp reports whether a / after a word or sign can start a regular
// expression. After a value it is a division, and ++ and -- belong to one. before is what comes before the word.
func startsJSRegexp(word, before string) bool {
	switch {
	case word == "":
		return true
	case isJSWord(word[0]) && (before == "." || before == "#"): // a property can be called like a keyword
		return false
	case word == "of": // for (a of /b/), or a variable with this name, which does not follow a value
		return before == "}" || before != "" && !startsJSRegexp(before, "")
	case word == ".": // 1. / 2, or .../a/.exec(b)
		return before == "."
	case isJSWord(word[0]):
		return slices.Contains([]string{"return", "typeof", "case", "in", "delete", "void", "throw", "new", "else", "do", "instanceof", "yield", "await", "default"}, word)
	}
	return !slices.Contains([]string{")", "]", "\"", "`", "++", "--"}, word)
}

// endOfJSString returns where the string that starts at i ends, and whether it is closed there and not only by the end of the line.
func endOfJSString(source string, i int) (end int, isClosed bool) {
	quote := source[i]
	for i++; i < len(source); i++ {
		switch source[i] {
		case '\\':
			i++
			if strings.HasPrefix(source[min(i, len(source)):], "\r\n") {
				i++
			}
		case quote, '\n':
			return i + 1, source[i] == quote
		}
	}
	return len(source), false
}

// endOfJSRegexp does the same for a regular expression. It returns 0 if there is no
// end on the line, so that it is not one.
func endOfJSRegexp(source string, i int) int {
	inClass := false // a / between [ and ] does not end it
	for i++; i < len(source); i++ {
		switch c := source[i]; {
		case c == '\\':
			i++
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case c == '/' && !inClass:
			return i + 1
		case c == '\n':
			return 0
		}
	}
	return 0
}

// replaceJSCode replaces the matches of a regular expression that start with code. replace gets a match with its groups.
func replaceJSCode(source string, re *regexp.Regexp, replace func(groups []string) string) string {
	kinds, _ := jsKinds(source)
	var b strings.Builder
	end := 0
	for _, at := range re.FindAllStringSubmatchIndex(source, -1) {
		if at[0] < len(kinds) && kinds[at[0]] != jsCodeByte {
			continue
		}
		groups := make([]string, len(at)/2)
		for i := range groups {
			if at[2*i] >= 0 {
				groups[i] = source[at[2*i]:at[2*i+1]]
			}
		}
		b.WriteString(source[end:at[0]])
		b.WriteString(replace(groups))
		end = at[1]
	}
	return b.String() + source[end:]
}

// ---------------------------------------------------------------------------
// What a file exports
// ---------------------------------------------------------------------------

// jsToken is a word or a sign of a JavaScript file.
type jsToken struct {
	text    string // of a literal "
	newLine bool   // it is the first one on its line
	at      int    // where it starts
}

// jsTokens returns the words and signs in a file, and whether it is sure of them. What is in the ${} of a template is in parentheses here.
func jsTokens(source string) (tokens []jsToken, isSure bool) {
	kinds, isSure := jsKinds(source)
	newLine := true
	at := 0
	add := func(text string) {
		tokens = append(tokens, jsToken{text, newLine, at})
		newLine = false
	}
	for i := 0; i < len(source); {
		at = i
		size, endsLine := jsSpace(source, i)
		switch kind := kinds[i]; {
		case kind == jsLiteral:
			for i < len(source) && kinds[i] == jsLiteral {
				i++
			}
			add("\"")
		case kind == jsOpen:
			add("(")
			i += 2
		case kind == jsClose:
			add(")")
			i++
		case size > 0:
			newLine = newLine || endsLine
			i += size
		case kind == jsNoCode:
			i++
		default:
			end := max(endOfJSWord(source, i), i+1)
			add(source[i:end])
			i = end
		}
	}
	return tokens, isSure
}

// jsModuleCode returns where the imports and exports in a JavaScript file start, which only a module can have. import("./a.mjs") is none of them, and
// neither are properties with these names.
func jsModuleCode(source string) []int {
	var found []int
	tokens, _ := jsTokens(source)
	for i, t := range tokens[:max(len(tokens)-1, 0)] {
		if i > 0 && (tokens[i-1].text == "." || tokens[i-1].text == "#") {
			continue
		}
		next := tokens[i+1].text
		starts := isJSWord(next[0]) || strings.Contains("{*", next)
		if t.text == "export" && starts || t.text == "import" && (starts || next == "\"" || next == ".") {
			found = append(found, t.at)
		}
	}
	return found
}

// JSExportNames finds out what a JavaScript file exports, in any of the ways that JavaScript has. The result reports whether it exports
// a name. Where only a parser or another file can say that, as in export * from "./all.mjs" or export const { a: [b] } = c, the answer is
// yes, and whoever loads the file finds out. The other way round, a file that works would be refused, and its tests would be skipped.
func JSExportNames(source string) func(name string) bool {
	tokens, isSure := jsTokens(source)
	at := func(i int) string {
		if i < len(tokens) {
			return tokens[i].text
		}
		return ""
	}
	names, isAll := map[string]bool{}, !isSure
	// brackets adds all words from the bracket at i on to the one that closes it, and returns the place after that
	brackets := func(i int, add func(i int)) int {
		for depth := 0; i < len(tokens); i++ {
			switch t := at(i); {
			case strings.Contains("([{", t):
				depth++
			case strings.Contains(")]}", t):
				if depth--; depth == 0 {
					return i + 1
				}
			default:
				add(i)
			}
		}
		return i
	}
	for i := range tokens {
		if at(i) != "export" || i > 0 && at(i-1) == "." {
			continue
		}
		i++
		if at(i) == "async" {
			i++
		}
		switch at(i) {
		case "*":
			if at(i+1) == "as" {
				names[at(i+2)] = true
			} else {
				isAll = true
			}
		case "{":
			brackets(i, func(i int) {
				if next := at(i + 1); next == "," || next == "}" { // a, or the b of a as b
					names[at(i)] = true
					isAll = isAll || at(i) == "\""
				}
			})
		case "function", "class":
			if i++; at(i) == "*" {
				i++
			}
			names[at(i)] = true
		case "const", "let", "var":
			for i++; ; i++ { // one round for each definition
				if t := at(i); t == "{" || t == "[" {
					i = brackets(i, func(i int) { names[at(i)] = true })
				} else {
					names[t] = true
					i++
				}
				if i = endOfJSDefinition(tokens, i); at(i) != "," {
					break
				}
			}
		}
	}
	return func(name string) bool { return isAll || names[name] }
}

// endOfJSDefinition returns where a definition of a const, let or var ends that has got its name: at a , or where the statement ends. That can
// be a line break, if nothing goes on with the expression before it.
func endOfJSDefinition(tokens []jsToken, i int) int {
	depth := 0
	for ; i < len(tokens); i++ {
		t := tokens[i]
		if depth == 0 && i > 0 && t.newLine && (endsJSValue(tokens[i-1].text) || i > 1 && tokens[i-2].text == ".") && isJSWord(t.text[0]) && t.text != "in" && t.text != "instanceof" {
			return i
		}
		switch t.text {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		case ",", ";":
			if depth == 0 {
				return i
			}
		}
		if depth < 0 {
			return i
		}
	}
	return i
}

// endsJSValue reports whether an expression can end with a word or sign.
func endsJSValue(token string) bool {
	if isJSWord(token[0]) {
		return !slices.Contains([]string{"typeof", "in", "delete", "void", "new", "instanceof", "yield", "await", "extends", "class", "function"}, token)
	}
	return slices.Contains([]string{")", "]", "}", "\""}, token)
}
