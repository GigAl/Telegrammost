package transport

import (
	"net/http"
	"time"
)

// NewClient bounds concurrent REST downloads and reuses TLS connections.
// Redirects never carry the Mattermost authorization token to another host.
func NewClient() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConns = 64
	t.MaxIdleConnsPerHost = 16
	t.MaxConnsPerHost = 16
	t.IdleConnTimeout = 90 * time.Second
	return &http.Client{Timeout: 45 * time.Second, Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Large uploads can legitimately take minutes on a slow connection.
func NewUploadClient() *http.Client {
	c := NewClient()
	c.Timeout = 15 * time.Minute
	return c
}
