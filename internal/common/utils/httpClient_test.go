package utils

import (
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNewHttpClient_CustomCA(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer server.Close()

	caPath := filepath.Join(t.TempDir(), "ca.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	assert.NoError(t, os.WriteFile(caPath, pemBytes, 0o600))

	trusting, err := NewHttpClient(time.Second, caPath)
	assert.NoError(t, err)
	resp, err := trusting.Get(server.URL)
	assert.NoError(t, err)
	_ = resp.Body.Close()

	// system trust store does not know the test CA
	system, err := NewHttpClient(time.Second, "")
	assert.NoError(t, err)
	_, err = system.Get(server.URL)
	assert.Error(t, err)
}

func TestNewHttpClient_BadCA(t *testing.T) {
	_, err := NewHttpClient(time.Second, "/nonexistent/ca.pem")
	assert.Error(t, err)

	bad := filepath.Join(t.TempDir(), "bad.pem")
	assert.NoError(t, os.WriteFile(bad, []byte("not a cert"), 0o600))
	_, err = NewHttpClient(time.Second, bad)
	assert.Error(t, err)
}
