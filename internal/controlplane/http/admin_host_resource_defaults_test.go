package http

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminHostResourceDefaultsEndpoint(t *testing.T) {
	orig := dockerHostResourceInfo
	t.Cleanup(func() { dockerHostResourceInfo = orig })
	dockerHostResourceInfo = func(context.Context) (int, int64, error) {
		return 12, 25200521216, nil // 12 核，WSL2 24GB 配置下实际可见 ~23.47 GiB
	}

	router := adminTestRouter(t, Dependencies{
		Logger:        slog.Default(),
		AdminHosts:    &stubHostStore{},
		HostActions:   &stubQueuer{},
		EventRecorder: &stubEventRecorder{},
	})
	srv := httptest.NewServer(router)
	defer srv.Close()

	req, _ := nethttp.NewRequest("GET", srv.URL+"/v1/admin/hosts/resource-defaults", nil)
	req.Header.Set("Authorization", "Bearer "+validAdminToken(t))
	resp, err := nethttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status=%d, want 200", resp.StatusCode)
	}
	var got HostResourceDefaults
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !got.Detected || got.CPULimit != 12 || got.MemoryLimitMB != 24576 || got.PidsLimit != 1024 {
		t.Fatalf("unexpected defaults: %+v", got)
	}
	if got.VisibleNCPU != 12 || got.VisibleMemoryBytes != 25200521216 || got.VisibleMemoryMB != 24034 {
		t.Fatalf("unexpected visible resources: %+v", got)
	}
	if !strings.Contains(got.Hint, "12 核") || !strings.Contains(got.Hint, "24 GB") {
		t.Fatalf("hint missing resource description: %q", got.Hint)
	}
}

func TestAdminHostResourceDefaultsFallback(t *testing.T) {
	orig := dockerHostResourceInfo
	t.Cleanup(func() { dockerHostResourceInfo = orig })
	dockerHostResourceInfo = func(context.Context) (int, int64, error) {
		return 0, 0, fmt.Errorf("docker unavailable")
	}

	got := detectHostResourceDefaults(context.Background())
	if got.Detected {
		t.Fatalf("expected fallback defaults, got detected: %+v", got)
	}
	if got.CPULimit != 2 || got.MemoryLimitMB != 4096 || got.PidsLimit != 1024 {
		t.Fatalf("fallback defaults=%+v, want 2C/4096MB/1024pids", got)
	}
}

func TestAdminHostResourceDefaultsRequiresAdmin(t *testing.T) {
	// 确保新路由走 adminGuard（无 token 401）。
	router := adminTestRouter(t, Dependencies{
		Logger:        slog.Default(),
		AdminHosts:    &stubHostStore{},
		HostActions:   &stubQueuer{},
		EventRecorder: &stubEventRecorder{},
	})
	srv := httptest.NewServer(router)
	defer srv.Close()
	req, _ := nethttp.NewRequest("GET", srv.URL+"/v1/admin/hosts/resource-defaults", nil)
	resp, err := nethttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("status=%d, want 401", resp.StatusCode)
	}
}
