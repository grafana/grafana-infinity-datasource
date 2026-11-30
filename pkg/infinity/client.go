package infinity

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/grafana/grafana-infinity-datasource/pkg/httpclient"
	"github.com/grafana/grafana-infinity-datasource/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"github.com/grafana/grafana-plugin-sdk-go/backend/tracing"
)

type Client struct {
	Settings        models.InfinitySettings
	HttpClient      *http.Client
	AzureBlobClient *azblob.Client
	IsMock          bool
}

func sanitizeForLog(value string) string {
	value = strings.ReplaceAll(value, "\n", "")
	value = strings.ReplaceAll(value, "\r", "")
	return value
}

func NewClient(ctx context.Context, settings models.InfinitySettings) (client *Client, err error) {
	logger := backend.Logger.FromContext(ctx)
	_, span := tracing.DefaultTracer().Start(ctx, "NewClient")
	defer span.End()
	if settings.AuthenticationMethod == "" {
		settings.AuthenticationMethod = models.AuthenticationMethodNone
		if settings.BasicAuthEnabled {
			settings.AuthenticationMethod = models.AuthenticationMethodBasic
		}
		if settings.ForwardOauthIdentity {
			settings.AuthenticationMethod = models.AuthenticationMethodForwardOauth
		}
	}
	httpClient, err := httpclient.GetHTTPClient(ctx, settings)
	if err != nil {
		span.RecordError(errors.New("invalid http client"))
		logger.Error("invalid http client", "datasource uid", settings.UID, "datasource name", settings.Name)
		return client, err
	}
	client = &Client{
		Settings:   settings,
		HttpClient: httpClient,
	}
	httpClient.CheckRedirect = getCheckRedirect(settings)
	if settings.AuthenticationMethod == models.AuthenticationMethodAzureBlob {
		cred, err := azblob.NewSharedKeyCredential(settings.AzureBlobAccountName, settings.AzureBlobAccountKey)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(500, err.Error())
			logger.Error("invalid azure blob credentials", "datasource uid", settings.UID, "datasource name", settings.Name)
			return client, errors.New("invalid azure blob credentials")
		}
		clientUrl := "https://%s.blob.core.windows.net/"
		if settings.AzureBlobAccountUrl != "" {
			clientUrl = settings.AzureBlobAccountUrl
		}
		if strings.Contains(clientUrl, "%s") {
			clientUrl = fmt.Sprintf(clientUrl, settings.AzureBlobAccountName)
		}
		azClient, err := azblob.NewClientWithSharedKeyCredential(clientUrl, cred, nil)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(500, err.Error())
			logger.Error("error creating azure blob client", "datasource uid", settings.UID, "datasource name", settings.Name)
			return client, fmt.Errorf("error creating azure blob client. %s", err)
		}
		if azClient == nil {
			span.RecordError(errors.New("invalid/empty azure blob client"))
			span.SetStatus(500, "invalid/empty azure blob client")
			logger.Error("invalid/empty azure blob client", "datasource uid", settings.UID, "datasource name", settings.Name)
			return client, errors.New("invalid/empty azure blob client")
		}
		client.AzureBlobClient = azClient
	}
	if settings.IsMock {
		client.IsMock = true
	}
	return client, err
}

func replaceSect(input string, settings models.InfinitySettings, includeSect bool) string {
	for key, value := range settings.SecureQueryFields {
		if includeSect {
			input = strings.ReplaceAll(input, fmt.Sprintf("${__qs.%s}", key), value)
		}
		if !includeSect {
			input = strings.ReplaceAll(input, fmt.Sprintf("${__qs.%s}", key), dummyHeader)
		}
	}
	return input
}

func (client *Client) req(ctx context.Context, pCtx *backend.PluginContext, url string, body io.Reader, settings models.InfinitySettings, query models.Query, requestHeaders map[string]string) (obj any, statusCode int, duration time.Duration, err error) {
	ctx, span := tracing.DefaultTracer().Start(ctx, "client.req")
	logger := backend.Logger.FromContext(ctx)
	defer span.End()
	req, err := GetRequest(ctx, pCtx, settings, body, query, requestHeaders, true)
	if err != nil {
		return nil, http.StatusInternalServerError, 0, backend.DownstreamError(fmt.Errorf("error preparing request. %w", err))
	}
	if req == nil {
		return nil, http.StatusInternalServerError, 0, backend.DownstreamError(errors.New("error preparing request. invalid request constructed"))
	}
	startTime := time.Now()
	safeReqURL := sanitizeForLog(req.URL.String())
	safeHost := sanitizeForLog(req.URL.Hostname())
	safePath := sanitizeForLog(req.URL.Path)
	safeMethod := sanitizeForLog(req.Method)
	safeType := sanitizeForLog(string(query.Type))
	safeURLArg := sanitizeForLog(url)
	if !CanAllowURL(req.URL.String(), settings.AllowedHosts) {
		logger.Debug("url is not in the allowed list. make sure to match the base URL with the settings", "url", safeReqURL)
		return nil, http.StatusUnauthorized, 0, backend.DownstreamError(models.ErrInvalidConfigHostNotAllowed)
	}
	if err := models.ValidateRequestPath(req.URL, settings.AllowedPaths); err != nil {
		logger.Debug("url path is not in the allowed list", "host", safeHost, "url_path", safePath, "method", safeMethod, "type", safeType)
		return nil, http.StatusForbidden, 0, backend.DownstreamError(err)
	}
	if err := models.ValidateQueryHeaderValues(query.URLOptions.Headers, settings.AllowedHeaderValues); err != nil {
		// err contains the header value, which may be sensitive; do not log it
		logger.Debug("query header value is not in the allowed list", "host", safeHost, "url_path", safePath, "method", safeMethod, "type", safeType)
		return nil, http.StatusForbidden, 0, backend.DownstreamError(err)
	}
	logger.Debug("requesting URL", "host", safeHost, "url_path", safePath, "method", safeMethod, "type", safeType)
	res, err := client.HttpClient.Do(req)
	duration = time.Since(startTime)
	logger.Debug("received response", "host", safeHost, "url_path", safePath, "method", safeMethod, "type", safeType, "duration_ms", duration.Milliseconds())
	if res != nil {
		defer func() {
			if err := res.Body.Close(); err != nil {
				logger.Warn("error closing response body", "error", err.Error())
			}
		}()
	}
	if err != nil {
		if errors.Is(err, models.ErrInvalidConfigHostNotAllowed) || errors.Is(err, models.ErrQueryURLNotAllowedByBaseURL) {
			logger.Debug("redirect blocked", "host", safeHost, "url_path", safePath, "error", err.Error())
			return nil, http.StatusUnauthorized, duration, backend.DownstreamError(err)
		}
		if res != nil {
			logger.Debug("error getting response from server", "url", safeURLArg, "method", safeMethod, "error", err.Error(), "status code", res.StatusCode)
			// Infinity can query anything and users are responsible for ensuring that endpoint/auth is correct
			// therefore any incoming error is considered downstream
			return nil, res.StatusCode, duration, backend.DownstreamError(fmt.Errorf("error getting response from %s", safeURLArg))
		}
		if errors.Is(err, context.Canceled) {
			logger.Debug("request cancelled", "url", safeURLArg, "method", safeMethod)
			return nil, http.StatusInternalServerError, duration, backend.DownstreamError(err)
		}
		logger.Debug("error getting response from server. no response received", "url", safeURLArg, "error", err.Error())
		return nil, http.StatusInternalServerError, duration, backend.DownstreamError(fmt.Errorf("error getting response from url %s. no response received. Error: %w", safeURLArg, err))
	}
	if res == nil {
		logger.Debug("invalid response from server and also no error", "url", url, "method", req.Method)
		return nil, http.StatusInternalServerError, duration, backend.DownstreamError(fmt.Errorf("invalid response received for the URL %s", url))
	}
	if res.StatusCode >= http.StatusBadRequest && !settings.IgnoreStatusCodeCheck {
		err = fmt.Errorf("%w\nstatus code : %s", models.ErrUnsuccessfulHTTPResponseStatus, res.Status)
		// Infinity can query anything and users are responsible for ensuring that endpoint/auth is correct
		// therefore any incoming error is considered downstream
		return nil, res.StatusCode, duration, backend.DownstreamError(err)
	}
	bodyBytes, err := getBodyBytes(res, logger)
	if err != nil {
		logger.Debug("error reading response body", "url", url, "error", err.Error())
		return nil, res.StatusCode, duration, backend.DownstreamError(err)
	}
	if len(bodyBytes) == 0 {
		logger.Debug("empty response body received", "url", url)
		return nil, res.StatusCode, duration, backend.DownstreamError(fmt.Errorf("empty response body received for the URL %s", url))
	}
	bodyBytes = removeBOMContent(bodyBytes)
	if CanParseAsJSON(query.Type, res.Header) {
		var out any
		err := json.Unmarshal(bodyBytes, &out)
		if err != nil {
			err = fmt.Errorf("%w. %w", models.ErrParsingResponseBodyAsJson, err)
			err = backend.DownstreamError(err)
			logger.Debug("error un-marshaling JSON response", "url", url, "error", err.Error())
		}
		return out, res.StatusCode, duration, err
	}
	return string(bodyBytes), res.StatusCode, duration, err
}

func getBodyBytes(res *http.Response, logger log.Logger) ([]byte, error) {
	if res == nil || res.Body == nil {
		return nil, errors.New("invalid/empty response received from underlying API")
	}
	if strings.EqualFold(res.Header.Get("Content-Encoding"), "gzip") {
		reader, err := gzip.NewReader(res.Body)
		if err != nil {
			return nil, err
		}
		defer func() {
			if err := reader.Close(); err != nil {
				logger.Warn("error closing gzip reader", "error", err.Error())
			}
		}()
		return io.ReadAll(reader)
	}
	return io.ReadAll(res.Body)
}

// https://stackoverflow.com/questions/31398044/got-error-invalid-character-%C3%AF-looking-for-beginning-of-value-from-json-unmar
func removeBOMContent(input []byte) []byte {
	return bytes.TrimPrefix(input, []byte("\xef\xbb\xbf"))
}

func (client *Client) GetResults(ctx context.Context, pCtx *backend.PluginContext, query models.Query, requestHeaders map[string]string) (o any, statusCode int, duration time.Duration, err error) {
	logger := backend.Logger.FromContext(ctx)
	if query.Source == "azure-blob" {
		if strings.TrimSpace(query.AzBlobContainerName) == "" || strings.TrimSpace(query.AzBlobName) == "" {
			return nil, http.StatusBadRequest, 0, backend.DownstreamError(errors.New("invalid/empty container name/blob name"))
		}
		if client.AzureBlobClient == nil {
			return nil, http.StatusInternalServerError, 0, backend.PluginError(errors.New("invalid azure blob client"))
		}
		blobDownloadResponse, err := client.AzureBlobClient.DownloadStream(ctx, strings.TrimSpace(query.AzBlobContainerName), strings.TrimSpace(query.AzBlobName), nil)
		if err != nil {
			return nil, http.StatusInternalServerError, 0, backend.DownstreamError(err)
		}
		reader := blobDownloadResponse.Body
		bodyBytes, err := io.ReadAll(reader)
		if err != nil {
			return nil, http.StatusInternalServerError, 0, backend.PluginError(fmt.Errorf("error reading blob content. %w", err))
		}
		bodyBytes = removeBOMContent(bodyBytes)
		if CanParseAsJSON(query.Type, http.Header{}) {
			var out any
			err := json.Unmarshal(bodyBytes, &out)
			if err != nil {
				logger.Error("error un-marshaling blob content", "error", err.Error())
				err = backend.PluginError(err)
			}
			return out, http.StatusOK, duration, err
		}
		return string(bodyBytes), http.StatusOK, 0, nil
	}
	switch strings.ToUpper(query.URLOptions.Method) {
	case http.MethodGet:
		return client.req(ctx, pCtx, query.URL, nil, client.Settings, query, requestHeaders)
	default:
		body := GetQueryBody(ctx, query)
		return client.req(ctx, pCtx, query.URL, body, client.Settings, query, requestHeaders)
	}
}

func CanParseAsJSON(queryType models.QueryType, responseHeaders http.Header) bool {
	if queryType == models.QueryTypeJSON || queryType == models.QueryTypeGraphQL {
		return true
	}
	if queryType == models.QueryTypeUQL || queryType == models.QueryTypeGROQ {
		contentType := responseHeaders.Get(headerKeyContentType)
		if strings.Contains(strings.ToLower(contentType), contentTypeJSON) {
			return true
		}
	}
	return false
}

// maxRedirects matches the net/http default policy
const maxRedirects = 10

// getCheckRedirect returns a redirect policy that applies the Allowed hosts and Base URL
// restrictions to every hop, so a redirect cannot reach a host the initial request couldn't.
// The check runs before the next request is sent, so no credentials are attached to a blocked hop.
func getCheckRedirect(settings models.InfinitySettings) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return fmt.Errorf("stopped after %d redirects", maxRedirects)
		}
		if !CanAllowURL(req.URL.String(), settings.AllowedHosts) {
			return models.ErrInvalidConfigHostNotAllowed
		}
		if settings.URL != "" {
			baseURL, err := url.Parse(models.FixMissingURLSchema(settings.URL))
			if err != nil || !SameOrigin(req.URL, baseURL) {
				return models.ErrQueryURLNotAllowedByBaseURL
			}
		}
		return nil
	}
}

func CanAllowURL(urlString string, allowedUrls []string) bool {
	allow := false
	if len(allowedUrls) == 0 {
		return true
	}
	allowedHosts, err := GetAllowedHosts(allowedUrls)
	if err != nil {
		backend.Logger.Debug("error parsing allowed list URLs", "err", err.Error())
		return false
	}
	for _, allowedUrl := range allowedUrls {
		// Legacy Check : Make sure the URL matches the pattern / allowed list prefix
		// This is to ensure only certain paths are allowed. Example: Should allow foo.com/a and block foo.com/b
		matchesURL := strings.HasPrefix(urlString, allowedUrl)
		// Updated Check : Make sure the host name matches
		fullUrlString := models.FixMissingURLSchema(urlString)
		parsedURL, err := url.Parse(fullUrlString)
		if err != nil {
			backend.Logger.Debug("error parsing the URL", "err", err.Error())
			return false
		}
		parsedURLHostName := parsedURL.Hostname()
		matchesHostName := allowedHosts[parsedURLHostName]
		if matchesURL && matchesHostName {
			return true
		}
	}
	return allow
}

func GetAllowedHosts(allowedUrls []string) (map[string]bool, error) {
	allowedHosts := map[string]bool{}
	for _, allowedUrl := range allowedUrls {
		fullAllowedUrl := models.FixMissingURLSchema(allowedUrl)
		parsedURL, err := url.Parse(fullAllowedUrl)
		if err != nil {
			return allowedHosts, err
		}
		allowedHosts[parsedURL.Hostname()] = true
	}
	return allowedHosts, nil
}

func GetQueryBody(ctx context.Context, query models.Query) io.Reader {
	logger := backend.Logger.FromContext(ctx)
	var body io.Reader
	// according to https://developer.mozilla.org/en-US/docs/Web/HTTP/Methods, GET method should not contain request body
	if strings.EqualFold(query.URLOptions.Method, http.MethodGet) || strings.TrimSpace(query.URLOptions.Method) == "" {
		return body
	}
	switch query.URLOptions.BodyType {
	case "raw":
		body = strings.NewReader(query.URLOptions.Body)
	case "form-data":
		payload := &bytes.Buffer{}
		writer := multipart.NewWriter(payload)
		for _, f := range query.URLOptions.BodyForm {
			_ = writer.WriteField(f.Key, f.Value)
		}
		if err := writer.Close(); err != nil {
			logger.Error("error closing the query body reader")
			return nil
		}
		body = payload
	case "x-www-form-urlencoded":
		form := url.Values{}
		for _, f := range query.URLOptions.BodyForm {
			form.Set(f.Key, f.Value)
		}
		body = strings.NewReader(form.Encode())
	case "graphql":
		var variables map[string]interface{}
		if query.URLOptions.BodyGraphQLVariables != "" {
			err := json.Unmarshal([]byte(query.URLOptions.BodyGraphQLVariables), &variables)
			if err != nil {
				logger.Error("Error parsing graphql variable json", err)
			}
		}
		jsonData := map[string]interface{}{
			"query":     query.URLOptions.BodyGraphQLQuery,
			"variables": variables,
		}
		jsonValue, _ := json.Marshal(jsonData)
		body = strings.NewReader(string(jsonValue))
	default:
		body = strings.NewReader(query.URLOptions.Body)
	}
	return body
}
