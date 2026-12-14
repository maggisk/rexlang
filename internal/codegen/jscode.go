package codegen

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Companion files are written by hand, so words such as import can also be in a
// comment or in a text. What follows finds them where they are code. It knows just
// enough of JavaScript for that.

// jsKind says what a byte of a JavaScript file belongs to.
type jsKind uint8

const (
	jsNoCode  jsKind = iota // a comment
	jsLiteral               // a string, a regular expression or the text of a template
	jsCodeByte
)

// jsKinds returns the kind of each byte. The ${ and } of a template count as literals.
func jsKinds(source string) []jsKind {
	kinds := make([]jsKind, len(source))
	literal := func(from, to int) int {
		for i := from; i < min(to, len(source)); i++ {
			kinds[i] = jsLiteral
		}
		return to
	}
	inTemplate := false
	var braces []int // for each ${ around this place: how many { are open in it
	word := ""       // the last word or sign, which tells a division from a regular expression
	before := ""     // the one before it
	// For each open (: whether a regular expression can follow its ), as in if (a) /b/.test(c). After any other ) a / is a division
	var parens []bool
	follows := func(next string) { before, word = word, next }
	skipTo := func(i int, end string) int {
		if n := strings.Index(source[i:], end); n >= 0 {
			return i + n + len(end)
		}
		return len(source)
	}
	for i := 0; i < len(source); {
		c, rest := source[i], source[i:]
		if inTemplate {
			switch {
			case c == '\\':
				i = literal(i, i+2)
			case c == '`':
				inTemplate = false
				follows("`")
				i = literal(i, i+1)
			case strings.HasPrefix(rest, "${"):
				inTemplate = false
				follows("{")
				braces = append(braces, 0)
				i = literal(i, i+2)
			default:
				i = literal(i, i+1)
			}
			continue
		}
		switch {
		case strings.HasPrefix(rest, "//"):
			i = skipTo(i, "\n")
			continue
		case strings.HasPrefix(rest, "/*"):
			i = skipTo(i+2, "*/")
			continue
		case c == '"' || c == '\'':
			i = literal(i, endOfJSString(source, i))
			follows("\"")
			continue
		case c == '/' && startsJSRegexp(word) && endOfJSRegexp(source, i) > 0:
			i = literal(i, endOfJSRegexp(source, i))
			follows("\"")
			continue
		case c == '`':
			inTemplate = true
			i = literal(i, i+1)
			continue
		case c == '(':
			parens = append(parens, before != "." && slices.Contains([]string{"if", "while", "for", "with"}, word))
		case c == '{' && len(braces) > 0:
			braces[len(braces)-1]++
		case c == '}' && len(braces) > 0:
			if braces[len(braces)-1] == 0 {
				braces = braces[:len(braces)-1]
				inTemplate = true
				i = literal(i, i+1)
				continue
			}
			braces[len(braces)-1]--
		}
		kinds[i] = jsCodeByte
		if !unicode.IsSpace(rune(c)) {
			isNext := i > 0 && kinds[i-1] == jsCodeByte // without a space
			switch {
			case isNext && isJSWord(c) && isJSWord(source[i-1]) || isNext && (c == '+' || c == '-') && word == string(c):
				word += string(c)
			case c == ')' && len(parens) > 0:
				follows(")")
				if parens[len(parens)-1] {
					follows(";") // a statement starts here
				}
				parens = parens[:len(parens)-1]
			default:
				follows(string(c))
			}
		}
		i++
	}
	return kinds
}

func isJSWord(c byte) bool {
	return c >= 0x80 || c == '_' || c == '$' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// startsJSRegexp reports whether a / after a word or sign can start a regular
// expression. After a value it is a division, and ++ and -- belong to one.
func startsJSRegexp(before string) bool {
	if before == "" {
		return true
	}
	if isJSWord(before[0]) {
		return slices.Contains([]string{"return", "typeof", "case", "in", "of", "delete", "void", "throw", "new", "else", "do", "instanceof", "yield", "await"}, before)
	}
	return !slices.Contains([]string{")", "]", "\"", "`", "++", "--"}, before)
}

// endOfJSString returns where the string that starts at i ends.
func endOfJSString(source string, i int) int {
	quote := source[i]
	for i++; i < len(source); i++ {
		switch source[i] {
		case '\\':
			i++
		case quote, '\n':
			return i + 1
		}
	}
	return len(source)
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
	kinds := jsKinds(source)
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
}

// jsTokens returns the words and signs in a file. What is in the ${} of a template is in parentheses here.
func jsTokens(source string) []jsToken {
	kinds := jsKinds(source)
	var tokens []jsToken
	newLine := true
	add := func(text string) {
		tokens = append(tokens, jsToken{text, newLine})
		newLine = false
	}
	for i := 0; i < len(source); {
		c := source[i]
		switch {
		case c == '\n' && kinds[i] != jsLiteral:
			newLine = true
			i++
		case kinds[i] == jsLiteral:
			end := i + 1
			for end < len(source) && kinds[end] == jsLiteral {
				end++
			}
			opens, closes := end < len(source) && strings.HasSuffix(source[i:end], "${"), source[i] == '}'
			if closes {
				add(")")
			} else {
				add("\"")
			}
			if opens {
				add("(")
			}
			i = end
		case kinds[i] == jsCodeByte && isJSWord(c):
			end := i + 1
			for end < len(source) && kinds[end] == jsCodeByte && isJSWord(source[end]) {
				end++
			}
			add(source[i:end])
			i = end
		case kinds[i] == jsCodeByte && !unicode.IsSpace(rune(c)):
			add(source[i : i+1])
			i++
		default:
			i++
		}
	}
	return tokens
}

// JSExportNames finds out what a JavaScript file exports, in any of the ways that JavaScript has. The result reports whether it exports
// a name. Where only a parser or another file can say that, as in export * from "./all.mjs" or export const { a: [b] } = c, the answer is
// yes, and whoever loads the file finds out.
func JSExportNames(source string) func(name string) bool {
	tokens := jsTokens(source)
	at := func(i int) string {
		if i < len(tokens) {
			return tokens[i].text
		}
		return ""
	}
	names, isAll := map[string]bool{}, false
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
		if depth == 0 && i > 0 && t.newLine && endsJSValue(tokens[i-1].text) && isJSWord(t.text[0]) && t.text != "in" && t.text != "instanceof" {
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
		return !slices.Contains([]string{"typeof", "in", "of", "delete", "void", "new", "instanceof", "yield", "await", "async", "extends", "class", "function"}, token)
	}
	return slices.Contains([]string{")", "]", "}", "\""}, token)
}
