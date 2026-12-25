package infinity

import (
	"bytes"
	"encoding/json"
	"io"
	"sort"

	"github.com/grafana/grafana-plugin-sdk-go/data"
)

// traceKeyValueFields are the trace columns that the traces panel reads as a
// list of key and value pairs.
var traceKeyValueFields = map[string]bool{
	"tags":        true,
	"serviceTags": true,
}

// traceStructuredFields are the trace columns that the traces panel reads as
// JSON arrays instead of plain strings.
var traceStructuredFields = map[string]bool{
	"tags":        true,
	"serviceTags": true,
	"logs":        true,
	"references":  true,
	"stackTraces": true,
	"warnings":    true,
}

// applyTraceFieldTypes turns the nested trace columns, which the framers
// return as JSON text, into JSON fields so that the traces panel can read
// them. A column is left alone unless every value in it is a JSON array or
// object.
func applyTraceFieldTypes(frame *data.Frame) {
	if frame == nil {
		return
	}
	for i, field := range frame.Fields {
		if !traceStructuredFields[field.Name] {
			continue
		}
		if converted, ok := toTraceJSONField(field); ok {
			frame.Fields[i] = converted
		}
	}
}

func toTraceJSONField(field *data.Field) (*data.Field, bool) {
	if field.Type() != data.FieldTypeString && field.Type() != data.FieldTypeNullableString {
		return nil, false
	}
	values := make([]*json.RawMessage, field.Len())
	for i := 0; i < field.Len(); i++ {
		var text string
		switch v := field.At(i).(type) {
		case string:
			text = v
		case *string:
			if v == nil {
				continue
			}
			text = *v
		}
		raw, ok := parseTraceJSON(text, traceKeyValueFields[field.Name])
		if !ok {
			return nil, false
		}
		values[i] = raw
	}
	converted := data.NewField(field.Name, field.Labels, values)
	converted.Config = field.Config
	return converted, true
}

func parseTraceJSON(text string, keyValue bool) (*json.RawMessage, bool) {
	trimmed := bytes.TrimSpace([]byte(text))
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, true
	}
	if trimmed[0] != '[' && trimmed[0] != '{' {
		return nil, false
	}
	// Numbers are kept as json.Number so integers above 2^53, such as
	// nanosecond timestamps and 64-bit ids, are not rounded through float64.
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	var parsed any
	if err := decoder.Decode(&parsed); err != nil {
		return nil, false
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, false
	}
	object, isObject := parsed.(map[string]any)
	if !isObject || !keyValue {
		// Nothing to reshape, so pass the original text through unchanged.
		raw := json.RawMessage(bytes.Clone(trimmed))
		return &raw, true
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	pairs := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, map[string]any{"key": key, "value": object[key]})
	}
	encoded, err := json.Marshal(pairs)
	if err != nil {
		return nil, false
	}
	raw := json.RawMessage(encoded)
	return &raw, true
}
