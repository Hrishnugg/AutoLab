package storage

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestFileURIFromPath(t *testing.T) {
	cases := []struct {
		name string
		path string
		want string
	}{
		{name: "unix absolute", path: "/data/artifacts/report.md", want: "file:///data/artifacts/report.md"},
		{name: "windows drive", path: `C:\data\artifacts\report.md`, want: "file:///C:/data/artifacts/report.md"},
		{name: "windows forward slashes", path: "C:/data/artifacts", want: "file:///C:/data/artifacts"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := FileURIFromPath(tc.path); got != tc.want {
				t.Fatalf("FileURIFromPath(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}

func TestPathFromFileURI(t *testing.T) {
	cases := []struct {
		name string
		uri  string
		want string
	}{
		{name: "canonical unix", uri: "file:///data/artifacts/report.md", want: filepath.FromSlash("/data/artifacts/report.md")},
		{name: "canonical windows", uri: "file:///C:/data/artifacts/report.md", want: filepath.FromSlash("C:/data/artifacts/report.md")},
		{name: "legacy windows backslashes", uri: `file://C:\data\artifacts\report.md`, want: `C:\data\artifacts\report.md`},
		{name: "legacy windows forward slashes", uri: "file://C:/data/artifacts", want: filepath.FromSlash("C:/data/artifacts")},
		{name: "legacy unix double slash", uri: "file:///data/x", want: filepath.FromSlash("/data/x")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := PathFromFileURI(tc.uri)
			if err != nil {
				t.Fatalf("PathFromFileURI(%q) returned error: %v", tc.uri, err)
			}
			if got != tc.want {
				t.Fatalf("PathFromFileURI(%q) = %q, want %q", tc.uri, got, tc.want)
			}
		})
	}
}

func TestPathFromFileURIRoundTrip(t *testing.T) {
	for _, path := range []string{
		filepath.FromSlash("/data/artifacts/report.md"),
		`C:\data\artifacts\report.md`,
	} {
		got, err := PathFromFileURI(FileURIFromPath(path))
		if err != nil {
			t.Fatalf("round trip for %q returned error: %v", path, err)
		}
		if filepath.ToSlash(got) != filepath.ToSlash(path) {
			t.Fatalf("round trip for %q produced %q", path, got)
		}
	}
}

func TestPathFromFileURIErrors(t *testing.T) {
	if _, err := PathFromFileURI("s3://bucket/key"); !errors.Is(err, ErrUnsupportedScheme) {
		t.Fatalf("expected ErrUnsupportedScheme for s3 uri, got %v", err)
	}
	if _, err := PathFromFileURI("not-a-uri"); !errors.Is(err, ErrUnsupportedScheme) {
		t.Fatalf("expected ErrUnsupportedScheme for bare string, got %v", err)
	}
	if _, err := PathFromFileURI("file://"); !errors.Is(err, ErrArtifactPathMissing) {
		t.Fatalf("expected ErrArtifactPathMissing for empty path, got %v", err)
	}
}
