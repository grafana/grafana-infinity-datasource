---
'grafana-infinity-datasource': minor
---

✨ Add a "Login endpoint" OAuth2 grant type for APIs whose login call returns a token in a non-standard format (for example, a bare JSON string, as Xray Cloud does). The token is read from the reply (optionally with a token path), cached until it expires, and renewed with a new login when the API answers 401.
