//go:build ignore

package main

import rexmath "math"

// rexToInt makes an Int of a whole number. Go says nothing about NaN and what is too large, and processors differ there.
func rexToInt(f float64) int64 {
	switch {
	case f != f:
		return 0
	case f >= 1<<63:
		return rexmath.MaxInt64
	case f < -1<<63:
		return rexmath.MinInt64
	}
	return int64(f)
}

func Std_Math_toFloat(i int64) float64    { return float64(i) }
func Std_Math_round(f float64) int64      { return rexToInt(rexmath.Round(f)) }
func Std_Math_floor(f float64) int64      { return rexToInt(rexmath.Floor(f)) }
func Std_Math_ceiling(f float64) int64    { return rexToInt(rexmath.Ceil(f)) }
func Std_Math_truncate(f float64) int64   { return rexToInt(rexmath.Trunc(f)) }
func Std_Math_sqrt(f float64) float64     { return rexmath.Sqrt(f) }
func Std_Math_pow(x, y float64) float64   { return rexmath.Pow(x, y) }
func Std_Math_sin(f float64) float64      { return rexmath.Sin(f) }
func Std_Math_cos(f float64) float64      { return rexmath.Cos(f) }
func Std_Math_tan(f float64) float64      { return rexmath.Tan(f) }
func Std_Math_asin(f float64) float64     { return rexmath.Asin(f) }
func Std_Math_acos(f float64) float64     { return rexmath.Acos(f) }
func Std_Math_atan(f float64) float64     { return rexmath.Atan(f) }
func Std_Math_atan2(y, x float64) float64 { return rexmath.Atan2(y, x) }
func Std_Math_log(f float64) float64      { return rexmath.Log(f) }
func Std_Math_exp(f float64) float64      { return rexmath.Exp(f) }

var Std_Math_pi = rexmath.Pi
var Std_Math_e = rexmath.E
