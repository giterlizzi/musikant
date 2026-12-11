//go:build !windows

package main

import "os"

// enableVT does nothing: outside Windows terminals read escape sequences.
func enableVT(*os.File) error { return nil }
