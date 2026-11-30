---
'grafana-infinity-datasource': minor
---

🚀 Security: add **Allowed paths** and **Allowed header values** settings to the Security tab. Admins can now restrict the URL paths that queries may request and the values that queries may set for specific headers (for example `Accept`). Entries support `*` wildcards and anchored `regex:` patterns. Paths are percent-decoded before matching, and paths containing `.` or `..` segments are rejected. Both settings are empty by default, so existing data sources are unaffected.
