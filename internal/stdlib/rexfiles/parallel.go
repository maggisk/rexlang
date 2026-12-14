//go:build ignore

package main

import rexruntime "runtime"

var Std_Parallel_numCPU = int64(rexruntime.NumCPU())
