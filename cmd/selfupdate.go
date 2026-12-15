package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// releasesURL is where this launcher's own releases are published.
var releasesURL = "https://github.com/alshlabs/dsh-portable/releases"

// selfUpdatedEnv is set when `dsh portable update` re-runs itself after replacing its
// binary, so the new binary goes straight to updating the harness.
const selfUpdatedEnv = "DSH_PORTABLE_SELF_UPDATED"

// selfUpdate replaces this executable with the latest GitHub release when that's newer
// than the running version. It reports whether the executable was replaced.
// Local builds (a prerelease version like 0.0.0-local) never update themselves.
func selfUpdate() (bool, error) {
	if os.Getenv(selfUpdatedEnv) != "" {
		return false, nil
	}
	if !isReleaseVersion(version) {
		fmt.Fprintf(os.Stderr, "dsh-portable %s is a local build, not updating it\n", version)
		return false, nil
	}

	latest, err := latestRelease()
	if err != nil {
		return false, err
	}
	if latest == "" || !newer(latest, version) {
		fmt.Fprintf(os.Stderr, "dsh-portable %s is up to date\n", version)
		return false, nil
	}

	exe, err := executable()
	if err != nil {
		return false, err
	}
	asset, err := assetName()
	if err != nil {
		return false, err
	}

	fmt.Fprintf(os.Stderr, "Updating dsh-portable %s -> %s\n", version, latest)
	dir := filepath.Dir(exe)
	// Download next to the executable, so the final rename stays on one filesystem
	archive, err := download(releasesURL+"/download/"+latest+"/"+asset, dir)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return false, fmt.Errorf("can't write to %s (an install shared between users needs: sudo dsh portable update): %w", dir, err)
		}
		return false, err
	}
	defer os.Remove(archive)

	newExe := exe + ".new"
	defer os.Remove(newExe)
	if err := extractBinary(archive, filepath.Base(exe), newExe); err != nil {
		return false, fmt.Errorf("extract %s: %w", asset, err)
	}
	if err := replaceExecutable(exe, newExe); err != nil {
		return false, err
	}
	return true, nil
}

// latestRelease returns the tag of the latest release, or "" if there are none yet.
// It reads where github.com/<repo>/releases/latest redirects to rather than calling
// the GitHub API, which limits unauthenticated clients to 60 requests an hour.
func latestRelease() (string, error) {
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	url := releasesURL + "/latest"
	resp, err := client.Head(url)
	if err != nil {
		return "", err
	}
	resp.Body.Close()

	location := resp.Header.Get("Location")
	if resp.StatusCode < 300 || resp.StatusCode > 399 || location == "" {
		return "", fmt.Errorf("HEAD %s: expected a redirect, got %s", url, resp.Status)
	}
	// .../releases/tag/<tag> when there is a release, .../releases when there are none
	dir, tag := path.Split(strings.TrimSuffix(location, "/"))
	if !strings.HasSuffix(dir, "/releases/tag/") {
		return "", nil
	}
	return tag, nil
}

// isReleaseVersion reports whether v is a plain MAJOR.MINOR.PATCH, as CI stamps release builds.
func isReleaseVersion(v string) bool {
	s, ok := parseSemver(v)
	return ok && s.pre == nil
}

// executable returns this program's path, with symlinks resolved so an update replaces
// the real file rather than a link to it.
func executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// assetName is the release file for this OS and CPU, as the release workflow names them.
func assetName() (string, error) {
	osName := map[string]string{"linux": "linux", "darwin": "macos", "windows": "windows"}[runtime.GOOS]
	if osName == "" {
		return "", fmt.Errorf("no dsh-portable release for %s", runtime.GOOS)
	}
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return "", fmt.Errorf("no dsh-portable release for %s", runtime.GOARCH)
	}
	return fmt.Sprintf("dsh-%s-%s.tar.gz", osName, runtime.GOARCH), nil
}

// extractBinary writes the archive's top-level file called name to dest, as an executable.
func extractBinary(archive, name, dest string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return fmt.Errorf("%s not found in the archive", name)
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeReg && strings.TrimPrefix(h.Name, "./") == name {
			return writeFile(dest, tr, 0o755)
		}
	}
}

// replaceExecutable moves newExe over exe. On Linux and macOS a running program's file
// can be replaced directly. Windows won't let a running .exe be overwritten or deleted,
// but it can be renamed, so the old one is moved aside and removed on a later start
// (see removeOldExecutable).
func replaceExecutable(exe, newExe string) error {
	if runtime.GOOS != "windows" {
		return os.Rename(newExe, exe)
	}
	old := exe + ".old"
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(newExe, exe); err != nil {
		os.Rename(old, exe)
		return err
	}
	return nil
}

// removeOldExecutable deletes the executable a Windows self-update moved aside.
func removeOldExecutable() {
	if runtime.GOOS != "windows" || os.Getenv(selfUpdatedEnv) != "" {
		return // the re-run straight after an update still has the old one open
	}
	if exe, err := executable(); err == nil {
		os.Remove(exe + ".old")
	}
}
