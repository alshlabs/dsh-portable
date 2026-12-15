package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Packages installed globally into the bundled Node.js. The harness runs pnpm (from PATH)
// to manage profile plugins, so pnpm is bundled rather than taken from the system.
var packages = []string{"@deepseek-ai/dsh", "pnpm"}

// Packages whose install scripts may run: native modules the harness needs, and pnpm,
// which swaps in its native binary.
const allowScripts = "@deepseek-ai/dsh-subprocess-local,koffi,node-pty,protobufjs,pnpm"

// install downloads the latest Node.js LTS into nodeDir and installs the harness and
// pnpm globally into it, replacing any install already there.
//
// Everything happens in a staging directory that replaces nodeDir only once it all
// succeeded, so a failed install or update never leaves a half-finished nodeDir behind
// (and a failed update keeps the old one working). npm's command links are relative,
// so the install still works after the rename.
func install(home, nodeDir string) error {
	platform, arch, ext, err := nodeTarget()
	if err != nil {
		return err
	}

	nodeVersion, err := latestNodeLTS()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(home, 0o755); err != nil {
		return err
	}
	staging := nodeDir + ".partial"
	if err := os.RemoveAll(staging); err != nil {
		return err
	}
	defer os.RemoveAll(staging)

	url := fmt.Sprintf("https://nodejs.org/download/release/%s/node-%s-%s-%s.%s", nodeVersion, nodeVersion, platform, arch, ext)
	fmt.Fprintf(os.Stderr, "Downloading Node.js %s (%s-%s)\n", nodeVersion, platform, arch)
	archive, err := download(url, home)
	if err != nil {
		return err
	}
	defer os.Remove(archive)

	if ext == "zip" {
		err = extractZip(archive, staging)
	} else {
		err = extractTarGz(archive, staging)
	}
	if err != nil {
		return fmt.Errorf("extract Node.js: %w", err)
	}

	installArgs := append([]string{"install", "-g", "--allow-scripts=" + allowScripts}, packages...)
	if err := npm(staging, installArgs...); err != nil {
		return err
	}

	// Swap in the new install. The old one is moved aside rather than deleted first,
	// so it can be put back if the rename fails.
	old := nodeDir + ".old"
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	if err := os.Rename(nodeDir, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(staging, nodeDir); err != nil {
		os.Rename(old, nodeDir)
		return err
	}
	return os.RemoveAll(old)
}

// nodeTarget maps this build's OS and CPU to the names used in Node.js download URLs.
func nodeTarget() (platform, arch, ext string, err error) {
	switch runtime.GOOS {
	case "linux", "darwin":
		platform, ext = runtime.GOOS, "tar.gz"
	case "windows":
		platform, ext = "win", "zip"
	default:
		return "", "", "", fmt.Errorf("unsupported OS: %s", runtime.GOOS)
	}
	switch runtime.GOARCH {
	case "amd64":
		arch = "x64"
	case "arm64":
		arch = "arm64"
	default:
		return "", "", "", fmt.Errorf("unsupported architecture: %s", runtime.GOARCH)
	}
	return platform, arch, ext, nil
}

// latestNodeLTS returns the newest version in index.tab whose LTS column (the 10th) isn't "-".
func latestNodeLTS() (string, error) {
	resp, err := get("https://nodejs.org/dist/index.tab")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	scanner := bufio.NewScanner(resp.Body)
	scanner.Scan() // header
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), "\t")
		if len(fields) >= 10 && fields[9] != "-" {
			return fields[0], nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("failed to determine latest Node.js LTS version")
}

// npm runs the npm of the Node.js install in nodeDir, with that install first on PATH.
func npm(nodeDir string, args ...string) error {
	bin := nodeBinDir(nodeDir)
	name := filepath.Join(bin, "npm")
	if runtime.GOOS == "windows" {
		name += ".cmd"
	}

	fmt.Fprintln(os.Stderr, "npm", strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	// stdout goes to stderr too, so first-start install output doesn't mix into the command's own output
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stderr, os.Stderr
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("npm %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

func get(url string) (*http.Response, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return resp, nil
}

// download saves url to a temporary file in dir and returns its path.
func download(url, dir string) (string, error) {
	resp, err := get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	f, err := os.CreateTemp(dir, "node-*.download")
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", fmt.Errorf("download %s: %w", url, err)
	}
	return f.Name(), nil
}

// extractTarGz extracts a .tar.gz into dest, dropping the archive's top-level folder
// (like tar --strip-components=1).
func extractTarGz(archive, dest string) error {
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
			return nil
		}
		if err != nil {
			return err
		}
		target, ok, err := stripTarget(dest, h.Name)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}

		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(target, 0o755)
		case tar.TypeReg:
			err = writeFile(target, tr, h.FileInfo().Mode().Perm())
		case tar.TypeSymlink:
			if err = os.MkdirAll(filepath.Dir(target), 0o755); err == nil {
				err = os.Symlink(h.Linkname, target)
			}
		case tar.TypeLink:
			var source string
			if source, ok, err = stripTarget(dest, h.Linkname); err == nil && ok {
				if err = os.MkdirAll(filepath.Dir(target), 0o755); err == nil {
					err = os.Link(source, target)
				}
			}
		}
		if err != nil {
			return err
		}
	}
}

// extractZip extracts a .zip into dest, dropping the archive's top-level folder.
func extractZip(archive, dest string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, zf := range r.File {
		target, ok, err := stripTarget(dest, zf.Name)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if zf.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		err = writeFile(target, rc, zf.Mode().Perm())
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// stripTarget drops the first path component of an archive entry and joins the rest
// onto dest. ok is false for the top-level folder itself. Entries that would land
// outside dest are rejected.
func stripTarget(dest, name string) (target string, ok bool, err error) {
	_, rest, found := strings.Cut(strings.TrimPrefix(name, "./"), "/")
	if !found || rest == "" {
		return "", false, nil
	}
	target = filepath.Join(dest, filepath.FromSlash(rest))
	if rel, err := filepath.Rel(dest, target); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false, fmt.Errorf("archive entry outside destination: %s", name)
	}
	return target, true, nil
}

func writeFile(path string, r io.Reader, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
