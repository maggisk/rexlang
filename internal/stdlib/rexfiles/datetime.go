//go:build ignore

package main

import rextime "time"

func Std_DateTime_dateTimeNow(_ any) int64 {
	return rextime.Now().UnixMilli()
}

func Std_DateTime_dateTimeUtcOffset(ms int64) int64 {
	const last = 8640000000000000 - 86400000 // a day before the end of what JavaScript knows, because the local time can be beyond that
	if ms < -last || ms > last {
		return 0
	}
	_, offset := rextime.UnixMilli(ms).Zone()
	return int64(offset)
}
