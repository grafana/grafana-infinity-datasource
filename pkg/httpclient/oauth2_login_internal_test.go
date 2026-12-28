package httpclient

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseLoginResponse(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		path        string
		wantToken   string
		wantExpires int
		wantErr     string
	}{
		{name: "bare json string (Xray Cloud)", body: `"abc.def.ghi"`, wantToken: "abc.def.ghi"},
		{name: "bare json string with whitespace", body: " \n\"abc\"\n ", wantToken: "abc"},
		{name: "standard oauth2 object", body: `{"access_token":"abc","token_type":"Bearer","expires_in":300}`, wantToken: "abc", wantExpires: 300},
		{name: "expires_in as a string", body: `{"access_token":"abc","expires_in":"60"}`, wantToken: "abc", wantExpires: 60},
		{name: "plain text body", body: "abc\n", wantToken: "abc"},
		{name: "token path in an object", body: `{"data":{"token":"abc"}}`, path: "data.token", wantToken: "abc"},
		{name: "token path into an array", body: `{"items":[{"t":"x"},{"t":"abc"}]}`, path: "items.1.t", wantToken: "abc"},
		{name: "token path with expires_in", body: `{"token":"abc","expires_in":90}`, path: "token", wantToken: "abc", wantExpires: 90},
		{name: "token path not found", body: `{"data":{}}`, path: "data.token", wantErr: "was not found"},
		{name: "token path on text", body: "abc", path: "token", wantErr: "not JSON"},
		{name: "token path value is not a string", body: `{"token":123}`, path: "token", wantErr: "not a string"},
		{name: "empty body", body: "  ", wantErr: "empty"},
		{name: "object without access_token", body: `{"foo":"bar"}`, wantErr: "could not find a token"},
		{name: "empty string token", body: `""`, wantErr: "could not find a token"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			token, expires, err := parseLoginResponse([]byte(tc.body), tc.path)
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantToken, token)
			assert.Equal(t, tc.wantExpires, expires)
		})
	}
}
