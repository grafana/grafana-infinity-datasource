package infinity

import (
	"strings"

	"github.com/grafana/grafana-infinity-datasource/pkg/models"
)

// selectedColumns drops columns whose selector is still blank, such as the empty row
// that "Add Columns" inserts. A blank column selects nothing, and passing it to a framer
// replaces the auto-detected fields with an empty frame.
func selectedColumns(columns []models.InfinityColumn) []models.InfinityColumn {
	selected := make([]models.InfinityColumn, 0, len(columns))
	for _, c := range columns {
		if strings.TrimSpace(c.Selector) != "" {
			selected = append(selected, c)
		}
	}
	return selected
}
