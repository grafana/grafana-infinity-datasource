package models

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ValidateAllowedPathsConfig checks the admin supplied path allow-list is well formed.
func ValidateAllowedPathsConfig(allowedPaths []string) error {
	for _, pattern := range allowedPaths {
		if strings.TrimSpace(pattern) == "" {
			return errors.New("invalid allowed paths config: empty path")
		}
		if _, err := compileAllowedPattern(pattern, false, false); err != nil {
			return fmt.Errorf("invalid allowed paths config: bad regex %q: %w", pattern, err)
		}
	}
	return nil
}

// ValidateRequestPath returns an error when allowedPaths is non-empty and the
// URL's path is not allowed. The path is percent-decoded before matching, and
// paths with `.` / `..` segments or backslashes are always rejected so they
// can't be used to escape an allowed prefix. Matching is case-sensitive and
// must cover the whole path; the query string is ignored.
//
// Each entry is a literal path where `*` matches any characters (including
// `/`), e.g. `/api/v1/reports/*`, or a regex prefixed with `regex:`, e.g.
// `regex:/api/v[0-9]+/reports(/.*)?`.
func ValidateRequestPath(u *url.URL, allowedPaths []string) error {
	if len(allowedPaths) == 0 {
		return nil
	}
	if u == nil {
		return ErrPathNotAllowed
	}
	path, err := url.PathUnescape(u.EscapedPath())
	if err != nil {
		return fmt.Errorf("%w: invalid path encoding", ErrPathNotAllowed)
	}
	if path == "" {
		path = "/"
	}
	if strings.Contains(path, `\`) {
		return fmt.Errorf("%w: path %q contains a backslash", ErrPathNotAllowed, path)
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." {
			return fmt.Errorf("%w: path %q contains a relative segment", ErrPathNotAllowed, path)
		}
	}
	for _, pattern := range allowedPaths {
		re, err := compileAllowedPattern(pattern, false, false)
		if err == nil && re.MatchString(path) {
			return nil
		}
	}
	return fmt.Errorf("%w: %q", ErrPathNotAllowed, path)
}
