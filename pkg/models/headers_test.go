package models_test

import (
	"testing"

	"github.com/grafana/grafana-infinity-datasource/pkg/models"
	"github.com/stretchr/testify/assert"
)

func TestIsSensitiveHeader(t *testing.T) {
	tests := []struct {
		name      string
		headerKey string
		want      bool
	}{
		{name: "Content-Length is sensitive", headerKey: "Content-Length", want: true},
		{name: "content-length lowercase is sensitive", headerKey: "content-length", want: true},
		{name: "CONTENT-LENGTH uppercase is sensitive", headerKey: "CONTENT-LENGTH", want: true},
		{name: "Host is sensitive", headerKey: "Host", want: true},
		{name: "Transfer-Encoding is sensitive", headerKey: "Transfer-Encoding", want: true},
		{name: "Connection is sensitive", headerKey: "Connection", want: true},
		{name: "Keep-Alive is sensitive", headerKey: "Keep-Alive", want: true},
		{name: "Upgrade is sensitive", headerKey: "Upgrade", want: true},
		{name: "Proxy-Authorization is sensitive", headerKey: "Proxy-Authorization", want: true},
		{name: "Te is sensitive", headerKey: "Te", want: true},
		{name: "Trailer is sensitive", headerKey: "Trailer", want: true},
		{name: "X-Forwarded-For is sensitive", headerKey: "X-Forwarded-For", want: true},
		{name: "Expect is sensitive", headerKey: "Expect", want: true},
		{name: "Content-Length with spaces is sensitive", headerKey: "  Content-Length  ", want: true},
		{name: "Accept is not sensitive", headerKey: "Accept", want: false},
		{name: "Content-Type is not sensitive", headerKey: "Content-Type", want: false},
		{name: "Authorization is not sensitive", headerKey: "Authorization", want: false},
		{name: "X-Custom-Header is not sensitive", headerKey: "X-Custom-Header", want: false},
		{name: "empty string is not sensitive", headerKey: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, models.IsSensitiveHeader(tt.headerKey))
		})
	}
}

func TestValidateQueryHeaderValues(t *testing.T) {
	acceptRule := []models.AllowedHeaderValues{{Name: "Accept", Values: []string{"application/json", "text/*"}}}
	regexRule := []models.AllowedHeaderValues{{Name: "Accept", Values: []string{`/application\/vnd\.example\.v\d+\+json/`, "/application/(json|xml)/"}}}
	tests := []struct {
		name    string
		headers []models.URLOptionKeyValuePair
		rules   []models.AllowedHeaderValues
		wantErr bool
	}{
		{name: "no rules allows anything", headers: []models.URLOptionKeyValuePair{{Key: "Accept", Value: "foo/bar"}}},
		{name: "exact match", headers: []models.URLOptionKeyValuePair{{Key: "Accept", Value: "application/json"}}, rules: acceptRule},
		{name: "case-insensitive name and value", headers: []models.URLOptionKeyValuePair{{Key: "accept", Value: " Application/JSON "}}, rules: acceptRule},
		{name: "wildcard match", headers: []models.URLOptionKeyValuePair{{Key: "Accept", Value: "text/csv"}}, rules: acceptRule},
		{name: "value not allowed", headers: []models.URLOptionKeyValuePair{{Key: "Accept", Value: "application/xml"}}, rules: acceptRule, wantErr: true},
		{name: "partial match is not allowed", headers: []models.URLOptionKeyValuePair{{Key: "Accept", Value: "application/json;q=0.9"}}, rules: acceptRule, wantErr: true},
		{name: "regex metacharacters are literal", headers: []models.URLOptionKeyValuePair{{Key: "Accept", Value: "applicationXjson"}}, rules: []models.AllowedHeaderValues{{Name: "Accept", Values: []string{"application.json"}}}, wantErr: true},
		{name: "headers without a rule are not checked", headers: []models.URLOptionKeyValuePair{{Key: "X-Foo", Value: "anything"}}, rules: acceptRule},
		{name: "rule with no values blocks the header", headers: []models.URLOptionKeyValuePair{{Key: "X-Foo", Value: "anything"}}, rules: []models.AllowedHeaderValues{{Name: "X-Foo"}}, wantErr: true},
		{name: "regex match", headers: []models.URLOptionKeyValuePair{{Key: "Accept", Value: "application/vnd.example.v12+json"}}, rules: regexRule},
		{name: "regex is case-insensitive", headers: []models.URLOptionKeyValuePair{{Key: "Accept", Value: "APPLICATION/XML"}}, rules: regexRule},
		{name: "regex is anchored at the end", headers: []models.URLOptionKeyValuePair{{Key: "Accept", Value: "application/xml, text/html"}}, rules: regexRule, wantErr: true},
		{name: "regex is anchored at the start", headers: []models.URLOptionKeyValuePair{{Key: "Accept", Value: "text/html, application/xml"}}, rules: regexRule, wantErr: true},
		{name: "regex alternation is anchored as a whole", headers: []models.URLOptionKeyValuePair{{Key: "Accept", Value: "application/json-evil"}}, rules: []models.AllowedHeaderValues{{Name: "Accept", Values: []string{"/application/json|text/csv/"}}}, wantErr: true},
		{name: "regex: prefix match", headers: []models.URLOptionKeyValuePair{{Key: "Accept", Value: "text/csv"}}, rules: []models.AllowedHeaderValues{{Name: "Accept", Values: []string{"regex:text/(csv|plain)"}}}},
		{name: "regex mismatch", headers: []models.URLOptionKeyValuePair{{Key: "Accept", Value: "application/vnd.example.vx+json"}}, rules: regexRule, wantErr: true},
		{name: "bare star allows anything", headers: []models.URLOptionKeyValuePair{{Key: "Accept", Value: "application/xml, text/plain"}}, rules: []models.AllowedHeaderValues{{Name: "Accept", Values: []string{"*"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := models.ValidateQueryHeaderValues(tt.headers, tt.rules)
			if tt.wantErr {
				assert.ErrorIs(t, err, models.ErrHeaderValueNotAllowed)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestValidateAllowedHeaderValuesConfig(t *testing.T) {
	assert.NoError(t, models.ValidateAllowedHeaderValuesConfig([]models.AllowedHeaderValues{{Name: "Accept", Values: []string{"application/json"}}}))
	assert.Error(t, models.ValidateAllowedHeaderValuesConfig([]models.AllowedHeaderValues{{Name: " ", Values: []string{"application/json"}}}))
	assert.NoError(t, models.ValidateAllowedHeaderValuesConfig([]models.AllowedHeaderValues{{Name: "Accept", Values: []string{"/application/(json|xml)/"}}}))
	assert.Error(t, models.ValidateAllowedHeaderValuesConfig([]models.AllowedHeaderValues{{Name: "Accept", Values: []string{"/application/(json/"}}}))
	assert.NoError(t, models.ValidateAllowedHeaderValuesConfig([]models.AllowedHeaderValues{{Name: "Accept", Values: []string{"application/(json"}}}), "non-regex values are literal")
}
