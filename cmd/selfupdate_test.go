package main

import (
	"archive/tar"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLatestRelease(t *testing.T) {
	tests := []struct {
		name     string
		location string // "" means no redirect
		want     string
		wantErr  bool
	}{
		{"release", "/alshlabs/dsh-portable/releases/tag/0.0.7", "0.0.7", false},
		{"absolute URL", "https://github.com/alshlabs/dsh-portable/releases/tag/1.2.3", "1.2.3", false},
		{"no releases", "/alshlabs/dsh-portable/releases", "", false},
		{"not a redirect", "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/releases/latest" {
					http.NotFound(w, r)
					return
				}
				if tt.location == "" {
					w.WriteHeader(http.StatusOK)
					return
				}
				http.Redirect(w, r, tt.location, http.StatusFound)
			}))
			defer srv.Close()
			defer func(u string) { releasesURL = u }(releasesURL)
			releasesURL = srv.URL + "/releases"

			got, err := latestRelease()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestExtractBinary(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "a.tar.gz")
	writeTarGz(t, archive, map[string]string{"README": "no", "dsh": "binary"})

	dest := filepath.Join(dir, "out")
	if err := extractBinary(archive, "dsh", dest); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dest)
	if err != nil || string(data) != "binary" {
		t.Fatalf("got %q, %v", data, err)
	}
	if err := extractBinary(archive, "dsh.exe", filepath.Join(dir, "out2")); err == nil {
		t.Error("expected an error for a missing entry")
	}
}

func TestIsReleaseVersion(t *testing.T) {
	for v, want := range map[string]bool{"0.0.1": true, "1.20.3": true, "0.0.0-local": false, "v1.0.0": true, "x": false} {
		if got := isReleaseVersion(v); got != want {
			t.Errorf("isReleaseVersion(%q) = %v, want %v", v, got, want)
		}
	}
}

func writeTarGz(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
}
