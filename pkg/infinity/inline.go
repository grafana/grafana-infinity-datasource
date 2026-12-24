package infinity

import (
	"context"
	"errors"
	"fmt"

	"github.com/grafana/grafana-infinity-datasource/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/grafana/infinity-libs/lib/go/jsonframer"
)

func GetFrameForInlineSources(ctx context.Context, query models.Query) (*data.Frame, error) {
	frame := GetDummyFrame(query)
	if query.Type == models.QueryTypeGROQ || query.Type == models.QueryTypeUQL {
		return frame, nil
	}
	if query.Parser != models.InfinityParserBackend && query.Parser != models.InfinityParserJQBackend {
		return frame, nil
	}
	switch query.Type {
	case models.QueryTypeCSV, models.QueryTypeTSV:
		frame, err := GetCSVBackendResponse(ctx, query.Data, query)
		if err != nil {
			return frame, err
		}
		return PostProcessFrame(ctx, frame, query)
	case models.QueryTypeXML, models.QueryTypeHTML:
		frame, err := GetXMLBackendResponse(ctx, query.Data, query)
		if err != nil {
			return frame, err
		}
		return PostProcessFrame(ctx, frame, query)
	case models.QueryTypeJSON, models.QueryTypeGraphQL:
		columns := []jsonframer.ColumnSelector{}
		for _, c := range selectedColumns(query.Columns) {
			columns = append(columns, jsonframer.ColumnSelector{
				Selector:   c.Selector,
				Alias:      c.Text,
				Type:       c.Type,
				TimeFormat: c.TimeStampFormat,
			})
		}
		framerOptions := jsonframer.FramerOptions{
			FramerType:   jsonframer.FramerTypeGJSON,
			FrameName:    query.RefID,
			RootSelector: query.RootSelector,
			Columns:      columns,
		}
		if query.Parser == models.InfinityParserJQBackend {
			framerOptions.FramerType = jsonframer.FramerTypeJQ
		}
		newFrame, err := jsonframer.ToFrame(query.Data, framerOptions)
		if err != nil {
			if errors.Is(err, jsonframer.ErrInvalidRootSelector) || errors.Is(err, jsonframer.ErrInvalidJSONContent) || errors.Is(err, jsonframer.ErrEvaluatingJSONata) {
				return frame, backend.DownstreamError(fmt.Errorf("error converting json data to frame: %w", err))
			}
			return frame, err
		}
		if newFrame != nil {
			frame.Fields = append(frame.Fields, newFrame.Fields...)
		}
		return PostProcessFrame(ctx, frame, query)
	default:
		return frame, backend.DownstreamError(errors.New("unknown backend query type"))
	}
}
