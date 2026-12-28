package models

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// SensitiveHeaders is the list of HTTP headers that users must not override
// via custom header configuration. These are transport-level or hop-by-hop
// headers whose values are controlled by the HTTP stack; allowing arbitrary
// values could lead to request-smuggling or other abuse.
var SensitiveHeaders = []string{
	"Content-Length",
	"Host",
	"Transfer-Encoding",
	"Connection",
	"Keep-Alive",
	"Upgrade",
	"Proxy-Authorization",
	"Proxy-Connection",
	"Te",
	"Trailer",
	"Proxy-Authenticate",
	"WWW-Authenticate",
	"Http2-Settings",
	"Alternate-Protocol",
	"Alt-Svc",
	"X-Forwarded-For",
	"X-Forwarded-Host",
	"X-Forwarded-Proto",
	"Forwarded",
	"Via",
	"Expect",
}

// IsSensitiveHeader returns true when headerKey matches a header that must
// not be set by users through custom header configuration. The comparison
// is case-insensitive and leading/trailing whitespace is trimmed.
func IsSensitiveHeader(headerKey string) bool {
	trimmed := strings.TrimSpace(headerKey)
	for _, h := range SensitiveHeaders {
		if strings.EqualFold(trimmed, h) {
			return true
		}
	}
	return false
}

// AllowedHeaderValues restricts the values a query (dashboard) may send for a
// given header. Header name matching is case-insensitive. Each entry in Values
// is matched case-insensitively against the whole (trimmed) header value and
// may contain `*` wildcards matching any characters, e.g. "application/*".
// A value wrapped in slashes, e.g. `/application\/(json|xml)/`, or prefixed with
// `regex:` is treated as a Go (RE2) regular expression instead. Regexes are implicitly anchored so they
// must match the whole header value, and are case-insensitive.
type AllowedHeaderValues struct {
	Name   string   `json:"name"`
	Values []string `json:"values,omitempty"`
}

// ValidateAllowedHeaderValuesConfig checks the admin supplied rules are well formed.
func ValidateAllowedHeaderValuesConfig(rules []AllowedHeaderValues) error {
	for _, rule := range rules {
		if strings.TrimSpace(rule.Name) == "" {
			return errors.New("invalid allowed header values config: header name is empty")
		}
		for _, pattern := range rule.Values {
			if _, err := compileAllowedPattern(pattern, true, true); err != nil {
				return fmt.Errorf("invalid allowed header values config: bad regex %q for header %q: %w", pattern, rule.Name, err)
			}
		}
	}
	return nil
}

// ValidateQueryHeaderValues returns an error when a query header has a rule in
// rules and its value matches none of the rule's allowed values. Headers with
// no matching rule are not checked. A rule with no values blocks the header.
func ValidateQueryHeaderValues(headers []URLOptionKeyValuePair, rules []AllowedHeaderValues) error {
	if len(rules) == 0 {
		return nil
	}
	for _, header := range headers {
		key := strings.TrimSpace(header.Key)
		if key == "" {
			continue
		}
		for _, rule := range rules {
			if !strings.EqualFold(key, strings.TrimSpace(rule.Name)) {
				continue
			}
			if !headerValueAllowed(header.Value, rule.Values) {
				return fmt.Errorf("%w: value %q is not allowed for header %q", ErrHeaderValueNotAllowed, header.Value, key)
			}
		}
	}
	return nil
}

func headerValueAllowed(value string, allowed []string) bool {
	v := strings.TrimSpace(value)
	for _, pattern := range allowed {
		re, err := compileAllowedPattern(pattern, true, true)
		if err == nil && re.MatchString(v) {
			return true
		}
	}
	return false
}

// regexPatternPrefix marks an allow-list entry as a regular expression.
const regexPatternPrefix = "regex:"

// compileAllowedPattern turns an allow-list entry into an anchored regexp that
// must match the whole input. `regex:expr` (and `/expr/` when slashRegex is set)
// is used as a regex as-is; anything else is a literal where `*` matches any
// sequence of characters (including none).
func compileAllowedPattern(pattern string, slashRegex bool, caseInsensitive bool) (*regexp.Regexp, error) {
	p := strings.TrimSpace(pattern)
	var expr string
	if strings.HasPrefix(p, regexPatternPrefix) {
		expr = strings.TrimPrefix(p, regexPatternPrefix)
	} else if slashRegex && len(p) >= 2 && strings.HasPrefix(p, "/") && strings.HasSuffix(p, "/") {
		expr = p[1 : len(p)-1]
	} else {
		parts := strings.Split(p, "*")
		for i, part := range parts {
			parts[i] = regexp.QuoteMeta(part)
		}
		expr = strings.Join(parts, ".*")
	}
	flags := "(?s)"
	if caseInsensitive {
		flags = "(?is)"
	}
	return regexp.Compile(flags + "^(?:" + expr + ")$")
}
