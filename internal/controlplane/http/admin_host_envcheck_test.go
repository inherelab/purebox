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
	"time"

	"database/sql"

	"github.com/inherelab/purebox/internal/naming"
	"github.com/inherelab/purebox/internal/store/repository"
)

const envCheckTestInspect = `[{
  "Id":"cid-1",
  "State":{"Running":true,"Status":"running"},
  "Config":{"Image":"ghcr.io/inherelab/purebox/managed-user:test","Env":[
    "TZ=America/Los_Angeles",
    "LANG=en_US.UTF-8",
    "LANGUAGE=en_US:en",
    "LC_ALL=en_US.UTF-8"
  ]},
  "HostConfig":{"Memory":4294967296,"NanoCpus":2000000000,"CpuQuota":0,"CpuPeriod":0}
}]`

const envCheckTestNft = `table inet cloud_proxy_v4 {
  chain output {
    type filter hook output priority filter; policy drop;
    oifname "tun0" counter accept
    meta skuid 9000 counter accept comment "singbox-direct-egress"
    udp dport 53 ip daddr != 127.0.0.0/8 counter drop comment "extdns-udp-drop"
    tcp dport { 53, 853 } ip daddr != 127.0.0.0/8 counter drop comment "extdns-tcp-drop"
    ip daddr 169.254.0.0/16 counter drop comment "linklocal-drop"
    udp dport 5353 counter drop comment "mdns-drop"
    udp dport 5355 counter drop comment "llmnr-drop"
    udp dport 137 counter drop comment "netbios-ns-drop"
    udp dport 138 counter drop comment "netbios-dgm-drop"
    counter drop comment "default-deny-tail"
  }
}`

const envCheckTestLaunchScript = `#!/usr/bin/env bash
exec chromium \
  --no-sandbox \
  --disable-dev-shm-usage \
  --enable-unsafe-swiftshader \
  --enforce-webrtc-ip-permission-check \
  --force-webrtc-ip-handling-policy=disable_non_proxied_udp \
  --window-size=1880,1000 \
  "https://www.google.com"
`

type envCheckFakeOptions struct {
	launchScript string
	policyJSON   string
	timezoneFile string
	localtime    string
	psOut        string
	resolvConf   string
	egressIP     string
	ipAPIJSON    string
	proxyConfig  string
	singBoxUID   string
}

func newEnvCheckFakeDocker(t *testing.T, opts envCheckFakeOptions) func(context.Context, ...string) ([]byte, error) {
	t.Helper()
	containerName := naming.UserContainerName("h-1")
	if opts.launchScript == "" {
		opts.launchScript = envCheckTestLaunchScript
	}
	if opts.policyJSON == "" {
		opts.policyJSON = `{"WebRtcIPHandlingPolicy":"disable_non_proxied_udp"}`
	}
	if opts.timezoneFile == "" {
		opts.timezoneFile = "America/Los_Angeles"
	}
	if opts.localtime == "" {
		opts.localtime = "/usr/share/zoneinfo/America/Los_Angeles"
	}
	if opts.psOut == "" {
		opts.psOut = " 9000 sing-box /usr/local/bin/sing-box run -c /run/sing-box/config.json\n"
	}
	if opts.resolvConf == "" {
		opts.resolvConf = "# lock\nnameserver 127.0.0.1\noptions edns0 trust-ad\n"
	}
	if opts.egressIP == "" {
		opts.egressIP = "47.178.71.201"
	}
	if opts.ipAPIJSON == "" {
		opts.ipAPIJSON = `{"status":"success","country":"United States","regionName":"California","city":"Los Angeles","timezone":"America/Los_Angeles","proxy":false,"hosting":false,"mobile":false,"query":"47.178.71.201"}`
	}

	return func(_ context.Context, args ...string) ([]byte, error) {
		if len(args) == 0 {
			return nil, fmt.Errorf("empty docker args")
		}
		if args[0] == "inspect" {
			if len(args) < 2 || args[1] != containerName {
				return nil, fmt.Errorf("unexpected inspect args: %v", args)
			}
			return []byte(envCheckTestInspect), nil
		}
		if args[0] != "exec" || len(args) < 3 || args[1] != containerName {
			return nil, fmt.Errorf("unexpected docker args: %v", args)
		}
		execArgs := args[2:]
		joined := strings.Join(execArgs, " ")
		switch {
		case joined == "cat /etc/timezone":
			return []byte(opts.timezoneFile + "\n"), nil
		case joined == "readlink -f /etc/localtime":
			return []byte(opts.localtime + "\n"), nil
		case joined == "cat /usr/local/bin/launch-chromium.sh":
			return []byte(opts.launchScript), nil
		case joined == "cat /etc/chromium/policies/managed/cloud-cli-proxy.json":
			return []byte(opts.policyJSON), nil
		case joined == "nproc":
			return []byte("2\n"), nil
		case joined == "cat /proc/meminfo":
			return []byte("MemTotal:        4194304 kB\n"), nil
		case strings.HasPrefix(joined, "ps -eo uid=,comm=,args="):
			return []byte(opts.psOut), nil
		case joined == "ip -4 -o addr show":
			return []byte("4: tun0    inet 198.18.0.1/30 brd 198.18.0.3 scope global tun0\\       valid_lft forever preferred_lft forever\n"), nil
		case joined == "ip rule show":
			return []byte("0:\tfrom all lookup local\n8999:\tfrom all uidrange 9000-9000 lookup main\n9001:\tfrom all lookup 2022\n"), nil
		case joined == "ip route show table 2022":
			return []byte("default via 198.18.0.2 dev tun0\n127.0.0.0/8 dev lo scope link\n"), nil
		case joined == "nft list table inet cloud_proxy_v4":
			return []byte(envCheckTestNft), nil
		case joined == "cat /etc/resolv.conf":
			return []byte(opts.resolvConf), nil
		case joined == "getent ahostsv4 example.com":
			return []byte("93.184.216.34  STREAM example.com\n"), nil
		case strings.HasPrefix(joined, "timeout 3 dig "):
			// 无应答 = 公网 DNS 被阻断，属于通过项。
			return nil, fmt.Errorf("exit status 9")
		case joined == "cat /proc/sys/net/ipv6/conf/all/disable_ipv6":
			return []byte("1\n"), nil
		case strings.HasPrefix(joined, "curl -x socks5h://127.0.0.1:1080"):
			url := execArgs[len(execArgs)-1]
			if strings.HasPrefix(url, "http://ip-api.com/") {
				return []byte(opts.ipAPIJSON), nil
			}
			return []byte(opts.egressIP + "\n"), nil
		default:
			return nil, fmt.Errorf("unexpected docker exec args: %v", execArgs)
		}
	}
}

func runEnvCheckFixture(t *testing.T, opts envCheckFakeOptions) HostEnvCheckResult {
	t.Helper()
	orig := envCheckDockerRun
	t.Cleanup(func() { envCheckDockerRun = orig })
	envCheckDockerRun = newEnvCheckFakeDocker(t, opts)

	proxyConfig := opts.proxyConfig
	if proxyConfig == "" {
		proxyConfig = `{"type":"vless","server":"203.0.113.10","server_port":443,"tls":{"enabled":true,"reality":{"enabled":true}}}`
	}
	host := repository.Host{
		ID:       "h-1",
		Status:   "running",
		Timezone: "America/Los_Angeles",
	}
	detail := repository.HostDetail{
		Host: host,
		Bindings: []repository.BindingWithIP{{
			BindingID: "b1",
			EgressIP: repository.EgressIP{
				ID:          "e1",
				IPAddress:   "47.178.71.201",
				ProxyConfig: json.RawMessage(proxyConfig),
			},
		}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return runHostEnvCheck(ctx, host, detail, naming.UserContainerName(host.ID))
}

func checkByID(result HostEnvCheckResult, id string) (HostEnvCheckItem, bool) {
	for _, c := range result.Checks {
		if c.ID == id {
			return c, true
		}
	}
	return HostEnvCheckItem{}, false
}

func TestRunHostEnvCheckAllPass(t *testing.T) {
	result := runEnvCheckFixture(t, envCheckFakeOptions{})

	if result.ContainerName != "purebox-user54f50a" {
		t.Fatalf("container_name=%q, want purebox-user54f50a", result.ContainerName)
	}
	if result.Overall != envCheckPass {
		t.Fatalf("overall=%q, want pass; checks=%+v", result.Overall, result.Checks)
	}
	if result.Summary.Total != 16 || result.Summary.Pass != 16 || result.Summary.Fail != 0 || result.Summary.Warn != 0 || result.Summary.Unknown != 0 {
		t.Fatalf("summary=%+v, want 16 pass", result.Summary)
	}
	for _, c := range result.Checks {
		if c.Status != envCheckPass {
			t.Fatalf("check %s status=%q summary=%q detail=%q", c.ID, c.Status, c.Summary, c.Detail)
		}
	}
}

func TestRunHostEnvCheckDetectsKnownIssues(t *testing.T) {
	result := runEnvCheckFixture(t, envCheckFakeOptions{
		launchScript: `#!/usr/bin/env bash
exec chromium --disable-features=WebRtcHideLocalIpsWithMdns --disable-gpu --no-sandbox
`,
		policyJSON:   `{}`,
		timezoneFile: "Etc/UTC",
		localtime:    "/usr/share/zoneinfo/Etc/UTC",
		psOut:        "    0 sing-box /usr/local/bin/sing-box run -c /run/sing-box/config.json\n",
		resolvConf:   "nameserver 127.0.0.1\nnameserver 8.8.8.8\n",
		egressIP:     "203.0.113.99",
		proxyConfig:  `{"type":"vless","server":"203.0.113.10","server_port":11157}`,
	})

	if result.Overall != envCheckFail {
		t.Fatalf("overall=%q, want fail", result.Overall)
	}
	cases := map[string]string{
		"container_running": envCheckPass,
		"timezone_sync":     envCheckFail,
		"webrtc_guard":      envCheckFail,
		"webgl_enabled":     envCheckFail,
		"singbox_process":   envCheckFail,
		"dns_resolver":      envCheckFail,
		"egress_ip_match":   envCheckFail,
		"egress_transport":  envCheckWarn,
	}
	for id, want := range cases {
		c, ok := checkByID(result, id)
		if !ok {
			t.Fatalf("missing check %s", id)
		}
		if c.Status != want {
			t.Errorf("check %s status=%q, want %q (summary=%q)", id, c.Status, want, c.Summary)
		}
	}
	if c, _ := checkByID(result, "webrtc_guard"); !strings.Contains(c.Summary, "WebRTC") {
		t.Errorf("webrtc summary not descriptive: %q", c.Summary)
	}
}

func TestRunHostEnvCheckResourceVisibilityMismatchWarns(t *testing.T) {
	orig := envCheckDockerRun
	t.Cleanup(func() { envCheckDockerRun = orig })
	fake := newEnvCheckFakeDocker(t, envCheckFakeOptions{})
	envCheckDockerRun = func(ctx context.Context, args ...string) ([]byte, error) {
		if len(args) >= 3 && args[0] == "exec" && args[2] == "nproc" {
			return []byte("24\n"), nil
		}
		if strings.HasPrefix(strings.Join(args, " "), "inspect") {
			return []byte(strings.Replace(envCheckTestInspect, `"Memory":4294967296,"NanoCpus":2000000000`, `"Memory":3296722944,"NanoCpus":18000000000`, 1)), nil
		}
		return fake(ctx, args...)
	}
	result := runEnvCheckFixtureWithRunner(t, "h-1", envCheckFakeOptions{}, envCheckDockerRun)
	c, ok := checkByID(result, "resource_visibility")
	if !ok || c.Status != envCheckWarn {
		t.Fatalf("resource_visibility=%+v ok=%v, want warn", c, ok)
	}
	if result.Overall != envCheckWarn {
		t.Fatalf("overall=%q, want warn", result.Overall)
	}
}

func runEnvCheckFixtureWithRunner(t *testing.T, hostID string, opts envCheckFakeOptions, runner func(context.Context, ...string) ([]byte, error)) HostEnvCheckResult {
	t.Helper()
	orig := envCheckDockerRun
	t.Cleanup(func() { envCheckDockerRun = orig })
	envCheckDockerRun = runner
	proxyConfig := opts.proxyConfig
	if proxyConfig == "" {
		proxyConfig = `{"type":"vless","server":"203.0.113.10","server_port":443,"tls":{"enabled":true,"reality":{"enabled":true}}}`
	}
	host := repository.Host{ID: hostID, Status: "running", Timezone: "America/Los_Angeles"}
	detail := repository.HostDetail{
		Host: host,
		Bindings: []repository.BindingWithIP{{
			BindingID: "b1",
			EgressIP: repository.EgressIP{
				ID: "e1", IPAddress: "47.178.71.201", ProxyConfig: json.RawMessage(proxyConfig),
			},
		}},
	}
	return runHostEnvCheck(context.Background(), host, detail, naming.UserContainerName(host.ID))
}

func TestParseEnvCheckHelpers(t *testing.T) {
	nameservers := parseNameservers("# c\nnameserver 127.0.0.1\noptions edns0\nnameserver 8.8.8.8\n")
	if strings.Join(nameservers, ",") != "127.0.0.1,8.8.8.8" {
		t.Fatalf("parseNameservers=%v", nameservers)
	}
	uid, args, found := findSingBoxProcess("    0 root\n 9000 sing-box /usr/local/bin/sing-box run -c /run/sing-box/config.json\n")
	if !found || uid != "9000" || !strings.Contains(args, "sing-box run") {
		t.Fatalf("findSingBoxProcess=(%q,%q,%v)", uid, args, found)
	}
	if _, _, found := findSingBoxProcess(" 1000 Xvnc Xvnc :99\n"); found {
		t.Fatal("Xvnc must not be detected as sing-box")
	}
	if got := parseMemTotalBytes("MemTotal:        4194304 kB\n"); got != 4294967296 {
		t.Fatalf("parseMemTotalBytes=%d", got)
	}
	if got := expectedEgressIP(repository.HostDetail{Bindings: []repository.BindingWithIP{{
		EgressIP: repository.EgressIP{IPAddress: "0.0.0.0", DetectedIPAddress: envStrPtr("47.178.71.201")},
	}}}); got != "47.178.71.201" {
		t.Fatalf("expectedEgressIP=%q", got)
	}
}

func envStrPtr(v string) *string { return &v }

func TestAdminHostEnvCheckStoppedHostDoesNotRunDocker(t *testing.T) {
	orig := envCheckDockerRun
	called := false
	envCheckDockerRun = func(context.Context, ...string) ([]byte, error) {
		called = true
		return nil, fmt.Errorf("should not be called")
	}
	t.Cleanup(func() { envCheckDockerRun = orig })

	router := adminTestRouter(t, Dependencies{
		Logger:        slog.Default(),
		AdminHosts:    &stubHostStore{host: repository.Host{ID: "h-1", Status: "stopped"}},
		HostActions:   &stubQueuer{},
		EventRecorder: &stubEventRecorder{},
	})
	srv := httptest.NewServer(router)
	defer srv.Close()

	req, _ := nethttp.NewRequest("GET", srv.URL+"/v1/admin/hosts/h-1/env-check", nil)
	req.Header.Set("Authorization", "Bearer "+validAdminToken(t))
	resp, err := nethttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status=%d, want 200", resp.StatusCode)
	}
	var result HostEnvCheckResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if called {
		t.Fatal("stopped host must not call docker")
	}
	if result.Overall != envCheckFail || result.ContainerName != naming.UserContainerName("h-1") {
		t.Fatalf("result=%+v", result)
	}
	if len(result.Checks) != 1 || result.Checks[0].Status != envCheckFail {
		t.Fatalf("checks=%+v, want single fail check", result.Checks)
	}
}

func TestAdminHostEnvCheckRunningHostAndNotFound(t *testing.T) {
	t.Run("running returns structured result", func(t *testing.T) {
		orig := envCheckDockerRun
		t.Cleanup(func() { envCheckDockerRun = orig })
		envCheckDockerRun = newEnvCheckFakeDocker(t, envCheckFakeOptions{})

		store := &stubHostStore{
			host: repository.Host{ID: "h-1", Status: "running", Timezone: "America/Los_Angeles"},
			detail: repository.HostDetail{
				Host: repository.Host{ID: "h-1", Status: "running", Timezone: "America/Los_Angeles"},
				Bindings: []repository.BindingWithIP{{
					BindingID: "b1",
					EgressIP: repository.EgressIP{
						ID: "e1", IPAddress: "47.178.71.201",
						ProxyConfig: json.RawMessage(`{"type":"vless","server":"203.0.113.10","server_port":443,"tls":{"enabled":true}}`),
					},
				}},
			},
		}
		router := adminTestRouter(t, Dependencies{
			Logger:        slog.Default(),
			AdminHosts:    store,
			HostActions:   &stubQueuer{},
			EventRecorder: &stubEventRecorder{},
		})
		srv := httptest.NewServer(router)
		defer srv.Close()

		req, _ := nethttp.NewRequest("GET", srv.URL+"/v1/admin/hosts/h-1/env-check", nil)
		req.Header.Set("Authorization", "Bearer "+validAdminToken(t))
		resp, err := nethttp.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("status=%d", resp.StatusCode)
		}
		var result HostEnvCheckResult
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if result.Overall != envCheckPass || result.Summary.Total != 16 {
			t.Fatalf("result=%+v", result)
		}
	})

	t.Run("host not found returns 404", func(t *testing.T) {
		router := adminTestRouter(t, Dependencies{
			Logger:        slog.Default(),
			AdminHosts:    &stubHostStore{hostErr: sql.ErrNoRows},
			HostActions:   &stubQueuer{},
			EventRecorder: &stubEventRecorder{},
		})
		srv := httptest.NewServer(router)
		defer srv.Close()
		req, _ := nethttp.NewRequest("GET", srv.URL+"/v1/admin/hosts/missing/env-check", nil)
		req.Header.Set("Authorization", "Bearer "+validAdminToken(t))
		resp, err := nethttp.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != 404 {
			t.Fatalf("status=%d, want 404", resp.StatusCode)
		}
	})
}
