//go:build ignore

package main

import rextime "time"

func Std_DateTime_dateTimeNow(_ any) int64 {
	return int64(rextime.Now().UnixMilli())
}

func Std_DateTime_dateTimeUtcOffset(_ any) int64 {
	_, offset := rextime.Now().Zone()
	return int64(offset / 60)
}
