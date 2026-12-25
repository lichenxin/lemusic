package httpx

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultTimeout is used when a caller does not specify one.
const DefaultTimeout = 20 * time.Second

func newTransport() *http.Transport {
	return &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
}

var defaultClient = &http.Client{
	Timeout:   DefaultTimeout,
	Transport: newTransport(),
}

// NoRedirectClient returns a client that does not follow redirects. The
// caller is responsible for closing idle connections if used heavily.
func NoRedirectClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: newTransport(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// Fetch performs a request with the given headers and returns the response.
// The caller must close resp.Body.
func Fetch(ctx context.Context, client *http.Client, method, url string, headers map[string]string, body string) (*http.Response, error) {
	if client == nil {
		client = defaultClient
	}
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, r)
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return client.Do(req)
}

// GetText fetches a URL and returns the body text plus status code.
func GetText(ctx context.Context, url string, headers map[string]string) (string, int, error) {
	return DoText(ctx, defaultClient, http.MethodGet, url, headers, "")
}

// GetTextWith fetches a URL using the given client.
func GetTextWith(ctx context.Context, client *http.Client, url string, headers map[string]string) (string, int, error) {
	return DoText(ctx, client, http.MethodGet, url, headers, "")
}

// DoText performs a request and reads the body as a string.
func DoText(ctx context.Context, client *http.Client, method, url string, headers map[string]string, body string) (string, int, error) {
	resp, err := Fetch(ctx, client, method, url, headers, body)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", resp.StatusCode, err
	}
	return string(b), resp.StatusCode, nil
}

// DoBytes performs a request and returns raw bytes and status code.
func DoBytes(ctx context.Context, client *http.Client, method, url string, headers map[string]string, body string) ([]byte, int, error) {
	resp, err := Fetch(ctx, client, method, url, headers, body)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return b, resp.StatusCode, nil
}

// OK reports a 2xx status.
func OK(status int) bool {
	return status >= 200 && status < 300
}
