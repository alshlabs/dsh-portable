//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
)

// run starts node as a child (Windows has no exec) and exits with its code.
// It only returns on failure to start.
func run(node string, args []string) error {
	cmd := exec.Command(node, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	// Ctrl+C reaches node through the shared console; don't let it kill us first
	signal.Ignore(os.Interrupt)

	err := cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		os.Exit(exitErr.ExitCode())
	}
	if err != nil {
		return err
	}
	os.Exit(0)
	return nil
}
