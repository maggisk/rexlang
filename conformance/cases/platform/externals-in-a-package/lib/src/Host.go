package lib

import "strings"

func lib_Host_shout(s string) string { return strings.ToUpper(s) }

func lib_Host_measure(s string) int64 { return int64(len(s)) }
