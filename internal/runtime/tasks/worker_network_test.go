package tasks

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestConnectContainerNetworks_RelocksDNSAfterNetworkConnect(t *testing.T) {
	t.Setenv("COMPOSE_NETWORK", "test-compose-net")

	var dockerCalls [][]string
	prevDockerRunner := dockerRunner
	dockerRunner = func(_ context.Context, args ...string) ([]byte, error) {
		dockerCalls = append(dockerCalls, append([]string{}, args...))
		return nil, nil
	}
	t.Cleanup(func() { dockerRunner = prevDockerRunner })

	fc := newFakeContainer()
	prevExec := execInContainer
	execInContainer = fc.runner
	t.Cleanup(func() { execInContainer = prevExec })

	w := &Worker{}
	if err := w.connectContainerNetworks(context.Background(), "cloudproxy-h1"); err != nil {
		t.Fatalf("connectContainerNetworks: %v", err)
	}

	wantConnectCall := []string{"network", "connect", "test-compose-net", "cloudproxy-h1"}
	foundConnect := false
	for _, call := range dockerCalls {
		if reflect.DeepEqual(call, wantConnectCall) {
			foundConnect = true
			break
		}
	}
	if !foundConnect {
		t.Fatalf("docker calls = %#v, want include %#v", dockerCalls, wantConnectCall)
	}

	got := fc.files["/etc/resolv.conf"]
	if !strings.Contains(got, "nameserver 127.0.0.1") {
		t.Fatalf("resolv.conf not re-locked to sing-box DNS: %q", got)
	}
	if strings.Contains(got, "127.0.0.11") {
		t.Fatalf("resolv.conf still points at Docker embedded DNS: %q", got)
	}
}

func TestConnectContainerNetworks_SyncsSingBoxInterfaceAfterNetworkConnect(t *testing.T) {
	t.Setenv("COMPOSE_NETWORK", "test-compose-net")

	prevDockerRunner := dockerRunner
	dockerRunner = func(_ context.Context, args ...string) ([]byte, error) {
		return nil, nil
	}
	t.Cleanup(func() { dockerRunner = prevDockerRunner })

	fc := newFakeContainer()
	prevExec := execInContainer
	execInContainer = fc.runner
	t.Cleanup(func() { execInContainer = prevExec })

	w := &Worker{}
	if err := w.connectContainerNetworks(context.Background(), "cloudproxy-h1"); err != nil {
		t.Fatalf("connectContainerNetworks: %v", err)
	}

	found := false
	for _, script := range fc.log {
		if strings.Contains(script, "cloud-cli-proxy-sync-singbox-interface") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected sing-box egress interface sync after network connect, scripts=%#v", fc.log)
	}
}

func TestConnectContainerNetworks_ReturnsDNSRelockError(t *testing.T) {
	prevDockerRunner := dockerRunner
	dockerRunner = func(_ context.Context, args ...string) ([]byte, error) {
		return nil, nil
	}
	t.Cleanup(func() { dockerRunner = prevDockerRunner })

	prevExec := execInContainer
	execInContainer = func(_ context.Context, _, _, _ string) ([]byte, error) {
		return []byte("read-only file system"), errors.New("exit 1")
	}
	t.Cleanup(func() { execInContainer = prevExec })

	w := &Worker{}
	err := w.connectContainerNetworks(context.Background(), "cloudproxy-h1")
	if err == nil {
		t.Fatal("expected DNS re-lock error, got nil")
	}
	if !strings.Contains(err.Error(), "re-lock container DNS after network connect") {
		t.Fatalf("error should mention DNS re-lock context, got: %v", err)
	}
}

func TestConnectComposeNetwork_SkipsMissingNetwork(t *testing.T) {
	t.Setenv("COMPOSE_NETWORK", "missing-compose-net")

	var dockerCalls [][]string
	prevDockerRunner := dockerRunner
	dockerRunner = func(_ context.Context, args ...string) ([]byte, error) {
		dockerCalls = append(dockerCalls, append([]string{}, args...))
		if len(args) == 3 && args[0] == "network" && args[1] == "inspect" {
			return []byte("Error response from daemon: network not found"), errors.New("exit status 1")
		}
		return nil, nil
	}
	t.Cleanup(func() { dockerRunner = prevDockerRunner })

	w := &Worker{}
	w.connectComposeNetwork(context.Background(), "cloudproxy-h1", false)

	for _, call := range dockerCalls {
		if len(call) >= 2 && call[0] == "network" && call[1] == "connect" {
			t.Fatalf("must not connect missing network: calls=%#v", dockerCalls)
		}
	}
}

func TestCleanupStaleContainerNetworks(t *testing.T) {
	var dockerCalls [][]string
	prevDockerRunner := dockerRunner
	dockerRunner = func(_ context.Context, args ...string) ([]byte, error) {
		dockerCalls = append(dockerCalls, append([]string{}, args...))
		switch {
		case len(args) == 4 && args[0] == "inspect" && args[1] == "--format" && args[3] == "cloudproxy-h1":
			return []byte("bridge stale-net good-net "), nil
		case len(args) == 3 && args[0] == "network" && args[1] == "inspect":
			if args[2] == "stale-net" {
				return nil, errors.New("not found")
			}
			return []byte("[]"), nil
		}
		return nil, nil
	}
	t.Cleanup(func() { dockerRunner = prevDockerRunner })

	w := &Worker{}
	w.cleanupStaleContainerNetworks(context.Background(), "cloudproxy-h1")

	wantDisconnect := []string{"network", "disconnect", "-f", "stale-net", "cloudproxy-h1"}
	foundDisconnect := false
	for _, call := range dockerCalls {
		if reflect.DeepEqual(call, wantDisconnect) {
			foundDisconnect = true
		}
		if len(call) >= 2 && call[0] == "network" && call[1] == "disconnect" {
			if len(call) >= 4 && call[3] != "stale-net" {
				t.Fatalf("unexpected disconnect call: %#v", call)
			}
		}
	}
	if !foundDisconnect {
		t.Fatalf("docker calls = %#v, want include %#v", dockerCalls, wantDisconnect)
	}
}

func TestPickComposeNetwork(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "prefers compose default network", raw: "other-net cloud-cli-proxy_default", want: "cloud-cli-proxy_default"},
		{name: "ignores builtin networks", raw: "bridge host none project-net", want: "project-net"},
		{name: "empty", raw: "bridge host", want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := pickComposeNetwork(tc.raw); got != tc.want {
				t.Fatalf("pickComposeNetwork(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}
