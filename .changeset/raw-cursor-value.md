---
'grafana-infinity-datasource': patch
---

🐛 Cursor pagination now sends the raw cursor when it is extracted with a JQ or JSONata expression, and stops when that expression returns an empty value
