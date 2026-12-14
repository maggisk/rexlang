//go:build ignore

package main

import (
	rexstrconv "strconv"
	rexstrings "strings"
	rexunicode "unicode"
	rexutf8 "unicode/utf8"
)

func Std_String_length(s string) int64 {
	return int64(rexutf8.RuneCountInString(s))
}

// Each code point becomes at most one other, without what depends on the language or on the letters around it.
func Std_String_toUpper(s string) string { return rexstrings.ToUpper(s) }
func Std_String_toLower(s string) string { return rexstrings.ToLower(s) }

// IsSpace is what Unicode calls White_Space.
func Std_String_trim(s string) string      { return rexstrings.TrimSpace(s) }
func Std_String_trimLeft(s string) string  { return rexstrings.TrimLeftFunc(s, rexunicode.IsSpace) }
func Std_String_trimRight(s string) string { return rexstrings.TrimRightFunc(s, rexunicode.IsSpace) }

func Std_String_split(sep, s string) *RexList {
	parts := rexstrings.Split(s, sep)
	var list *RexList
	for i := len(parts) - 1; i >= 0; i-- {
		list = &RexList{Head: parts[i], Tail: list}
	}
	return list
}

func Std_String_join(sep string, lst *RexList) string {
	var parts []string
	for l := lst; l != nil; l = l.Tail {
		parts = append(parts, l.Head.(string))
	}
	return rexstrings.Join(parts, sep)
}

func Std_String_contains(sub, s string) bool   { return rexstrings.Contains(s, sub) }
func Std_String_startsWith(pfx, s string) bool { return rexstrings.HasPrefix(s, pfx) }
func Std_String_endsWith(sfx, s string) bool   { return rexstrings.HasSuffix(s, sfx) }

// rexPlace returns where the code point with a number starts. Below 0 that is the start, and beyond the last one the end.
func rexPlace(s string, number int64) int {
	if number <= 0 {
		return 0
	}
	for i := range s {
		if number == 0 {
			return i
		}
		number--
	}
	return len(s)
}

func Std_String_charAt(number int64, s string) *string {
	i := rexPlace(s, number)
	if number < 0 || i == len(s) {
		return nil
	}
	_, size := rexutf8.DecodeRuneInString(s[i:])
	result := s[i : i+size]
	return &result
}

func Std_String_substring(start, end int64, s string) string {
	if start < 0 {
		start = 0
	}
	if end <= start { // otherwise the difference could be too large
		return ""
	}
	s = s[rexPlace(s, start):]
	return s[:rexPlace(s, end-start)]
}

func Std_String_indexOf(needle, haystack string) *int64 {
	byteIdx := rexstrings.Index(haystack, needle)
	if byteIdx == -1 {
		return nil
	}
	idx := int64(rexutf8.RuneCountInString(haystack[:byteIdx]))
	return &idx
}

func Std_String_replace(find, repl, s string) string {
	return rexstrings.ReplaceAll(s, find, repl)
}

func Std_String_take(n int64, s string) string { return s[:rexPlace(s, n)] }
func Std_String_drop(n int64, s string) string { return s[rexPlace(s, n):] }

func Std_String_repeat(n int64, s string) string {
	if n <= 0 {
		return ""
	}
	return rexstrings.Repeat(s, int(n))
}

// rexPadding returns what a text needs to have a width.
func rexPadding(width int64, pad, s string) string {
	if width <= 0 {
		return ""
	}
	_, size := rexutf8.DecodeRuneInString(pad)
	return Std_String_repeat(width-Std_String_length(s), pad[:size])
}

func Std_String_padLeft(width int64, pad, s string) string  { return rexPadding(width, pad, s) + s }
func Std_String_padRight(width int64, pad, s string) string { return s + rexPadding(width, pad, s) }

func Std_String_words(s string) *RexList {
	parts := rexstrings.Fields(s)
	var list *RexList
	for i := len(parts) - 1; i >= 0; i-- {
		list = &RexList{Head: parts[i], Tail: list}
	}
	return list
}

func Std_String_lines(s string) *RexList {
	if s == "" {
		return nil
	}
	s = rexstrings.ReplaceAll(s, "\r\n", "\n")
	parts := rexstrings.Split(s, "\n")
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	var list *RexList
	for i := len(parts) - 1; i >= 0; i-- {
		list = &RexList{Head: parts[i], Tail: list}
	}
	return list
}

func Std_String_charCode(s string) *int64 {
	if s == "" {
		return nil
	}
	r, _ := rexutf8.DecodeRuneInString(s)
	code := int64(r)
	return &code
}

func Std_String_fromCharCode(code int64) *string {
	if code < 0 || code > rexutf8.MaxRune || !rexutf8.ValidRune(rune(code)) {
		return nil
	}
	s := string(rune(code))
	return &s
}

func Std_String_parseInt(s string) *int64 {
	n, err := rexstrconv.ParseInt(rexstrings.TrimSpace(s), 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

func Std_String_parseFloat(s string) *float64 {
	s = rexstrings.TrimSpace(s)
	for i := 0; i < len(s); i++ { // Go knows more: NaN, inf, 0x1p-2 and 1_000
		switch c := s[i]; {
		case '0' <= c && c <= '9', c == '.', c == '+', c == '-', c == 'e', c == 'E':
		default:
			return nil
		}
	}
	f, err := rexstrconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &f
}

func Std_String_reverse(s string) string {
	runes := []rune(s)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes)
}

func Std_String_toList(s string) *RexList {
	runes := []rune(s)
	var list *RexList
	for i := len(runes) - 1; i >= 0; i-- {
		list = &RexList{Head: string(runes[i]), Tail: list}
	}
	return list
}

func Std_String_fromList(lst *RexList) string {
	var b rexstrings.Builder
	for l := lst; l != nil; l = l.Tail {
		b.WriteString(l.Head.(string))
	}
	return b.String()
}
