package infinity

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/grafana/grafana-infinity-datasource/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/grafana/infinity-libs/lib/go/jsonframer"
	"github.com/stretchr/testify/require"
)

func traceFrameFromJSON(t *testing.T, body string) *data.Frame {
	t.Helper()
	frame, err := jsonframer.ToFrame(body, jsonframer.FramerOptions{
		FramerType:   jsonframer.FramerTypeGJSON,
		RootSelector: "spans",
	})
	require.NoError(t, err)
	return frame
}

func fieldNamed(t *testing.T, frame *data.Frame, name string) *data.Field {
	t.Helper()
	for _, field := range frame.Fields {
		if field.Name == name {
			return field
		}
	}
	require.Failf(t, "field not found", "field %s", name)
	return nil
}

func jsonAt(t *testing.T, frame *data.Frame, name string, row int) string {
	t.Helper()
	field := fieldNamed(t, frame, name)
	value, ok := field.At(row).(*json.RawMessage)
	require.True(t, ok, "field %s is %s", name, field.Type())
	if value == nil {
		return ""
	}
	return string(*value)
}

func TestApplyTraceMetaParsesNestedColumns(t *testing.T) {
	body := `{"spans":[
		{"spanID":"s1","tags":[{"key":"http.method","value":"GET"}],"logs":[{"timestamp":1704067200000,"fields":[{"key":"event","value":"start"}]}]},
		{"spanID":"s2","tags":{"zone":"a","http.status":200},"logs":[]}
	]}`
	frame := traceFrameFromJSON(t, body)
	frame = ApplyTraceMeta(context.Background(), frame, models.Query{Format: "trace"})

	require.EqualValues(t, data.VisTypeTrace, frame.Meta.PreferredVisualization)
	require.JSONEq(t, `[{"key":"http.method","value":"GET"}]`, jsonAt(t, frame, "tags", 0))
	require.JSONEq(t, `[{"key":"http.status","value":200},{"key":"zone","value":"a"}]`, jsonAt(t, frame, "tags", 1))
	require.JSONEq(t, `[{"timestamp":1704067200000,"fields":[{"key":"event","value":"start"}]}]`, jsonAt(t, frame, "logs", 0))
	require.JSONEq(t, `[]`, jsonAt(t, frame, "logs", 1))

	require.Equal(t, data.FieldTypeNullableString, fieldNamed(t, frame, "spanID").Type())
}

func TestApplyTraceMetaKeepsMissingValuesEmpty(t *testing.T) {
	body := `{"spans":[
		{"spanID":"s1","tags":[{"key":"a","value":"b"}]},
		{"spanID":"s2"}
	]}`
	frame := traceFrameFromJSON(t, body)
	frame = ApplyTraceMeta(context.Background(), frame, models.Query{Format: "trace"})

	require.JSONEq(t, `[{"key":"a","value":"b"}]`, jsonAt(t, frame, "tags", 0))
	require.Equal(t, "", jsonAt(t, frame, "tags", 1))
}

func TestApplyTraceMetaLeavesPlainTextColumnsAlone(t *testing.T) {
	body := `{"spans":[
		{"spanID":"s1","tags":"env=prod","warnings":["slow"]},
		{"spanID":"s2","tags":"env=dev","warnings":[]}
	]}`
	frame := traceFrameFromJSON(t, body)
	frame = ApplyTraceMeta(context.Background(), frame, models.Query{Format: "trace"})

	require.Equal(t, data.FieldTypeNullableString, fieldNamed(t, frame, "tags").Type())
	require.JSONEq(t, `["slow"]`, jsonAt(t, frame, "warnings", 0))
}

func TestApplyTraceMetaIgnoresOtherFormats(t *testing.T) {
	frame := traceFrameFromJSON(t, `{"spans":[{"spanID":"s1","tags":[{"key":"a","value":"b"}]}]}`)
	frame = ApplyTraceMeta(context.Background(), frame, models.Query{Format: "table"})

	require.Equal(t, data.FieldTypeNullableString, fieldNamed(t, frame, "tags").Type())
	require.NotEqual(t, data.VisTypeTrace, frame.Meta.PreferredVisualization)
}

func TestParseTraceJSONKeepsLargeIntegersExact(t *testing.T) {
	t.Run("arrays pass through unchanged", func(t *testing.T) {
		text := `[{"timestamp":1704067200123456789,"fields":[{"key":"id","value":9223372036854775807}]}]`
		raw, ok := parseTraceJSON(text, false)
		require.True(t, ok)
		require.JSONEq(t, text, string(*raw))
		require.Contains(t, string(*raw), "1704067200123456789")
		require.Contains(t, string(*raw), "9223372036854775807")
	})
	t.Run("tag objects keep large values when turned into pairs", func(t *testing.T) {
		raw, ok := parseTraceJSON(`{"trace.id":9007199254740993,"zone":"a"}`, true)
		require.True(t, ok)
		require.Equal(t, `[{"key":"trace.id","value":9007199254740993},{"key":"zone","value":"a"}]`, string(*raw))
	})
	t.Run("trailing data is rejected", func(t *testing.T) {
		_, ok := parseTraceJSON(`[1] x`, false)
		require.False(t, ok)
	})
}
