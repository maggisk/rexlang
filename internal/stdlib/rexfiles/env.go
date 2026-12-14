//go:build ignore

package main

import rexos "os"

func Std_Env_getEnv(name string) *string {
	val, ok := rexos.LookupEnv(name)
	if !ok {
		return nil
	}
	return &val
}

func Std_Env_getEnvOr(name, def string) string {
	val, ok := rexos.LookupEnv(name)
	if !ok {
		return def
	}
	return val
}
