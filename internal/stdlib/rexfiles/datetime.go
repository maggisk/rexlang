//go:build ignore

package main

import rextime "time"

func Std_DateTime_dateTimeNow(_ any) int64 {
	return rextime.Now().UnixMilli()
}

func Std_DateTime_dateTimeUtcOffset(ms int64) int64 {
	if ms < -8640000000000000 || ms > 8640000000000000 { // JavaScript knows no times beyond that
		return 0
	}
	_, offset := rextime.UnixMilli(ms).Zone()
	return int64(offset)
}
