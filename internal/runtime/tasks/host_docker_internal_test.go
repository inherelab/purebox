package tasks

import (
	"context"
	"strings"
	"testing"
)

func TestUpsertHostsEntry_AddsAndUpdatesHostDockerInternal(t *testing.T) {
	base := "127.0.0.1\tlocalhost\n172.17.0.2\tabcdef123456\n"
	got := upsertHostsEntry(base, "host.docker.internal", "192.168.65.254")
	wantLine := "192.168.65.254\thost.docker.internal"
	if strings.Count(got, "host.docker.internal") != 1 || !strings.Contains(got, wantLine) {
		t.Fatalf("unexpected hosts content:\n%s", got)
	}
	if !strings.Contains(got, "127.0.0.1\tlocalhost") || !strings.Contains(got, "172.17.0.2\tabcdef123456") {
		t.Fatalf("existing hosts entries lost:\n%s", got)
	}

	// 旧地址应被替换，不应重复。
	old := "127.0.0.1\tlocalhost\n172.17.0.1\thost.docker.internal\n"
	got2 := upsertHostsEntry(old, "host.docker.internal", "192.168.65.254")
	if strings.Contains(got2, "172.17.0.1\thost.docker.internal") {
		t.Fatalf("old host.docker.internal entry not removed:\n%s", got2)
	}
	if strings.Count(got2, "host.docker.internal") != 1 || !strings.Contains(got2, "192.168.65.254\thost.docker.internal") {
		t.Fatalf("new host.docker.internal entry missing:\n%s", got2)
	}
}

func TestUpsertHostsEntry_PreservesOtherAliasesAndComments(t *testing.T) {
	content := "127.0.0.1\tlocalhost # loopback\n10.0.0.1\thost.docker.internal other-alias # note\n"
	got := upsertHostsEntry(content, "host.docker.internal", "192.168.65.254")
	if !strings.Contains(got, "10.0.0.1\tother-alias # note") {
		t.Fatalf("other alias/comment lost:\n%s", got)
	}
	if !strings.Contains(got, "127.0.0.1\tlocalhost # loopback") {
		t.Fatalf("unrelated comment line modified:\n%s", got)
	}
	if !strings.HasSuffix(got, "192.168.65.254\thost.docker.internal\n") {
		t.Fatalf("new mapping missing at tail:\n%s", got)
	}
}

func TestEnsureHostDockerInternalInjectsMapping(t *testing.T) {
	origLookup := lookupHostDockerInternalIP
	lookupHostDockerInternalIP = func(context.Context) (string, error) {
		return "192.168.65.254", nil
	}
	t.Cleanup(func() { lookupHostDockerInternalIP = origLookup })

	fc := newFakeContainer()
	fc.files["/etc/hosts"] = "127.0.0.1\tlocalhost\n172.17.0.2\tabcdef123456\n"
	prevExec := execInContainer
	execInContainer = fc.runner
	t.Cleanup(func() { execInContainer = prevExec })

	w := &Worker{}
	if err := w.ensureHostDockerInternal(context.Background(), "purebox-user3ad579"); err != nil {
		t.Fatalf("ensureHostDockerInternal: %v", err)
	}
	got := fc.files["/etc/hosts"]
	if !strings.Contains(got, "192.168.65.254\thost.docker.internal") {
		t.Fatalf("host.docker.internal not injected:\n%s", got)
	}
	if !strings.Contains(got, "127.0.0.1\tlocalhost") {
		t.Fatalf("existing /etc/hosts content lost:\n%s", got)
	}
}

func TestParseDefaultGatewayIP(t *testing.T) {
	out := "default via 172.17.0.1 dev eth0 \n"
	if got := parseDefaultGatewayIP(out); got != "172.17.0.1" {
		t.Fatalf("parseDefaultGatewayIP=%q, want 172.17.0.1", got)
	}
	if got := parseDefaultGatewayIP("no route"); got != "" {
		t.Fatalf("parseDefaultGatewayIP(no route)=%q, want empty", got)
	}
}

func TestBuildCreateArgs_AddsHostDockerInternal(t *testing.T) {
	w := &Worker{}
	req := minimalCreateHostRequest("h-hostgw")
	args, err := w.buildCreateArgs(req, "c-hostgw", "host", nil)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--add-host host.docker.internal:host-gateway") {
		t.Fatalf("create args missing host.docker.internal add-host: %v", args)
	}
}
