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

// jsCode reports for each byte of a JavaScript file whether it is code, and not
// part of a comment, a string or a regular expression.
func jsCode(source string) []bool {
	code := make([]bool, len(source))
	inTemplate := false
	var braces []int // for each ${ around this place: how many { are open in it
	word := ""       // the last word or sign, which tells a division from a regular expression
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
				i += 2
			case c == '`':
				inTemplate, word = false, "`"
				i++
			case strings.HasPrefix(rest, "${"):
				inTemplate, word = false, "{"
				braces = append(braces, 0)
				i += 2
			default:
				i++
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
			i, word = endOfJSString(source, i), "\""
			continue
		case c == '/' && startsJSRegexp(word):
			i, word = endOfJSRegexp(source, i), "\""
			continue
		case c == '`':
			inTemplate = true
			i++
			continue
		case c == '{' && len(braces) > 0:
			braces[len(braces)-1]++
		case c == '}' && len(braces) > 0:
			if braces[len(braces)-1] == 0 {
				braces = braces[:len(braces)-1]
				inTemplate = true
				i++
				continue
			}
			braces[len(braces)-1]--
		}
		code[i] = true
		if !unicode.IsSpace(rune(c)) {
			if isJSWord(c) && i > 0 && code[i-1] && isJSWord(source[i-1]) {
				word += string(c)
			} else {
				word = string(c)
			}
		}
		i++
	}
	return code
}

func isJSWord(c byte) bool {
	return c >= 0x80 || c == '_' || c == '$' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// startsJSRegexp reports whether a / after a word or sign starts a regular
// expression. After a value it is a division.
func startsJSRegexp(before string) bool {
	if before == "" {
		return true
	}
	if isJSWord(before[0]) {
		return slices.Contains([]string{"return", "typeof", "case", "in", "of", "delete", "void", "throw", "new", "else", "do", "instanceof", "yield", "await"}, before)
	}
	return !strings.Contains(")]\"`", before)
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

// endOfJSRegexp does the same for a regular expression.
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
		case c == '/' && !inClass, c == '\n':
			return i + 1
		}
	}
	return len(source)
}

// replaceJSCode replaces the matches of a regular expression that start with code.
// replace gets a match with its groups.
func replaceJSCode(source string, re *regexp.Regexp, replace func(groups []string) string) string {
	code := jsCode(source)
	var b strings.Builder
	end := 0
	for _, at := range re.FindAllStringSubmatchIndex(source, -1) {
		if at[0] < len(code) && !code[at[0]] {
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
