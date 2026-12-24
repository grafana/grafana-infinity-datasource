---
'grafana-infinity-datasource': patch
---

Backend parsers: ignore columns with a blank selector, so the empty row that Add Columns inserts no longer replaces the detected fields with an empty frame (which broke query variables)
