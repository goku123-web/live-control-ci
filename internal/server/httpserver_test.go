package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRoutesServeWebFiles(t *testing.T) {
	ts := httptest.NewServer((&Server{}).RegisterRoutes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if resp.Header.Get("Cache-Control") != "no-cache, no-store, must-revalidate" {
		t.Errorf("cache header = %q", resp.Header.Get("Cache-Control"))
	}
}

func TestWSRejectsPlainHTTP(t *testing.T) {
	ts := httptest.NewServer((&Server{}).RegisterRoutes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/ws")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", resp.StatusCode)
	}
}
