//go:build ignore

package main

import (
	rexstrconv "strconv"
	rexstrings "strings"
	rexutf8 "unicode/utf8"
)

func Std_String_length(s string) int64 {
	return int64(rexutf8.RuneCountInString(s))
}

func Std_String_toUpper(s string) string   { return rexstrings.ToUpper(s) }
func Std_String_toLower(s string) string   { return rexstrings.ToLower(s) }
func Std_String_trim(s string) string      { return rexstrings.TrimSpace(s) }
func Std_String_trimLeft(s string) string  { return rexstrings.TrimLeft(s, " \t\n\r") }
func Std_String_trimRight(s string) string { return rexstrings.TrimRight(s, " \t\n\r") }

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

func Std_String_charAt(idx int64, s string) *string {
	runes := []rune(s)
	i := int(idx)
	if i >= 0 && i < len(runes) {
		result := string(runes[i])
		return &result
	}
	return nil
}

func Std_String_substring(start, end int64, s string) string {
	runes := []rune(s)
	n := len(runes)
	sc, ec := int(start), int(end)
	if sc < 0 {
		sc = 0
	}
	if sc > n {
		sc = n
	}
	if ec < 0 {
		ec = 0
	}
	if ec > n {
		ec = n
	}
	return string(runes[sc:ec])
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

func Std_String_take(n int64, s string) string {
	runes := []rune(s)
	end := int(n)
	if end < 0 {
		end = 0
	}
	if end > len(runes) {
		end = len(runes)
	}
	return string(runes[:end])
}

func Std_String_drop(n int64, s string) string {
	runes := []rune(s)
	start := int(n)
	if start < 0 {
		start = 0
	}
	if start > len(runes) {
		start = len(runes)
	}
	return string(runes[start:])
}

func Std_String_repeat(n int64, s string) string {
	count := int(n)
	if count < 0 {
		count = 0
	}
	return rexstrings.Repeat(s, count)
}

func Std_String_padLeft(width int64, pad, s string) string {
	padRunes := []rune(pad)
	if len(padRunes) == 0 {
		return s
	}
	runes := []rune(s)
	w := int(width)
	for len(runes) < w {
		runes = append([]rune{padRunes[0]}, runes...)
	}
	return string(runes)
}

func Std_String_padRight(width int64, pad, s string) string {
	padRunes := []rune(pad)
	if len(padRunes) == 0 {
		return s
	}
	runes := []rune(s)
	w := int(width)
	for len(runes) < w {
		runes = append(runes, padRunes[0])
	}
	return string(runes)
}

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
	if code < 0 || code > 0x10FFFF {
		return nil
	}
	s := string(rune(code))
	return &s
}

func Std_String_parseInt(s string) *int64 {
	str := rexstrings.TrimSpace(s)
	i, err := rexstrconv.Atoi(str)
	if err != nil {
		return nil
	}
	v := int64(i)
	return &v
}

func Std_String_parseFloat(s string) *float64 {
	str := rexstrings.TrimSpace(s)
	f, err := rexstrconv.ParseFloat(str, 64)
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
