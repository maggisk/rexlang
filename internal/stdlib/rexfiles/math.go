//go:build ignore

package main

import rexmath "math"

func Std_Math_toFloat(i int64) float64  { return float64(i) }
func Std_Math_round(f float64) int64    { return int64(rexmath.Round(f)) }
func Std_Math_floor(f float64) int64    { return int64(rexmath.Floor(f)) }
func Std_Math_ceiling(f float64) int64  { return int64(rexmath.Ceil(f)) }
func Std_Math_truncate(f float64) int64 { return int64(f) }
func Std_Math_sqrt(f float64) float64   { return rexmath.Sqrt(f) }

func Std_Math_pow(x, y any) float64 {
	var xf, yf float64
	switch v := x.(type) {
	case int64:
		xf = float64(v)
	case float64:
		xf = v
	}
	switch v := y.(type) {
	case int64:
		yf = float64(v)
	case float64:
		yf = v
	}
	return rexmath.Pow(xf, yf)
}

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
