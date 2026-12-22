package conformance

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These compare Std:DateTime with the package time of Go.

const dateTimePrelude = `import Std:IO (println)
import Std:DateTime as DT
import Std:List (map)
import Std:String (join)

text p =
    "${p.year} ${p.month} ${p.day} ${p.hour} ${p.minute} ${p.second} ${p.millisecond}"

`

func partsOf(t time.Time) string {
	return fmt.Sprint(t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond()/1e6)
}

// runDateTime runs a program on both targets in a time zone, and compares its lines with those that Go gives.
func runDateTime(t *testing.T, zone, program string, want []string) {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "main.rex"), dateTimePrelude+program)
	for _, target := range targets {
		compiled, command := compile(t, dir, target, "main.rex")
		if compiled.exit != 0 {
			t.Fatal(compiled)
		}
		r := run(t, dir, runTimeout, "env", append([]string{"TZ=" + zone}, command...)...)
		got := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
		if r.exit != 0 || len(got) != len(want) {
			t.Fatalf("%s: %d lines, want %d: %s", target, len(got), len(want), r)
		}
		wrong := 0
		for i := range want {
			if got[i] != want[i] && wrong < 5 {
				wrong++
				t.Errorf("%s: got  %s\nwant %s", target, got[i], want[i])
			}
		}
	}
}

func rexInts(list []int64) string { return strings.ReplaceAll(fmt.Sprint(list), " ", ", ") }

// TestCalendar takes random times from the year -5000 to 10000, and the days around each 29th of February that could be special.
func TestCalendar(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewSource(1))
	first, last := time.Date(-5000, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli(), time.Date(10000, 12, 31, 0, 0, 0, 0, time.UTC).UnixMilli()
	var instants []int64
	for range 3000 {
		instants = append(instants, first+random.Int63n(last-first))
	}
	for year := -5000; year <= 10000; year += 100 {
		for _, y := range []int{year, year + 4} {
			end := time.Date(y, 3, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
			instants = append(instants, end-86400000-1, end-86400000, end-1, end)
		}
	}
	var want []string
	for _, ms := range instants {
		at := time.UnixMilli(ms).UTC()
		want = append(want, fmt.Sprint(ms, " ", partsOf(at), " ", at.Weekday()))
	}
	runDateTime(t, "America/New_York", fmt.Sprintf(`instants = %s

line ms =
    let
        instant = DT.fromMillis ms
        parts = DT.toParts instant
    in "${DT.toMillis (DT.fromParts parts)} ${text parts} ${DT.weekday instant}"

export
main _ =
    let _ = instants |> map line |> join "\n" |> println
    in 0
`, rexInts(instants)), want)
}

// TestLocalTime has times in summer and winter, and around the moments at which clocks are set. A time that does not exist moves on by as much
// as the clock does, and of one that exists twice it is the first one.
func TestLocalTime(t *testing.T) {
	for _, zone := range []string{"UTC", "Africa/Monrovia", "America/New_York", "Europe/Berlin", "Australia/Lord_Howe", "Asia/Kolkata", "Pacific/Apia", "America/St_Johns"} {
		t.Run(zone, func(t *testing.T) {
			t.Parallel()
			place, err := time.LoadLocation(zone)
			if err != nil {
				t.Skip(err)
			}
			random := rand.New(rand.NewSource(1))
			var instants []int64
			if zone == "America/New_York" { // until 1883 the clock was 4 hours, 56 minutes and 2 seconds behind
				instants = append(instants, -3000000000000)
			}
			for year := 1975; year < 2037; year++ {
				start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
				instants = append(instants, start.UnixMilli()+random.Int63n(365*86400000))
				if year%6 != 0 && year != 2011 {
					continue
				}
				for at := start; at.Year() == year; at = at.Add(30 * time.Minute) {
					_, before := at.Add(-time.Millisecond).In(place).Zone()
					if _, after := at.In(place).Zone(); before != after {
						for _, minutes := range []int64{-1500, -90, -45, -1, 0, 1, 45, 90, 1500} {
							instants = append(instants, at.UnixMilli()+minutes*60000)
						}
					}
				}
			}
			var want []string
			for _, ms := range instants {
				want = append(want, partsOf(time.UnixMilli(ms).In(place)))
				// The numbers of ms as if it were a local time
				_, before := time.UnixMilli(ms - 86400000).In(place).Zone()
				_, after := time.UnixMilli(ms + 86400000).In(place).Zone()
				expected := ms - int64(before)*1000 // of a time that does not exist
				for _, offset := range []int{min(before, after), max(before, after)} {
					candidate := ms - int64(offset)*1000
					if _, real := time.UnixMilli(candidate).In(place).Zone(); real == offset {
						expected = candidate // the first one comes last here
					}
				}
				want = append(want, fmt.Sprint(expected))
			}
			runDateTime(t, zone, fmt.Sprintf(`instants = %s

lines ms =
    let
        instant = DT.fromMillis ms
    in "${text (DT.toLocalParts instant)}\n${DT.toMillis (DT.fromLocalParts (DT.toParts instant))}"

export
main _ =
    let _ = instants |> map lines |> join "\n" |> println
    in 0
`, rexInts(instants)), want)
		})
	}
}

// TestEndsOfTheCalendar looks at local time where the dates of JavaScript end, 100,000,000 days before and after 1970. The last day there and all beyond
// it has no offset on either target.
func TestEndsOfTheCalendar(t *testing.T) {
	const end, day = 8640000000000000, 86400000
	for _, zone := range []string{"Europe/Berlin", "America/New_York", "Pacific/Kiritimati"} {
		t.Run(zone, func(t *testing.T) {
			t.Parallel()
			place, err := time.LoadLocation(zone)
			if err != nil {
				t.Skip(err)
			}
			var instants []int64
			var want []string
			for _, ms := range []int64{end, end - 1, end + 1, end - day/2, end - day + 1, end - day, end - day - 1, end + day, end + 1000*day} {
				for _, ms := range []int64{ms, -ms} {
					at := time.UnixMilli(ms).UTC()
					if max(ms, -ms) <= end-day {
						at = at.In(place)
					}
					instants = append(instants, ms)
					want = append(want, partsOf(at))
				}
			}
			runDateTime(t, zone, fmt.Sprintf(`instants = %s

line ms =
    let
        parts = DT.toLocalParts (DT.fromMillis ms)
        back = DT.toMillis (DT.fromLocalParts parts)
    in if back - ms > -172800000 && back - ms < 172800000 then text parts else "not a time: ${back}"

export
main _ =
    let _ = instants |> map line |> join "\n" |> println
    in 0
`, rexInts(instants)), want)
		})
	}
}

// TestTimesThatClocksSkip has the examples of the documentation.
func TestTimesThatClocksSkip(t *testing.T) {
	t.Parallel()
	runDateTime(t, "America/New_York", `at month day hour minute =
    DT.fromLocalParts (DT.DateTimeParts { year = 2024, month = month, day = day, hour = hour, minute = minute, second = 0, millisecond = 0 })

show2 instant = "${DT.formatLocal "MM-DD HH:mm" instant} ${DT.format "HH:mm" instant}"

export
main _ =
    let
        _ = println (show2 (at 3 10 1 59))
        _ = println (show2 (at 3 10 2 30))
        _ = println (show2 (at 3 10 3 0))
        _ = println (show2 (at 11 3 0 59))
        _ = println (show2 (at 11 3 1 30))
        _ = println (show2 (at 11 3 2 0))
        _ = println (show2 (at 7 4 12 0))
        _ = println (show2 (at 1 4 12 0))
    in 0
`, []string{"03-10 01:59 06:59", "03-10 03:30 07:30", "03-10 03:00 07:00", "11-03 00:59 04:59", "11-03 01:30 05:30", "11-03 02:00 07:00", "07-04 12:00 16:00", "01-04 12:00 17:00"})
}

// TestParseDates has all days from 0 to 32 in the months from 0 to 13, and all times around the largest ones.
func TestParseDates(t *testing.T) {
	t.Parallel()
	var texts, want []string
	add := func(text string, ms int64, exists bool) {
		texts = append(texts, quoted(text))
		if exists {
			want = append(want, fmt.Sprint(text, " ", ms))
		} else {
			want = append(want, text+" none")
		}
	}
	for _, year := range []int{0, 1900, 2000, 2023, 2024, 9999} {
		for month := range 14 {
			for day := range 33 {
				at := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
				add(fmt.Sprintf("%04d-%02d-%02d 00:00:00", year, month, day), at.UnixMilli(), at.Year() == year && int(at.Month()) == month && at.Day() == day)
			}
		}
	}
	for _, hour := range []int{0, 23, 24, 99} {
		for _, minute := range []int{0, 59, 60, 99} {
			for _, second := range []int{0, 59, 60, 99} {
				at := time.Date(2024, 2, 29, hour, minute, second, 0, time.UTC)
				add(fmt.Sprintf("2024-02-29 %02d:%02d:%02d", hour, minute, second), at.UnixMilli(), hour < 24 && minute < 60 && second < 60)
			}
		}
	}
	for _, text := range []string{"-001-01-01 00:00:00", "+024-01-01 00:00:00", "2024-+1-01 00:00:00", "2024- 1-01 00:00:00", "2024-01-1  00:00:00", "2024-01-01 -1:00:00"} {
		add(text, 0, false)
	}
	runDateTime(t, "America/New_York", fmt.Sprintf(`import Std:Result (Ok, Err)

texts = [%s]

line text =
    match DT.parse "YYYY-MM-DD HH:mm:ss" text
        when Ok at ->
            "${text} ${DT.toMillis at}"
        when Err _ ->
            "${text} none"

export
main _ =
    let _ = println (join "\n" (map line texts))
    in 0
`, strings.Join(texts, ", ")), want)
}
