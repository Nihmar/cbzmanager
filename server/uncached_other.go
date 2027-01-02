//go:build !linux

package main

import "os"

// ponytail: only Linux has a simple way; elsewhere the check may read memory.
func uncached(*os.File) {}
