package utils

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

type HttpRequestDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// NewHTTPClient returns a client that trusts the system roots. When caPath is
// set, that PEM replaces the system roots.
func NewHTTPClient(timeout time.Duration, caPath string) (*http.Client, error) {
	if caPath == "" {
		return &http.Client{Timeout: timeout}, nil
	}

	pemBytes, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("read CA certificate: %w", err)
	}

	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemBytes) {
		return nil, fmt.Errorf("parse CA certificate %s", caPath)
	}

	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, errors.New("unexpected default HTTP transport")
	}

	transport := base.Clone()
	transport.TLSClientConfig = &tls.Config{
		RootCAs:    pool,
		MinVersion: tls.VersionTLS12,
	}

	return &http.Client{Timeout: timeout, Transport: transport}, nil
}

type httpCallback func(req *http.Request) (status int, body string, err error)

type mockHttpRequestDoer struct {
	callback httpCallback
}

func DoGetWithRetry(client HttpRequestDoer, url string, retries int, timerFactory func() *prometheus.Timer) (resp *http.Response, err error) {
	for ; retries > 0; retries-- {
		resp, err = doGet(client, url, timerFactory)

		if err == nil {
			break
		}
	}

	return
}

func doGet(client HttpRequestDoer, url string, timerFactory func() *prometheus.Timer) (resp *http.Response, err error) {
	if timerFactory != nil {
		timer := timerFactory()
		defer timer.ObserveDuration()
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	return client.Do(req)
}

func (this *mockHttpRequestDoer) Do(req *http.Request) (*http.Response, error) {
	status, body, error := this.callback(req)
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(bytes.NewBufferString(body)),
		Header:     make(http.Header),
	}, error
}

func NewMockHttpRequestDoer(status int, body string, err error) HttpRequestDoer {
	s, b, e := status, body, err
	return &mockHttpRequestDoer{
		callback: func(req *http.Request) (status int, body string, err error) {
			return s, b, e
		},
	}
}

func NewMockHttpRequestDoerWithCallback(callback httpCallback) HttpRequestDoer {
	return &mockHttpRequestDoer{
		callback: callback,
	}
}
