package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const harnessPackage = "@deepseek-ai/dsh"

// printVersion prints this launcher's version and the installed harness version,
// each with its latest release (GitHub for the launcher, npm for the harness).
func printVersion(nodeDir string) error {
	installed, err := installedVersion(nodeDir)
	if err != nil {
		return err
	}
	latest, err := latestVersion(nodeDir)
	if err != nil {
		return err
	}
	updatable := newer(latest, installed)

	// The launcher's check only informs, so a failed one doesn't fail the command
	portableLatest := "unknown"
	switch tag, err := latestRelease(); {
	case err != nil:
		fmt.Fprintf(os.Stderr, "dsh: checking for dsh-portable releases: %v\n", err)
	case tag == "":
		portableLatest = "none released"
	default:
		portableLatest = tag
		updatable = updatable || (isReleaseVersion(version) && newer(tag, version))
	}

	fmt.Printf("dsh-portable  %-12s latest %s\n", version, portableLatest)
	fmt.Printf("dsh           %-12s latest %s\n", installed, latest)
	if updatable {
		fmt.Println("An update is available, run `dsh portable update` to install it.")
	} else {
		fmt.Println("Up to date.")
	}
	return nil
}

// update reinstalls everything when npm has a newer harness than the installed one,
// or always when force is set. A harness that can't be read counts as out of date,
// so a broken install gets repaired.
func update(home, nodeDir string, force bool) error {
	if !force {
		latest, err := latestVersion(nodeDir)
		if err != nil {
			return err
		}
		installed, err := installedVersion(nodeDir)
		if err == nil && !newer(latest, installed) {
			fmt.Fprintf(os.Stderr, "dsh %s is up to date (use --force to reinstall anyway)\n", installed)
			return nil
		}
		if err == nil {
			fmt.Fprintf(os.Stderr, "Updating dsh %s -> %s\n", installed, latest)
		} else {
			fmt.Fprintf(os.Stderr, "Installed dsh is unreadable (%v), reinstalling %s\n", err, latest)
		}
	}
	return install(home, nodeDir)
}

// installedVersion reads the version from the installed harness's package.json.
func installedVersion(nodeDir string) (string, error) {
	path := filepath.Join(nodeModulesDir(nodeDir), "@deepseek-ai", "dsh", "package.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	if pkg.Version == "" {
		return "", fmt.Errorf("no version in %s", path)
	}
	return pkg.Version, nil
}

// latestVersion asks the bundled npm for the harness version that `npm install` would
// get (its "latest" tag), so it follows the same registry settings as the install.
func latestVersion(nodeDir string) (string, error) {
	bin := nodeBinDir(nodeDir)
	name := filepath.Join(bin, "npm")
	if runtime.GOOS == "windows" {
		name += ".cmd"
	}
	cmd := exec.Command(name, "view", harnessPackage, "version")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("npm view %s version: %w", harnessPackage, err)
	}
	latest := strings.TrimSpace(string(out))
	if latest == "" {
		return "", fmt.Errorf("npm view %s version: no version returned", harnessPackage)
	}
	return latest, nil
}

// newer reports whether version a is newer than b by semver precedence
// (so 0.3.0 is newer than 0.3.0-rc.2). If either doesn't parse, any difference counts as newer.
func newer(a, b string) bool {
	va, okA := parseSemver(a)
	vb, okB := parseSemver(b)
	if !okA || !okB {
		return a != b
	}
	for i := range 3 {
		if va.core[i] != vb.core[i] {
			return va.core[i] > vb.core[i]
		}
	}
	return comparePrerelease(va.pre, vb.pre) > 0
}

type semver struct {
	core [3]int
	pre  []string // nil for a release
}

func parseSemver(s string) (semver, bool) {
	s = strings.TrimPrefix(s, "v")
	s, _, _ = strings.Cut(s, "+") // build metadata doesn't affect precedence
	core, pre, hasPre := strings.Cut(s, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	var v semver
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return semver{}, false
		}
		v.core[i] = n
	}
	if hasPre {
		if pre == "" {
			return semver{}, false
		}
		v.pre = strings.Split(pre, ".")
	}
	return v, true
}

// comparePrerelease returns -1, 0 or 1. A release (nil) ranks above any prerelease;
// numeric identifiers compare as numbers and rank below alphanumeric ones; when one
// list is a prefix of the other, the shorter ranks lower.
func comparePrerelease(a, b []string) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	for i := 0; i < len(a) && i < len(b); i++ {
		na, errA := strconv.Atoi(a[i])
		nb, errB := strconv.Atoi(b[i])
		switch {
		case errA == nil && errB == nil:
			if na != nb {
				return cmpInt(na, nb)
			}
		case errA == nil:
			return -1
		case errB == nil:
			return 1
		default:
			if c := strings.Compare(a[i], b[i]); c != 0 {
				return c
			}
		}
	}
	return cmpInt(len(a), len(b))
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
