package infinity

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/grafana/grafana-infinity-datasource/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/stretchr/testify/require"
)

func TestOffsetPaginationPostForm(t *testing.T) {
	var mu sync.Mutex
	var received [][2]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "expected POST", http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		limit, offset := r.PostForm.Get("limit"), r.PostForm.Get("offset")
		mu.Lock()
		received = append(received, [2]string{limit, offset})
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]map[string]string{{"offset": offset}})
	}))
	defer server.Close()

	// Leave room for both pagination fields in the existing form slice.
	form := make([]models.URLOptionKeyValuePair, 1, 3)
	form[0] = models.URLOptionKeyValuePair{Key: "status", Value: "active"}
	query := models.Query{
		URL:                      server.URL,
		Type:                     models.QueryTypeJSON,
		Source:                   "url",
		Parser:                   models.InfinityParserBackend,
		URLOptions:               models.URLOptions{Method: http.MethodPost, BodyType: "x-www-form-urlencoded", BodyForm: form},
		PageMode:                 models.PaginationModeOffset,
		PageMaxPages:             3,
		PageParamSizeFieldName:   "limit",
		PageParamSizeFieldType:   models.PaginationParamTypeBodyData,
		PageParamSizeFieldVal:    2,
		PageParamOffsetFieldName: "offset",
		PageParamOffsetFieldType: models.PaginationParamTypeBodyData,
	}
	client := Client{
		Settings:   models.InfinitySettings{AllowedHosts: []string{server.URL}},
		HttpClient: server.Client(),
	}
	_, err := GetFrameForURLSources(t.Context(), &backend.PluginContext{}, query, client, nil)
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, [][2]string{{"2", "0"}, {"2", "2"}, {"2", "4"}}, received)
}

func TestPagePaginationHeadersAndQueryParams(t *testing.T) {
	for _, fieldType := range []models.PaginationParamType{
		models.PaginationParamTypeHeader,
		models.PaginationParamTypeQuery,
	} {
		t.Run(string(fieldType), func(t *testing.T) {
			var mu sync.Mutex
			var received []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				page := r.URL.Query().Get("page")
				if fieldType == models.PaginationParamTypeHeader {
					page = r.Header.Get("page")
				}
				mu.Lock()
				received = append(received, page)
				mu.Unlock()

				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode([]map[string]string{{"page": page}})
			}))
			defer server.Close()

			// Leave spare capacity for both the limit and page fields.
			fields := make([]models.URLOptionKeyValuePair, 1, 3)
			fields[0] = models.URLOptionKeyValuePair{Key: "status", Value: "active"}
			opts := models.URLOptions{Method: http.MethodGet}
			if fieldType == models.PaginationParamTypeHeader {
				opts.Headers = fields
			} else {
				opts.Params = fields
			}

			query := models.Query{
				URL:                    server.URL,
				Type:                   models.QueryTypeJSON,
				Source:                 "url",
				Parser:                 models.InfinityParserBackend,
				URLOptions:             opts,
				PageMode:               models.PaginationModePage,
				PageMaxPages:           3,
				PageParamSizeFieldName: "limit",
				PageParamSizeFieldType: fieldType,
				PageParamSizeFieldVal:  2,
				PageParamPageFieldName: "page",
				PageParamPageFieldType: fieldType,
				PageParamPageFieldVal:  1,
			}
			client := Client{
				Settings:   models.InfinitySettings{AllowedHosts: []string{server.URL}},
				HttpClient: server.Client(),
			}
			_, err := GetFrameForURLSources(t.Context(), &backend.PluginContext{}, query, client, nil)
			require.NoError(t, err)

			mu.Lock()
			defer mu.Unlock()
			require.Equal(t, []string{"1", "2", "3"}, received)
		})
	}
}
