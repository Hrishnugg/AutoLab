package storage

import (
	"fmt"
	"path/filepath"
	"strings"
)

// FileURIFromPath renders an absolute filesystem path as a file:// URI.
//
//	Unix:    /data/x   -> file:///data/x   (identical to the legacy format)
//	Windows: C:\data\x -> file:///C:/data/x
func FileURIFromPath(path string) string {
	slashed := filepath.ToSlash(path)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	return "file://" + slashed
}

// PathFromFileURI resolves a file:// URI back to a native filesystem path.
// It deliberately avoids url.Parse, which rejects Windows drive letters
// ("file://C:\x" parses as host "c" with an invalid port). Accepts the
// canonical form plus legacy forms already persisted in the database:
// file:///data/x, file:///C:/data/x, file://C:/data/x, file://C:\data\x.
func PathFromFileURI(uri string) (string, error) {
	trimmed := strings.TrimSpace(uri)
	rest, ok := strings.CutPrefix(trimmed, "file://")
	if !ok {
		scheme, _, found := strings.Cut(trimmed, "://")
		if !found {
			scheme = ""
		}
		return "", fmt.Errorf("%w %q", ErrUnsupportedScheme, scheme)
	}
	// Strip the slash in front of a Windows drive letter: /C:/data -> C:/data.
	if len(rest) >= 3 && rest[0] == '/' && rest[2] == ':' && isASCIILetter(rest[1]) {
		rest = rest[1:]
	}
	if strings.TrimSpace(rest) == "" {
		return "", ErrArtifactPathMissing
	}
	return filepath.FromSlash(rest), nil
}

func isASCIILetter(b byte) bool {
	return ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}
