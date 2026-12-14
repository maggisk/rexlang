//go:build ignore

package main

// Std_Result_try runs a function and catches a division or modulo by zero in it. It returns the Result
// itself, because the error is no String.
func Std_Result_try(f any) (result any) {
	defer func() {
		switch r := recover(); r {
		case nil:
		case any(rexDivisionByZero):
			result = Rex_Result_Err{F0: Rex_RuntimeError_DivisionByZero{}}
		case any(rexModuloByZero):
			result = Rex_Result_Err{F0: Rex_RuntimeError_ModuloByZero{}}
		default:
			panic(r)
		}
	}()
	return Rex_Result_Ok{F0: f.(func(any) any)(nil)}
}
