package grillme

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A proxy whose API lives under /v1 (CLI Proxy API) is found when the URL
// was given without it, and the URL that worked comes back to be kept.
func TestListModelsFindsV1(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-5"},{"id":"claude-sonnet-5-5"}]}`))
	}))
	defer srv.Close()

	models, base, err := listModels(context.Background(), srv.URL+"/", "k", srv.Client())
	if err != nil || len(models) != 2 || base != srv.URL+"/v1" {
		t.Fatalf("without /v1: %v %q %v", models, base, err)
	}
	if models, base, err = listModels(context.Background(), srv.URL+"/v1", "k", srv.Client()); err != nil || len(models) != 2 || base != srv.URL+"/v1" {
		t.Fatalf("with /v1: %v %q %v", models, base, err)
	}
	if _, _, err := listModels(context.Background(), srv.URL+"/nothing", "k", srv.Client()); err == nil {
		t.Error("a URL with no models behind it listed some")
	}
}
