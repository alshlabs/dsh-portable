// dsh runs the DeepSeek Harness CLI with a portable Node.js and pnpm, forwarding all arguments.
//
// dsh is a standalone executable. Node.js, the harness and pnpm live in $DSH_PORTABLE_HOME,
// which defaults to a dsh_home folder next to the executable:
//
//	$DSH_PORTABLE_HOME/nodejs/bin/node                   (Windows: nodejs/node.exe)
//	$DSH_PORTABLE_HOME/nodejs/lib/node_modules/@deepseek-ai/dsh/lib/bin.js
//	$DSH_PORTABLE_HOME/nodejs/lib/node_modules/pnpm      (Windows: nodejs/node_modules/...)
//	$DSH_PORTABLE_HOME/npm-cache, $DSH_PORTABLE_HOME/pnpm/...
//
// On first start, when $DSH_PORTABLE_HOME/nodejs doesn't exist, dsh installs everything there.
// User config (profiles, credentials) stays in $DSH_HOME, which dsh itself defaults to ~/.dsh.
//
// `dsh portable <node|npm|pnpm> ...` runs the bundled tools directly,
// `dsh portable version` compares this launcher and the installed harness with their
// latest releases, and `dsh portable update [--force]` replaces this launcher with its
// latest GitHub release, then reinstalls the latest Node.js LTS, harness and pnpm
// (without --force, only when npm has a newer harness).
// Everything else goes to the harness, so `dsh update` would boot a profile named "update".
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// version is this portable launcher's own version (not the harness's). Release builds
// set it with -ldflags "-X main.version=1.2.3"; local builds keep the placeholder.
var version = "0.0.0-local"

const usage = "usage: dsh portable <node|npm|pnpm|version|update> [args...]"

func main() {
	home, err := portableHome()
	if err != nil {
		fail(err)
	}
	nodeDir := filepath.Join(home, "nodejs")
	args := os.Args[1:]

	// dsh starts pnpm (for `dsh plugin`) from PATH, so the bundled tools always come first.
	// pnpm 10+ only reads pnpm_config_* (not npm_config_* or XDG dirs), so its
	// machine-wide store, cache and state are pointed into the portable home explicitly.
	// Per-profile files (node_modules, lockfiles) still live under $DSH_HOME as normal.
	prependPath(nodeBinDir(nodeDir))
	setenv("npm_config_cache", filepath.Join(home, "npm-cache"))
	setenv("pnpm_config_store_dir", filepath.Join(home, "pnpm", "store"))
	setenv("pnpm_config_cache_dir", filepath.Join(home, "pnpm", "cache"))
	setenv("pnpm_config_state_dir", filepath.Join(home, "pnpm", "state"))
	setenv("pnpm_config_global_dir", filepath.Join(home, "pnpm", "global"))
	setenv("pnpm_config_global_bin_dir", filepath.Join(home, "pnpm", "global", "bin"))

	removeOldExecutable()

	portable := len(args) > 0 && args[0] == "portable"
	if portable && len(args) < 2 {
		fail(errors.New(usage))
	}

	// `dsh portable update` updates this launcher first, then re-runs the new binary
	// so the harness update below uses the new code. If the launcher can't update,
	// the harness is still updated, but the command fails at the end.
	var selfUpdateErr error
	if portable && args[1] == "update" {
		if len(args) > 3 || (len(args) == 3 && args[2] != "--force") {
			fail(errors.New("usage: dsh portable update [--force]"))
		}
		updated, err := selfUpdate()
		if err != nil {
			selfUpdateErr = fmt.Errorf("updating dsh-portable failed: %w", err)
			fmt.Fprintf(os.Stderr, "dsh: %v\n", selfUpdateErr)
		} else if updated {
			exe, err := executable()
			if err != nil {
				fail(err)
			}
			setenv(selfUpdatedEnv, "1")
			if err := run(exe, args); err != nil {
				fail(fmt.Errorf("run the updated %s: %w", exe, err))
			}
		}
	}

	// First start: install Node.js, the harness and pnpm, whatever the command
	freshInstall := false
	if _, err := os.Stat(nodeDir); errors.Is(err, fs.ErrNotExist) {
		if err := install(home, nodeDir); err != nil {
			fail(err)
		}
		freshInstall = true
	} else if err != nil {
		fail(err)
	}

	if portable && args[1] == "version" {
		if len(args) > 2 {
			fail(errors.New("usage: dsh portable version"))
		}
		if err := printVersion(nodeDir); err != nil {
			fail(err)
		}
		return
	}

	if portable && args[1] == "update" {
		force := len(args) == 3
		if !freshInstall { // a fresh install is already the latest
			if err := update(home, nodeDir, force); err != nil {
				fail(err)
			}
		}
		if selfUpdateErr != nil {
			fail(selfUpdateErr)
		}
		return
	}

	node := filepath.Join(nodeBinDir(nodeDir), "node")
	modules := nodeModulesDir(nodeDir)
	if runtime.GOOS == "windows" {
		node += ".exe"
	}
	entry := filepath.Join(modules, "@deepseek-ai", "dsh", "lib", "bin.js")

	// The node arguments to run; run only returns on failure.
	// npm and pnpm are started through their JS entry scripts, which are the same on
	// every OS (no .cmd shims on Windows).
	var nodeArgs []string
	switch {
	case portable && args[1] == "node":
		nodeArgs = args[2:]
	case portable && args[1] == "npm":
		nodeArgs = append([]string{filepath.Join(modules, "npm", "bin", "npm-cli.js")}, args[2:]...)
	case portable && args[1] == "pnpm":
		nodeArgs = append([]string{filepath.Join(modules, "pnpm", "bin", "pnpm.mjs")}, args[2:]...)
	case portable:
		fail(errors.New(usage))
	default:
		if _, err := os.Stat(entry); errors.Is(err, fs.ErrNotExist) {
			fail(fmt.Errorf("the harness is missing from %s, run `dsh portable update` or delete that folder to reinstall it", nodeDir))
		}
		nodeArgs = append([]string{entry}, args...)
	}

	if err := run(node, nodeArgs); err != nil {
		fail(fmt.Errorf("run %s: %w", node, err))
	}
}

// portableHome returns $DSH_PORTABLE_HOME, or dsh_home next to the executable.
// (Not $DSH_HOME: the harness uses that for user profiles.)
func portableHome() (string, error) {
	if home := os.Getenv("DSH_PORTABLE_HOME"); home != "" {
		return filepath.Abs(home)
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	// Resolve symlinks so ~/.local/bin/dsh -> ~/.local/dsh/dsh uses ~/.local/dsh/dsh_home
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(exe), "dsh_home"), nil
}

// nodeBinDir is where node, npm and global package commands live inside a Node.js install.
func nodeBinDir(nodeDir string) string {
	if runtime.GOOS == "windows" {
		return nodeDir
	}
	return filepath.Join(nodeDir, "bin")
}

// nodeModulesDir is where npm puts global packages: <prefix>/lib/node_modules,
// except on Windows where it's <prefix>/node_modules.
func nodeModulesDir(nodeDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(nodeDir, "node_modules")
	}
	return filepath.Join(nodeDir, "lib", "node_modules")
}

func prependPath(dir string) {
	setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func setenv(key, value string) {
	if err := os.Setenv(key, value); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "dsh:", err)
	os.Exit(1)
}
