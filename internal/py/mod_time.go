// Ported from CPython 3.12 (Modules/timemodule.c, Python/pytime.c) to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0
//
// The time module: the clocks, struct_time, the conversions between seconds and broken-down
// time in UTC and in the local time zone, strftime with the C library's conversions, asctime
// and ctime.

package py

import (
	"math"
	"strconv"
	"strings"
	"time"
)

var structTimeFields = []string{"tm_year", "tm_mon", "tm_mday", "tm_hour", "tm_min", "tm_sec", "tm_wday", "tm_yday",
	"tm_isdst"}

// structTimeType is time.struct_time, made on first use.
var structTimeType *classV

// structTimeClass is time.struct_time.
func structTimeClass() *classV {
	if structTimeType == nil {
		structTimeType = newStructSeqClass("time.struct_time", structTimeFields, "tm_zone", "tm_gmtoff")
	}
	return structTimeType
}

// structTime is the struct_time of a moment in the location of t; the C
// library names the zone of gmtime "GMT".
func structTime(t time.Time) Value {
	zone, offset := t.Zone()
	if t.Location() == time.UTC {
		zone = "GMT"
	}
	isdst := 0
	if t.IsDST() {
		isdst = 1
	}
	items := []Value{mkInt(int64(t.Year())), mkInt(int64(t.Month())), mkInt(int64(t.Day())), mkInt(int64(t.Hour())),
		mkInt(int64(t.Minute())), mkInt(int64(t.Second())), mkInt(int64((t.Weekday() + 6) % 7)),
		mkInt(int64(t.YearDay())), mkInt(int64(isdst))}
	inst := structSeqOf(structTimeClass(), items).(*instV)
	inst.native = []Value{strV(zone), mkInt(int64(offset))}
	return inst
}

// secondsArg is the seconds argument of localtime, gmtime and ctime: the
// current time when it is None or absent, else the number of seconds since
// the epoch, rounded towards minus infinity (_PyTime_ObjectToTime_t).
func secondsArg(fn string, args []Value, kwargs []Keyword) (time.Time, error) {
	if err := tupleArgs(fn, 0, 1, args, kwargs); err != nil {
		return time.Time{}, err
	}
	if len(args) == 0 || IsNone(args[0]) {
		return time.Now(), nil
	}
	if f, ok := unsub(args[0]).(floatV); ok {
		x := float64(f)
		if math.IsNaN(x) {
			return time.Time{}, raise("ValueError", "Invalid value NaN (not a number)")
		}
		x = math.Floor(x)
		if x < -9.2e18 || x > 9.2e18 {
			return time.Time{}, raise("OverflowError", "timestamp out of range for platform time_t")
		}
		return time.Unix(int64(x), 0), nil
	}
	n, err := Index(args[0])
	if err != nil {
		if ErrorIs(err, "TypeError") {
			return time.Time{}, raise("TypeError", "'%s' object cannot be interpreted as an integer", TypeName(args[0]))
		}
		return time.Time{}, err
	}
	if !n.IsInt64() {
		return time.Time{}, raise("OverflowError", "timestamp out of range for platform time_t")
	}
	return time.Unix(n.Int64(), 0), nil
}

// tupleArgs is the argument check of a function parsing its arguments with
// PyArg_ParseTuple: no keywords, and min to max positional arguments.
func tupleArgs(fn string, min, max int, args []Value, kwargs []Keyword) error {
	if err := NoKeywords(fn, kwargs); err != nil {
		return err
	}
	plural := func(n int) string {
		if n == 1 {
			return ""
		}
		return "s"
	}
	switch {
	case len(args) < min:
		return raise("TypeError", "%s() takes at least %d argument%s (%d given)", fn, min, plural(min), len(args))
	case len(args) > max:
		return raise("TypeError", "%s() takes at most %d argument%s (%d given)", fn, max, plural(max), len(args))
	}
	return nil
}

// tupleTime is gettmarg: the broken-down time of a struct_time or a
// 9-tuple, in the local time zone; the zone of a struct_time is its
// tm_zone and tm_gmtoff.
func tupleTime(fn string, v Value) (time.Time, []int64, error) {
	if !TypeCheck(v, classes["tuple"]) {
		return time.Time{}, nil, raise("TypeError", "Tuple or struct_time argument required")
	}
	items, err := toSlice(v)
	if err != nil {
		return time.Time{}, nil, err
	}
	if len(items) != 9 {
		return time.Time{}, nil, raise("TypeError", "%s(): illegal time tuple argument", fn)
	}
	f := make([]int64, 9)
	for i, it := range items {
		n, err := methodsIndex(it)
		if err != nil {
			return time.Time{}, nil, err
		}
		if !n.IsInt64() || n.Int64() > math.MaxInt32 || n.Int64() < math.MinInt32 {
			return time.Time{}, nil, raise("OverflowError", "Python int too large to convert to C int")
		}
		f[i] = n.Int64()
	}
	loc := time.Local
	if x, ok := v.(*instV); ok {
		if z, ok := x.native.([]Value); ok {
			name, _ := AsString(z[0])
			off, _ := AsInt(z[1])
			loc = time.FixedZone(name, int(off.Int64()))
		}
	}
	t := time.Date(int(f[0]), time.Month(f[1]), int(f[2]), int(f[3]), int(f[4]), int(f[5]), 0, loc)
	return t, f, nil
}

// checkTimeArgs is checktm: the ranges strftime and asctime accept.
func checkTimeArgs(f []int64) error {
	switch {
	case f[1] < 1 || f[1] > 12:
		return raise("ValueError", "month out of range")
	case f[2] < 1 || f[2] > 31:
		return raise("ValueError", "day of month out of range")
	case f[3] < 0 || f[3] > 23:
		return raise("ValueError", "hour out of range")
	case f[4] < 0 || f[4] > 59:
		return raise("ValueError", "minute out of range")
	case f[5] < 0 || f[5] > 61:
		return raise("ValueError", "seconds out of range")
	case f[6] < 0:
		return raise("ValueError", "day of week out of range")
	case f[7] < 1 || f[7] > 366:
		return raise("ValueError", "day of year out of range")
	}
	return nil
}

var (
	weekdayNames = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
	monthNames   = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September",
		"October", "November", "December"}
)

// cStrftime formats a broken-down time as the C library's strftime does
// in the C locale: f holds the nine fields of a struct_time, t the moment
// for the conversions that need the time zone.
func cStrftime(format string, f []int64, t time.Time) string {
	pad := func(n int64, width int) string {
		s := strconv.FormatInt(n, 10)
		for len(s) < width {
			s = "0" + s
		}
		return s
	}
	wday := (f[6] + 1) % 7 // Sunday is 0 in C
	hour12 := f[3] % 12
	if hour12 == 0 {
		hour12 = 12
	}
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		c := format[i]
		if c != '%' || i+1 == len(format) {
			b.WriteByte(c)
			continue
		}
		i++
		switch format[i] {
		case 'a':
			b.WriteString(weekdayNames[f[6]%7][:3])
		case 'A':
			b.WriteString(weekdayNames[f[6]%7])
		case 'b', 'h':
			b.WriteString(monthNames[f[1]-1][:3])
		case 'B':
			b.WriteString(monthNames[f[1]-1])
		case 'c':
			b.WriteString(cStrftime("%a %b %e %H:%M:%S %Y", f, t))
		case 'd':
			b.WriteString(pad(f[2], 2))
		case 'e':
			s := strconv.FormatInt(f[2], 10)
			if len(s) < 2 {
				s = " " + s
			}
			b.WriteString(s)
		case 'H':
			b.WriteString(pad(f[3], 2))
		case 'I':
			b.WriteString(pad(hour12, 2))
		case 'j':
			b.WriteString(pad(f[7], 3))
		case 'm':
			b.WriteString(pad(f[1], 2))
		case 'M':
			b.WriteString(pad(f[4], 2))
		case 'p':
			if f[3] < 12 {
				b.WriteString("AM")
			} else {
				b.WriteString("PM")
			}
		case 'S':
			b.WriteString(pad(f[5], 2))
		case 'U':
			b.WriteString(pad((f[7]-1+7-wday)/7, 2))
		case 'w':
			b.WriteString(strconv.FormatInt(wday, 10))
		case 'W':
			b.WriteString(pad((f[7]-1+7-(wday+6)%7)/7, 2))
		case 'x':
			b.WriteString(cStrftime("%m/%d/%y", f, t))
		case 'X':
			b.WriteString(cStrftime("%H:%M:%S", f, t))
		case 'y':
			b.WriteString(pad(f[0]%100, 2))
		case 'Y':
			b.WriteString(strconv.FormatInt(f[0], 10))
		case 'Z':
			zone, _ := t.Zone()
			b.WriteString(zone)
		case 'z':
			_, off := t.Zone()
			sign := "+"
			if off < 0 {
				sign, off = "-", -off
			}
			b.WriteString(sign + pad(int64(off/3600), 2) + pad(int64(off%3600/60), 2))
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case '%':
			b.WriteByte('%')
		default:
			b.WriteByte('%')
			b.WriteByte(format[i])
		}
	}
	return b.String()
}

// fields are the nine fields of a struct_time the time module made, as
// integers.
func fields(st Value) []int64 {
	items := st.(*instV).base.(*tupleV).items
	f := make([]int64, len(items))
	for i, it := range items {
		n, _ := AsInt(it)
		f[i] = n.Int64()
	}
	return f
}

// secondsFloat is _PyTime_AsSecondsDouble of a time in nanoseconds.
func secondsFloat(ns int64) Value {
	if ns%1_000_000_000 == 0 {
		return floatV(float64(ns / 1_000_000_000))
	}
	return floatV(float64(ns) / 1e9)
}

// processStart is when the process started, the origin of the
// monotonic clocks.
var processStart = time.Now()

func init() {
	register("time", func(b *builder) {
		_, offset := time.Now().Zone()
		zone, _ := time.Now().Zone()
		b.set("timezone", Int(int64(-offset)))
		b.set("altzone", Int(int64(-offset)))
		b.set("daylight", Int(0))
		b.set("tzname", Tuple(String(zone), String(zone)))
		b.set("struct_time", structTimeClass())
		noArgs := func(name string, f func() Value) {
			b.fn(name, func(args []Value, kwargs []Keyword) (Value, error) {
				if err := ArgsNone("time."+name, args, kwargs); err != nil {
					return nil, err
				}
				return f(), nil
			})
		}
		noArgs("time", func() Value { return secondsFloat(time.Now().UnixNano()) })
		noArgs("time_ns", func() Value { return mkInt(time.Now().UnixNano()) })
		monotonic := func() Value { return secondsFloat(int64(time.Since(processStart))) }
		noArgs("monotonic", monotonic)
		noArgs("perf_counter", monotonic)
		noArgs("monotonic_ns", func() Value { return mkInt(int64(time.Since(processStart))) })
		noArgs("perf_counter_ns", func() Value { return mkInt(int64(time.Since(processStart))) })
		b.fn("localtime", func(args []Value, kwargs []Keyword) (Value, error) {
			t, err := secondsArg("localtime", args, kwargs)
			if err != nil {
				return nil, err
			}
			return structTime(t.Local()), nil
		})
		b.fn("gmtime", func(args []Value, kwargs []Keyword) (Value, error) {
			t, err := secondsArg("gmtime", args, kwargs)
			if err != nil {
				return nil, err
			}
			return structTime(t.UTC()), nil
		})
		b.fn("mktime", func(args []Value, kwargs []Keyword) (Value, error) {
			if err := ArgsOne("time.mktime", args, kwargs); err != nil {
				return nil, err
			}
			t, _, err := tupleTime("mktime", args[0])
			if err != nil {
				return nil, err
			}
			return floatV(float64(t.Unix())), nil
		})
		b.fn("strftime", func(args []Value, kwargs []Keyword) (Value, error) {
			if err := tupleArgs("strftime", 1, 2, args, kwargs); err != nil {
				return nil, err
			}
			format, ok := AsString(args[0])
			if !ok {
				return nil, raise("TypeError", "strftime() argument 1 must be str, not %s", TypeName(args[0]))
			}
			if len(args) == 1 {
				now := time.Now()
				return String(cStrftime(format, fields(structTime(now)), now)), nil
			}
			t, f, err := tupleTime("strftime", args[1])
			if err != nil {
				return nil, err
			}
			// strftime accepts 0 for the month, the day and the day of
			// the year, and normalises them to 1.
			for _, i := range []int{1, 2, 7} {
				if f[i] == 0 {
					f[i] = 1
				}
			}
			if err := checkTimeArgs(f); err != nil {
				return nil, err
			}
			return String(cStrftime(format, f, t)), nil
		})
		b.fn("asctime", func(args []Value, kwargs []Keyword) (Value, error) {
			if err := NoKeywords("asctime", kwargs); err != nil {
				return nil, err
			}
			if err := CheckPositional("asctime", len(args), 0, 1); err != nil {
				return nil, err
			}
			if len(args) == 0 {
				now := time.Now()
				return String(cStrftime("%a %b %e %H:%M:%S %Y", fields(structTime(now)), now)), nil
			}
			t, f, err := tupleTime("asctime", args[0])
			if err != nil {
				return nil, err
			}
			if err := checkTimeArgs(f); err != nil {
				return nil, err
			}
			return String(cStrftime("%a %b %e %H:%M:%S %Y", f, t)), nil
		})
		b.fn("ctime", func(args []Value, kwargs []Keyword) (Value, error) {
			t, err := secondsArg("ctime", args, kwargs)
			if err != nil {
				return nil, err
			}
			t = t.Local()
			return String(cStrftime("%a %b %e %H:%M:%S %Y", fields(structTime(t)), t)), nil
		})
		b.fn("sleep", func(args []Value, kwargs []Keyword) (Value, error) {
			if err := ArgsOne("time.sleep", args, kwargs); err != nil {
				return nil, err
			}
			secs, err := ToFloat(args[0])
			if err != nil {
				return nil, err
			}
			if secs < 0 {
				return nil, raise("ValueError", "sleep length must be non-negative")
			}
			time.Sleep(time.Duration(float64(secs * 1e9)))
			return nil, nil
		})
	})
}
