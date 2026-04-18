package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/nxtcoder17/mouseless/internal/config"
)

type HTTPClient struct {
	client  *http.Client
	baseURL string
}

func NewHTTPClient() *HTTPClient {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			dialer := &net.Dialer{Timeout: 2 * time.Second}
			return dialer.DialContext(ctx, "unix", config.ServerSocketPath)
		},
	}

	return &HTTPClient{
		client: &http.Client{
			Transport: transport,
			Timeout:   5 * time.Second,
		},
		baseURL: "http://localhost",
	}
}

type RequestOptions struct {
	Body        []byte
	Headers     map[string]string
	QueryParams map[string]string
}

func (h *HTTPClient) Do(ctx context.Context, method, endpoint string, opts ...RequestOptions) (*http.Response, error) {
	options := RequestOptions{}
	if len(opts) > 0 {
		options = opts[0]
	}

	var body io.Reader
	if len(options.Body) > 0 {
		body = bytes.NewReader(options.Body)
	}

	endpoint = "/" + strings.TrimPrefix(endpoint, "/")
	req, err := http.NewRequestWithContext(ctx, method, h.baseURL+endpoint, body)
	if err != nil {
		return nil, err
	}

	if len(options.QueryParams) > 0 {
		query := req.URL.Query()
		for key, value := range options.QueryParams {
			query.Set(key, value)
		}
		req.URL.RawQuery = query.Encode()
	}

	for key, value := range options.Headers {
		req.Header.Set(key, value)
	}

	if len(options.Body) > 0 && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}

	return h.client.Do(req)
}
