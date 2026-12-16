---
slug: '/advanced-features/oauth2-login-endpoint'
title: OAuth2 login endpoint
menuTitle: OAuth2 login endpoint
description: Authenticate with APIs whose login call returns a token in a non-standard format, such as a bare JSON string.
keywords:
  - infinity
  - oauth2
  - authentication
  - login
  - token
labels:
  products:
    - oss
    - enterprise
    - cloud
weight: 81
---

# OAuth2 login endpoint

Some APIs hand out access tokens through a login call that does not follow the OAuth2 token response format. A common example is a login that answers with the token as a bare JSON string:

```text
POST /api/v2/authenticate
{"client_id": "...", "client_secret": "..."}

"eyJhbGciOiJIUzI1NiIs..."
```

The standard **Client Credentials** grant cannot read this reply, because it expects a JSON object with an `access_token` field. It fails with an error such as `oauth2: cannot parse json: json: cannot unmarshal string into Go value of type internal.tokenJSON`.

The **Login endpoint** grant type handles these APIs. Infinity calls the login URL, reads the token from the reply, caches it, and sends it with every query.

## Configuration

Set **Authentication** to **OAuth2**, then set **Grant Type** to **Login endpoint**.

| Setting                  | Description                                                                                                                                                                                                       |
| ------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Login URL**            | The endpoint that returns the token. Infinity sends a `POST` request.                                                                                                                                             |
| **Body format**          | `JSON` (default) sends `application/json`. `Form` sends `application/x-www-form-urlencoded`.                                                                                                                      |
| **Client ID**            | Sent in the login request body.                                                                                                                                                                                   |
| **Client Secret**        | Stored as a secure value and sent in the login request body.                                                                                                                                                      |
| **Client ID field**      | Name of the body field that carries the client ID. Defaults to `client_id`.                                                                                                                                       |
| **Client secret field**  | Name of the body field that carries the client secret. Defaults to `client_secret`.                                                                                                                               |
| **Token path**           | Optional. Where the token is in the reply, as a dot separated path such as `data.token` or `items.0.token`. Leave empty when the reply is the token itself or a standard object with an `access_token` field.     |
| **Token lifetime (s)**   | How long to reuse the token before logging in again. Used when the reply has no `expires_in`. Defaults to 3600 seconds.                                                                                           |
| **Extra login body fields** | Optional extra fields added to the login request body. The values are stored as secure values.                                                                                                                 |

The token headers, header name and token template options from [OAuth2 token customization](/docs/plugins/yesoreyeram-infinity-datasource/latest/advanced-features/oauth2-custom-tokens/) also apply to this grant type.

## How the token is read

Without a token path, Infinity accepts:

- a bare JSON string, such as `"abc"`
- a JSON object with an `access_token` field. If the object has `expires_in`, it sets the token lifetime.
- a plain text body that contains only the token

With a token path, the reply must be JSON and the value at that path must be a string.

## Expiry and renewal

- The token is cached and reused until its lifetime ends. Set **Token lifetime** a little below the real lifetime of the token. For a token that lasts 24 hours, `82800` (23 hours) is a safe value.
- If the API answers a query with `401 Unauthorized`, Infinity drops the cached token, logs in again and retries the request once. The retry only happens for requests whose body can be sent again.
- A failed login shows the HTTP status code. The response body is not included in the error, because it can echo the credentials.

## Example: Xray Cloud

| Setting             | Value                                                 |
| ------------------- | ----------------------------------------------------- |
| Login URL           | `https://xray.cloud.getxray.app/api/v2/authenticate`  |
| Body format         | JSON                                                  |
| Client ID           | The client ID of your Xray API key                    |
| Client Secret       | The client secret of your Xray API key                |
| Token path          | Empty (the reply is the token as a JSON string)       |
| Token lifetime (s)  | `82800`                                               |

Add `https://xray.cloud.getxray.app` to **Allowed hosts**, then query the GraphQL endpoint at `https://xray.cloud.getxray.app/api/v2/graphql`.

{{< admonition type="note" >}}
The **Save & test** button checks the saved settings and does not request a token. Run a query to confirm that the login works.
{{< /admonition >}}
