package models_test

import (
	"net/url"
	"testing"

	"github.com/grafana/grafana-infinity-datasource/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateRequestPath(t *testing.T) {
	allowed := []string{"/api/v1/reports", "/api/v1/reports/*", "regex:/api/v[0-9]+/status"}
	tests := []struct {
		name    string
		url     string
		allowed []string
		wantErr bool
	}{
		{name: "no allowed paths allows anything", url: "https://example.com/admin"},
		{name: "exact literal", url: "https://example.com/api/v1/reports", allowed: allowed},
		{name: "glob below prefix", url: "https://example.com/api/v1/reports/2024/q1", allowed: allowed},
		{name: "query string is ignored", url: "https://example.com/api/v1/reports?x=/admin", allowed: allowed},
		{name: "regex match", url: "https://example.com/api/v12/status", allowed: allowed},
		{name: "regex is anchored", url: "https://example.com/api/v1/status/extra", allowed: allowed, wantErr: true},
		{name: "regex mismatch", url: "https://example.com/api/vx/status", allowed: allowed, wantErr: true},
		{name: "other path rejected", url: "https://example.com/admin", allowed: allowed, wantErr: true},
		{name: "literal prefix without separator rejected", url: "https://example.com/api/v1/reports-internal", allowed: allowed, wantErr: true},
		{name: "paths are case-sensitive", url: "https://example.com/API/v1/reports", allowed: allowed, wantErr: true},
		{name: "empty path is root", url: "https://example.com", allowed: []string{"/"}},
		{name: "dot-dot traversal rejected", url: "https://example.com/api/v1/reports/../../admin", allowed: allowed, wantErr: true},
		{name: "encoded dot-dot rejected", url: "https://example.com/api/v1/reports/%2e%2e/%2E%2E/admin", allowed: allowed, wantErr: true},
		{name: "single dot segment rejected", url: "https://example.com/api/v1/reports/./x", allowed: allowed, wantErr: true},
		{name: "encoded backslash rejected", url: "https://example.com/api/v1/reports/..%5cadmin", allowed: allowed, wantErr: true},
		{name: "encoded slash is decoded before matching", url: "https://example.com/api%2Fv1%2Freports", allowed: allowed},
		{name: "dots inside a segment are fine", url: "https://example.com/api/v1/reports/file..json", allowed: allowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, err := url.Parse(tt.url)
			require.NoError(t, err)
			err = models.ValidateRequestPath(u, tt.allowed)
			if tt.wantErr {
				assert.ErrorIs(t, err, models.ErrPathNotAllowed)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestValidateAllowedPathsConfig(t *testing.T) {
	assert.NoError(t, models.ValidateAllowedPathsConfig([]string{"/api/*", "regex:/api/v[0-9]+"}))
	assert.NoError(t, models.ValidateAllowedPathsConfig([]string{"/api/(v1/"}), "non-regex paths are literal")
	assert.Error(t, models.ValidateAllowedPathsConfig([]string{"regex:/api/(v1"}))
	assert.Error(t, models.ValidateAllowedPathsConfig([]string{" "}))
}
