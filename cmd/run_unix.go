//go:build !windows

package main

import (
	"os"
	"syscall"
)

// run replaces this process with node, like `exec` in the shell script, so
// signals, the terminal and the exit code all belong to node directly.
// It only returns on failure.
func run(node string, args []string) error {
	return syscall.Exec(node, append([]string{node}, args...), os.Environ())
}
