package infinity

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/grafana/grafana-infinity-datasource/pkg/models"
	"github.com/stretchr/testify/require"
)

func TestGetJSONBackendResponse_BlankColumnsKeepAutoDetectedFields(t *testing.T) {
	var body any
	require.NoError(t, json.Unmarshal([]byte(`{"result":[{"hostid":"10781","host":"igcvmtransit"}]}`), &body))

	blank := models.InfinityColumn{Selector: "", Type: "string"}
	parsers := []struct {
		parser models.InfinityParser
		root   string
		hostID string
	}{
		{models.InfinityParserJQBackend, ".result", ".hostid"},
		{models.InfinityParserBackend, "result", "hostid"},
	}
	for _, p := range parsers {
		tests := []struct {
			name    string
			columns []models.InfinityColumn
			want    []string
		}{
			{"no columns", nil, []string{"host", "hostid"}},
			{"only a blank column", []models.InfinityColumn{blank}, []string{"host", "hostid"}},
			{"only a whitespace column", []models.InfinityColumn{{Selector: " \t", Type: "string"}}, []string{"host", "hostid"}},
			{"a blank column next to a real one", []models.InfinityColumn{blank, {Selector: p.hostID, Text: "value", Type: "string"}}, []string{"value"}},
		}
		for _, tt := range tests {
			t.Run(string(p.parser)+"/"+tt.name, func(t *testing.T) {
				query := models.Query{RefID: "A", Type: models.QueryTypeJSON, Parser: p.parser, RootSelector: p.root, Columns: tt.columns}
				frame, err := GetJSONBackendResponse(context.Background(), body, query)
				require.NoError(t, err)
				names := []string{}
				for _, f := range frame.Fields {
					names = append(names, f.Name)
				}
				require.ElementsMatch(t, tt.want, names)
			})
		}
	}
}

func TestSelectedColumns(t *testing.T) {
	got := selectedColumns([]models.InfinityColumn{{Selector: ""}, {Selector: "a"}, {Selector: " \t"}, {Selector: "b"}})
	require.Equal(t, []models.InfinityColumn{{Selector: "a"}, {Selector: "b"}}, got)
	require.Empty(t, selectedColumns(nil))
}
