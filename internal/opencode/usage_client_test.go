package opencode

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchGoUsage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s", r.Method)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("x-opencode-org-id") != "org-1" {
			t.Errorf("org ID = %q", r.Header.Get("x-opencode-org-id"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"usage":{"rolling":{"status":"ok","percent":26},"weekly":{"status":"ok","percent":2},"monthly":{"status":"rate-limited","percent":100}}}`))
	}))
	defer server.Close()

	client := NewClient("", "")
	client.HTTPClient = server.Client()
	client.UsageEndpoint = server.URL
	usage, err := client.fetchGoUsage("test-token", "org-1")
	if err != nil {
		t.Fatal(err)
	}
	if usage.Usage.Rolling.Percent != 26 || usage.Usage.Weekly.Percent != 2 || usage.Usage.Monthly.Status != "rate-limited" {
		t.Errorf("usage = %+v", usage)
	}
}

func TestFetchGoUsageUnauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	client := NewClient("", "")
	client.HTTPClient = server.Client()
	client.UsageEndpoint = server.URL
	if _, err := client.fetchGoUsage("expired", ""); err == nil {
		t.Fatal("expected unauthorized error")
	}
}
