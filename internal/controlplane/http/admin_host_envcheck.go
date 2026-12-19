package http

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	nethttp "net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/inherelab/purebox/internal/naming"
	"github.com/inherelab/purebox/internal/store/repository"
)

const (
	envCheckPass    = "pass"
	envCheckWarn    = "warn"
	envCheckFail    = "fail"
	envCheckUnknown = "unknown"

	envCheckRequestTimeout = 35 * time.Second
	envCheckEgressTimeout  = 9 * time.Second
)

// HostEnvCheckItem 是环境检查中的单项结果。
type HostEnvCheckItem struct {
	ID      string `json:"id"`
	Group   string `json:"group"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	Summary string `json:"summary"`
	Detail  string `json:"detail,omitempty"`
	Hint    string `json:"hint,omitempty"`
}

// HostEnvCheckSummary 汇总各状态数量。
type HostEnvCheckSummary struct {
	Pass    int `json:"pass"`
	Warn    int `json:"warn"`
	Fail    int `json:"fail"`
	Unknown int `json:"unknown"`
	Total   int `json:"total"`
}

// HostEnvCheckResult 是 GET /v1/admin/hosts/{hostID}/env-check 的响应。
type HostEnvCheckResult struct {
	HostID        string              `json:"host_id"`
	ContainerName string              `json:"container_name"`
	CheckedAt     time.Time           `json:"checked_at"`
	Overall       string              `json:"overall"`
	Summary       HostEnvCheckSummary `json:"summary"`
	Checks        []HostEnvCheckItem  `json:"checks"`
}

type envCheckBuilder struct {
	result HostEnvCheckResult
}

func newEnvCheckBuilder(hostID, containerName string) *envCheckBuilder {
	return &envCheckBuilder{
		result: HostEnvCheckResult{
			HostID:        hostID,
			ContainerName: containerName,
			CheckedAt:     time.Now().UTC(),
			Checks:        make([]HostEnvCheckItem, 0, 16),
		},
	}
}

func (b *envCheckBuilder) add(group, id, title, status, summary, detail, hint string) {
	b.result.Checks = append(b.result.Checks, HostEnvCheckItem{
		ID:      id,
		Group:   group,
		Title:   title,
		Status:  status,
		Summary: summary,
		Detail:  detail,
		Hint:    hint,
	})
}

func (b *envCheckBuilder) finalize() HostEnvCheckResult {
	summary := HostEnvCheckSummary{}
	for _, c := range b.result.Checks {
		switch c.Status {
		case envCheckPass:
			summary.Pass++
		case envCheckWarn:
			summary.Warn++
		case envCheckFail:
			summary.Fail++
		default:
			summary.Unknown++
		}
	}
	summary.Total = len(b.result.Checks)
	b.result.Summary = summary
	switch {
	case summary.Fail > 0:
		b.result.Overall = envCheckFail
	case summary.Warn > 0 || summary.Unknown > 0:
		b.result.Overall = envCheckWarn
	default:
		b.result.Overall = envCheckPass
	}
	return b.result
}

// envCheckDockerRun 是 docker 命令执行 hook，便于单测注入 fake。
var envCheckDockerRun = func(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	return cmd.CombinedOutput()
}

func runEnvCheckDockerExec(ctx context.Context, containerName string, timeout time.Duration, args ...string) (string, error) {
	coordCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	fullArgs := make([]string, 0, len(args)+2)
	fullArgs = append(fullArgs, "exec", containerName)
	fullArgs = append(fullArgs, args...)
	out, err := envCheckDockerRun(coordCtx, fullArgs...)
	return strings.TrimSpace(string(out)), err
}

type envCheckInspect struct {
	ID    string `json:"Id"`
	Name  string `json:"Name"`
	State struct {
		Running bool   `json:"Running"`
		Status  string `json:"Status"`
	} `json:"State"`
	Config struct {
		Image string   `json:"Image"`
		Env   []string `json:"Env"`
	} `json:"Config"`
	HostConfig struct {
		Memory    int64 `json:"Memory"`
		NanoCpus  int64 `json:"NanoCpus"`
		CpuQuota  int64 `json:"CpuQuota"`
		CpuPeriod int64 `json:"CpuPeriod"`
	} `json:"HostConfig"`
}

// EnvCheck 处理 GET /v1/admin/hosts/{hostID}/env-check。
func (h *AdminHostsHandler) EnvCheck() nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		hostID := r.PathValue("hostID")
		host, err := h.store.GetHost(r.Context(), hostID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeJSON(w, nethttp.StatusNotFound, map[string]string{"error": "host not found"})
				return
			}
			h.logger.Error("get host for env check failed", "host_id", hostID, "error", err)
			writeJSON(w, nethttp.StatusInternalServerError, map[string]string{"error": "get host failed"})
			return
		}

		containerName := naming.UserContainerName(host.ID)
		if host.Status != "running" {
			b := newEnvCheckBuilder(host.ID, containerName)
			b.add("容器与系统", "container_running", "容器运行状态", envCheckFail,
				fmt.Sprintf("主机当前未运行（状态：%s）", host.Status), "", "请先启动主机后再执行环境检查")
			writeJSON(w, nethttp.StatusOK, b.finalize())
			return
		}

		detail, err := h.store.GetHostDetail(r.Context(), hostID)
		if err != nil {
			h.logger.Warn("get host detail for env check failed, continuing without bindings",
				"host_id", hostID, "error", err)
			detail = repository.HostDetail{Host: host}
		}

		ctx, cancel := context.WithTimeout(r.Context(), envCheckRequestTimeout)
		defer cancel()
		writeJSON(w, nethttp.StatusOK, runHostEnvCheck(ctx, host, detail, containerName))
	})
}

func runHostEnvCheck(ctx context.Context, host repository.Host, detail repository.HostDetail, containerName string) HostEnvCheckResult {
	b := newEnvCheckBuilder(host.ID, containerName)

	inspectCtx, cancelInspect := context.WithTimeout(ctx, 5*time.Second)
	inspectRaw, inspectErr := envCheckDockerRun(inspectCtx, "inspect", containerName)
	cancelInspect()
	if inspectErr != nil {
		b.add("容器与系统", "container_running", "容器运行状态", envCheckFail,
			"无法通过 docker inspect 访问容器",
			truncateEnvDetail(fmt.Sprintf("%s", strings.TrimSpace(string(inspectRaw))+" "+errString(inspectErr))),
			"确认 Docker 容器存在；如果刚完成旧版本升级，可重启控制面或重建主机")
		return b.finalize()
	}

	var inspectList []envCheckInspect
	if err := json.Unmarshal(inspectRaw, &inspectList); err != nil || len(inspectList) == 0 {
		b.add("容器与系统", "container_running", "容器运行状态", envCheckFail,
			"无法解析 docker inspect 输出", "", "确认 Docker 服务正常后重试")
		return b.finalize()
	}
	insp := inspectList[0]
	if !insp.State.Running {
		b.add("容器与系统", "container_running", "容器运行状态", envCheckFail,
			fmt.Sprintf("容器未运行（状态：%s）", insp.State.Status), "", "请启动或重建主机后再检查")
		return b.finalize()
	}
	b.add("容器与系统", "container_running", "容器运行状态", envCheckPass,
		"容器运行中", fmt.Sprintf("container=%s, image=%s", containerName, insp.Config.Image), "")

	addTimezoneCheck(b, ctx, host, insp, containerName)
	addLocaleCheck(b, insp)
	addBrowserChecks(b, ctx, containerName)
	addResourceVisibilityCheck(b, ctx, insp, containerName)
	addNetworkChecks(b, ctx, containerName)
	addEgressChecks(b, ctx, host, detail, containerName)

	return b.finalize()
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func truncateEnvDetail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 800 {
		return s[:800] + "…"
	}
	return s
}

func envValue(env []string, key string) string {
	prefix := key + "="
	for _, item := range env {
		if strings.HasPrefix(item, prefix) {
			return strings.TrimPrefix(item, prefix)
		}
	}
	return ""
}

func isUTF8Locale(v string) bool {
	u := strings.ToLower(v)
	return strings.Contains(u, "utf-8") || strings.Contains(u, "utf8")
}

func addTimezoneCheck(b *envCheckBuilder, ctx context.Context, host repository.Host, insp envCheckInspect, containerName string) {
	timezoneFile, tzErr := runEnvCheckDockerExec(ctx, containerName, 4*time.Second, "cat", "/etc/timezone")
	localtimeLink, linkErr := runEnvCheckDockerExec(ctx, containerName, 4*time.Second, "readlink", "-f", "/etc/localtime")
	tzEnv := envValue(insp.Config.Env, "TZ")
	target := strings.TrimSpace(host.Timezone)
	if target == "" {
		target = strings.TrimSpace(tzEnv)
	}
	if target == "" {
		b.add("容器与系统", "timezone_sync", "系统时区一致性", envCheckUnknown,
			"主机与容器均未配置时区，无法判定", fmt.Sprintf("TZ=%q, /etc/timezone=%q, /etc/localtime=%q", tzEnv, timezoneFile, localtimeLink),
			"为主机设置明确时区并重建主机")
		return
	}
	expectedLink := "/usr/share/zoneinfo/" + target
	ok := tzErr == nil && linkErr == nil &&
		strings.TrimSpace(tzEnv) == target &&
		strings.TrimSpace(timezoneFile) == target &&
		strings.TrimSpace(localtimeLink) == expectedLink
	detail := fmt.Sprintf("TZ=%q, /etc/timezone=%q, /etc/localtime=%q（期望 %q）",
		tzEnv, strings.TrimSpace(timezoneFile), strings.TrimSpace(localtimeLink), expectedLink)
	if tzErr != nil || linkErr != nil {
		detail += "; read errors: " + strings.TrimSpace(tzErrString(tzErr, linkErr))
	}
	if ok {
		b.add("容器与系统", "timezone_sync", "系统时区一致性", envCheckPass,
			fmt.Sprintf("系统时区与 TZ 一致（%s）", target), detail, "")
		return
	}
	b.add("容器与系统", "timezone_sync", "系统时区一致性", envCheckFail,
		"系统时区文件与环境变量不一致", detail,
		"重建或重启主机，让 entrypoint 按 TZ 同步 /etc/localtime 与 /etc/timezone；不要只在容器内手动修改（重建会丢失）")
}

func tzErrString(a, b error) string {
	parts := make([]string, 0, 2)
	if a != nil {
		parts = append(parts, "timezone="+a.Error())
	}
	if b != nil {
		parts = append(parts, "localtime="+b.Error())
	}
	return strings.Join(parts, ", ")
}

func addLocaleCheck(b *envCheckBuilder, insp envCheckInspect) {
	lang := envValue(insp.Config.Env, "LANG")
	language := envValue(insp.Config.Env, "LANGUAGE")
	lcAll := envValue(insp.Config.Env, "LC_ALL")
	detail := fmt.Sprintf("LANG=%q, LANGUAGE=%q, LC_ALL=%q", lang, language, lcAll)
	ok := isUTF8Locale(lang) && (lcAll == "" || isUTF8Locale(lcAll))
	if ok {
		summary := lang
		if lcAll != "" {
			summary += " / LC_ALL=" + lcAll
		}
		if language != "" {
			summary += "（LANGUAGE=" + language + "）"
		}
		b.add("容器与系统", "locale_env", "语言与编码", envCheckPass, summary, detail, "")
		return
	}
	b.add("容器与系统", "locale_env", "语言与编码", envCheckFail,
		"语言环境不是 UTF-8 或缺少 LANG", detail,
		"使用默认 managed-user 镜像并重建主机（期望 LANG/LC_ALL 为 en_US.UTF-8）")
}

func addBrowserChecks(b *envCheckBuilder, ctx context.Context, containerName string) {
	script, scriptErr := runEnvCheckDockerExec(ctx, containerName, 4*time.Second, "cat", "/usr/local/bin/launch-chromium.sh")
	policyRaw, policyErr := runEnvCheckDockerExec(ctx, containerName, 4*time.Second, "cat", "/etc/chromium/policies/managed/cloud-cli-proxy.json")
	addWebRTCCheck(b, script, scriptErr, policyRaw, policyErr)
	addWebGLCheck(b, script, scriptErr)
}

func addWebRTCCheck(b *envCheckBuilder, script string, scriptErr error, policyRaw string, policyErr error) {
	if scriptErr != nil {
		b.add("浏览器环境", "webrtc_guard", "WebRTC 防泄漏", envCheckFail,
			"无法读取 Chromium 启动脚本 /usr/local/bin/launch-chromium.sh",
			truncateEnvDetail(script+" "+errString(scriptErr)),
			"更新/重建主机镜像，确认 launch-chromium.sh 已包含 WebRTC 防泄漏配置")
		return
	}

	hasBadMdnsFlag := strings.Contains(script, "WebRtcHideLocalIpsWithMdns")
	scriptHasPolicy := strings.Contains(script, "disable_non_proxied_udp")
	policyValue := ""
	if policyErr == nil {
		var policy map[string]any
		if err := json.Unmarshal([]byte(policyRaw), &policy); err == nil {
			if v, ok := policy["WebRtcIPHandlingPolicy"].(string); ok {
				policyValue = strings.TrimSpace(v)
			}
		}
	}
	policyOK := policyValue == "disable_non_proxied_udp"

	if hasBadMdnsFlag {
		b.add("浏览器环境", "webrtc_guard", "WebRTC 防泄漏", envCheckFail,
			"Chromium 禁用了 WebRTC mDNS 隐藏，可能泄露容器 tun0 地址（198.18.0.1）",
			"launch-chromium.sh 仍包含 WebRtcHideLocalIpsWithMdns",
			"移除 --disable-features=WebRtcHideLocalIpsWithMdns（更新镜像后重建主机）")
		return
	}
	if !policyOK && !scriptHasPolicy {
		b.add("浏览器环境", "webrtc_guard", "WebRTC 防泄漏", envCheckFail,
			"未配置 WebRTC 非代理 UDP 禁用策略",
			fmt.Sprintf("policy=%q, policyErr=%v", policyValue, policyErr),
			"确保镜像包含 /etc/chromium/policies/managed/cloud-cli-proxy.json（WebRtcIPHandlingPolicy=disable_non_proxied_udp）或启动参数 --force-webrtc-ip-handling-policy=disable_non_proxied_udp，并重建主机")
		return
	}
	summary := "WebRTC mDNS 隐藏已开启，非代理 UDP 已禁用"
	detail := fmt.Sprintf("WebRtcHideLocalIpsWithMdns absent, policy=%q, scriptPolicyFlag=%v", policyValue, scriptHasPolicy)
	b.add("浏览器环境", "webrtc_guard", "WebRTC 防泄漏", envCheckPass, summary, detail, "")
}

func addWebGLCheck(b *envCheckBuilder, script string, scriptErr error) {
	if scriptErr != nil {
		b.add("浏览器环境", "webgl_enabled", "WebGL / SwiftShader", envCheckFail,
			"无法读取 Chromium 启动脚本", truncateEnvDetail(errString(scriptErr)),
			"更新/重建主机镜像")
		return
	}
	disabledGPU := strings.Contains(script, "--disable-gpu") || strings.Contains(script, "--use-gl=disabled")
	hasSwiftShader := strings.Contains(script, "--enable-unsafe-swiftshader")
	if disabledGPU || !hasSwiftShader {
		b.add("浏览器环境", "webgl_enabled", "WebGL / SwiftShader", envCheckFail,
			"WebGL 可能不可用（存在 --disable-gpu / --use-gl=disabled 或缺少 SwiftShader 开关）",
			fmt.Sprintf("disableGpu/useGlDisabled=%v, enable-unsafe-swiftshader=%v", disabledGPU, hasSwiftShader),
			"更新到包含 --enable-unsafe-swiftshader 且无 --disable-gpu 的镜像并重建主机")
		return
	}
	b.add("浏览器环境", "webgl_enabled", "WebGL / SwiftShader", envCheckPass,
		"已启用 SwiftShader WebGL/WebGL2", "--enable-unsafe-swiftshader 已存在，未禁用 GPU", "")
}

func addResourceVisibilityCheck(b *envCheckBuilder, ctx context.Context, insp envCheckInspect, containerName string) {
	nprocOut, nprocErr := runEnvCheckDockerExec(ctx, containerName, 4*time.Second, "nproc")
	meminfo, memErr := runEnvCheckDockerExec(ctx, containerName, 4*time.Second, "cat", "/proc/meminfo")
	if nprocErr != nil || memErr != nil {
		b.add("浏览器环境", "resource_visibility", "浏览器可见资源（指纹一致性）", envCheckUnknown,
			"无法读取容器内可见 CPU/内存",
			truncateEnvDetail(fmt.Sprintf("nproc err=%v, meminfo err=%v", nprocErr, memErr)),
			"稍后重试；确认 docker exec 可用")
		return
	}
	visibleCPU, errCPU := strconv.Atoi(strings.TrimSpace(nprocOut))
	visibleMemBytes := parseMemTotalBytes(meminfo)
	if errCPU != nil || visibleMemBytes <= 0 {
		b.add("浏览器环境", "resource_visibility", "浏览器可见资源（指纹一致性）", envCheckUnknown,
			"无法解析容器内可见 CPU/内存",
			fmt.Sprintf("nproc=%q, memTotal=%d", strings.TrimSpace(nprocOut), visibleMemBytes),
			"稍后重试")
		return
	}

	quotaCPU := hostQuotaCPU(insp)
	quotaMemBytes := insp.HostConfig.Memory
	if quotaCPU <= 0 && quotaMemBytes <= 0 {
		b.add("浏览器环境", "resource_visibility", "浏览器可见资源（指纹一致性）", envCheckUnknown,
			"未设置 Docker CPU/内存配额，无法与浏览器可见资源比较",
			fmt.Sprintf("visibleCPU=%d, visibleMem=%.1f GiB", visibleCPU, float64(visibleMemBytes)/1024/1024/1024),
			"为容器设置明确 CPU/内存配额后重建主机")
		return
	}

	cpuMismatch := quotaCPU > 0 && math.Abs(float64(visibleCPU)-quotaCPU) > 0.5
	memMismatch := quotaMemBytes > 0 && float64(visibleMemBytes) > float64(quotaMemBytes)*1.05
	detail := fmt.Sprintf("容器内可见：%d 核 / %.1f GiB；Docker 配额：%s 核 / %.1f GiB",
		visibleCPU, float64(visibleMemBytes)/1024/1024/1024, formatQuotaCPU(quotaCPU), float64(quotaMemBytes)/1024/1024/1024)
	if cpuMismatch || memMismatch {
		b.add("浏览器环境", "resource_visibility", "浏览器可见资源（指纹一致性）", envCheckWarn,
			"浏览器可见资源与容器配额不一致", detail,
			"CPU 可通过调整配额/宿主机可见核数或 cpuset 对齐；内存/deviceMemory 需在 WSL2/VM 层调整可见内存。最简做法是在面板创建主机时将资源限制对齐当前 Docker/WSL2 可见资源（创建弹窗已默认填入并显示当前可见值）")
		return
	}
	b.add("浏览器环境", "resource_visibility", "浏览器可见资源（指纹一致性）", envCheckPass,
		"容器内可见资源与 Docker 配额基本一致", detail, "")
}

func formatQuotaCPU(v float64) string {
	if v <= 0 {
		return "未限制"
	}
	if math.Abs(v-math.Round(v)) < 0.01 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(v, 'f', 1, 64)
}

func hostQuotaCPU(insp envCheckInspect) float64 {
	if insp.HostConfig.NanoCpus > 0 {
		return float64(insp.HostConfig.NanoCpus) / 1e9
	}
	if insp.HostConfig.CpuQuota > 0 && insp.HostConfig.CpuPeriod > 0 {
		return float64(insp.HostConfig.CpuQuota) / float64(insp.HostConfig.CpuPeriod)
	}
	return 0
}

func parseMemTotalBytes(meminfo string) int64 {
	for _, line := range strings.Split(meminfo, "\n") {
		if !strings.HasPrefix(line, "MemTotal:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0
		}
		kb, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return 0
		}
		return kb * 1024
	}
	return 0
}

func addNetworkChecks(b *envCheckBuilder, ctx context.Context, containerName string) {
	addSingBoxProcessCheck(b, ctx, containerName)
	addTunRouteCheck(b, ctx, containerName)
	addNftCheck(b, ctx, containerName)
	addDNSResolverCheck(b, ctx, containerName)
	addDNSResolutionCheck(b, ctx, containerName)
	addPublicDNSBlockedCheck(b, ctx, containerName)
	addIPv6Check(b, ctx, containerName)
}

func addSingBoxProcessCheck(b *envCheckBuilder, ctx context.Context, containerName string) {
	psOut, err := runEnvCheckDockerExec(ctx, containerName, 4*time.Second, "ps", "-eo", "uid=,comm=,args=")
	if err != nil {
		b.add("网络与防泄漏", "singbox_process", "sing-box 运行与降权", envCheckFail,
			"无法读取容器内进程列表", truncateEnvDetail(errString(err)),
			"确认容器正常运行；重建主机以恢复 entrypoint")
		return
	}
	uid, args, found := findSingBoxProcess(psOut)
	if !found {
		b.add("网络与防泄漏", "singbox_process", "sing-box 运行与降权", envCheckFail,
			"未发现运行中的 sing-box 进程", "",
			"重建或启动主机；entrypoint 应在启动时以 uid=9000 拉起 sing-box（fail-closed）")
		return
	}
	if uid != "9000" {
		b.add("网络与防泄漏", "singbox_process", "sing-box 运行与降权", envCheckFail,
			fmt.Sprintf("sing-box 未按预期降权运行（uid=%s，期望 9000）", uid), args,
			"重建/升级主机镜像；entrypoint 必须通过 setpriv 将 sing-box 降到 uid=9000")
		return
	}
	b.add("网络与防泄漏", "singbox_process", "sing-box 运行与降权", envCheckPass,
		"sing-box 运行中（uid=9000）", args, "")
}

func findSingBoxProcess(psOut string) (uid, args string, found bool) {
	for _, line := range strings.Split(psOut, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		comm := fields[1]
		cmdArgs := strings.Join(fields[2:], " ")
		if comm == "sing-box" || strings.Contains(cmdArgs, "/sing-box run") {
			return fields[0], strings.TrimSpace(cmdArgs), true
		}
	}
	return "", "", false
}

func addTunRouteCheck(b *envCheckBuilder, ctx context.Context, containerName string) {
	addrOut, addrErr := runEnvCheckDockerExec(ctx, containerName, 4*time.Second, "ip", "-4", "-o", "addr", "show")
	ruleOut, ruleErr := runEnvCheckDockerExec(ctx, containerName, 4*time.Second, "ip", "rule", "show")
	routeOut, routeErr := runEnvCheckDockerExec(ctx, containerName, 4*time.Second, "ip", "route", "show", "table", "2022")
	if addrErr != nil || ruleErr != nil || routeErr != nil {
		b.add("网络与防泄漏", "tun_route", "TUN 与策略路由", envCheckFail,
			"无法读取容器接口/策略路由信息",
			truncateEnvDetail(fmt.Sprintf("addrErr=%v, ruleErr=%v, routeErr=%v", addrErr, ruleErr, routeErr)),
			"确认容器内 iproute2 正常；重启/重建主机以应用 entrypoint 路由修复")
		return
	}
	tunOK := strings.Contains(addrOut, "tun0") && strings.Contains(addrOut, "198.18.0.1/30")
	ruleOK := strings.Contains(ruleOut, "uidrange 9000-9000 lookup main") && strings.Contains(ruleOut, "lookup 2022")
	routeOK := strings.Contains(routeOut, "default") && strings.Contains(routeOut, "dev tun0")
	if tunOK && ruleOK && routeOK {
		tunLine := ""
		for _, line := range strings.Split(addrOut, "\n") {
			if strings.Contains(line, "tun0") && strings.Contains(line, "198.18.0.1/30") {
				tunLine = strings.TrimSpace(line)
				break
			}
		}
		b.add("网络与防泄漏", "tun_route", "TUN 与策略路由", envCheckPass,
			"tun0 198.18.0.1/30 已创建，策略路由 table 2022 默认经 tun0（uid 9000 走 main）", tunLine, "")
		return
	}
	var missing []string
	if !tunOK {
		missing = append(missing, "tun0 198.18.0.1/30")
	}
	if !ruleOK {
		missing = append(missing, "ip rule 8999(uid 9000→main)/9001(table 2022)")
	}
	if !routeOK {
		missing = append(missing, "table 2022 default dev tun0")
	}
	b.add("网络与防泄漏", "tun_route", "TUN 与策略路由", envCheckFail,
		"TUN/策略路由配置不完整："+strings.Join(missing, "、"),
		truncateEnvDetail("addr="+addrOut+"\nrule="+ruleOut+"\nroute2022="+routeOut),
		"重启或重建主机，让 entrypoint 重新创建 tun0 并修正策略路由；切勿手动关闭 sing-box fail-closed")
}

func addNftCheck(b *envCheckBuilder, ctx context.Context, containerName string) {
	nftOut, err := runEnvCheckDockerExec(ctx, containerName, 5*time.Second, "nft", "list", "table", "inet", "cloud_proxy_v4")
	if err != nil {
		b.add("网络与防泄漏", "nft_firewall", "nft 默认拒绝与 DNS/mDNS 阻断", envCheckFail,
			"无法读取 nft 规则表 inet cloud_proxy_v4",
			truncateEnvDetail(nftOut+" "+errString(err)),
			"重启/重建主机以重新应用 /etc/cloud-claude/default-deny.nft")
		return
	}
	required := []struct{ label, needle string }{
		{"table inet cloud_proxy_v4", "table inet cloud_proxy_v4"},
		{"默认策略 drop", "policy drop"},
		{"放行 tun0", `oifname "tun0"`},
		{"放行 sing-box uid 9000", "skuid 9000"},
		{"阻断外部 DNS UDP/53", "extdns-udp-drop"},
		{"阻断外部 DNS TCP/53,853", "extdns-tcp-drop"},
		{"阻断 link-local 169.254.0.0/16", "169.254.0.0/16"},
		{"阻断 mDNS 5353", "mdns-drop"},
		{"阻断 LLMNR 5355", "llmnr-drop"},
		{"阻断 NetBIOS 137", "netbios-ns-drop"},
		{"阻断 NetBIOS 138", "netbios-dgm-drop"},
		{"兜底 default-deny-tail", "default-deny-tail"},
	}
	var missing []string
	for _, req := range required {
		if !strings.Contains(nftOut, req.needle) {
			missing = append(missing, req.label)
		}
	}
	if len(missing) > 0 {
		b.add("网络与防泄漏", "nft_firewall", "nft 默认拒绝与 DNS/mDNS 阻断", envCheckFail,
			"nft 规则缺失或不完整："+strings.Join(missing, "、"), "",
			"重启或重建主机重新应用 default-deny.nft；不要修改 /etc/cloud-claude/default-deny.nft")
		return
	}
	b.add("网络与防泄漏", "nft_firewall", "nft 默认拒绝与 DNS/mDNS 阻断", envCheckPass,
		"默认策略 drop，tun0/uid9000 放行，外部 DNS/link-local/mDNS/LLMNR/NetBIOS 已阻断",
		"table inet cloud_proxy_v4 policy drop，放行/阻断规则完整", "")
}

func addDNSResolverCheck(b *envCheckBuilder, ctx context.Context, containerName string) {
	resolv, err := runEnvCheckDockerExec(ctx, containerName, 4*time.Second, "cat", "/etc/resolv.conf")
	if err != nil {
		b.add("网络与防泄漏", "dns_resolver", "DNS 解析入口", envCheckFail,
			"无法读取 /etc/resolv.conf", truncateEnvDetail(errString(err)),
			"重启/重建主机以重新锁定 resolv.conf 到 127.0.0.1")
		return
	}
	nameservers := parseNameservers(resolv)
	if len(nameservers) == 1 && nameservers[0] == "127.0.0.1" {
		b.add("网络与防泄漏", "dns_resolver", "DNS 解析入口", envCheckPass,
			"nameserver 仅指向 127.0.0.1（sing-box DNS stub）", strings.Join(nameservers, ", "), "")
		return
	}
	summary := "DNS 解析入口不是仅指向 127.0.0.1"
	if len(nameservers) == 0 {
		summary = "未配置 nameserver"
	} else if len(nameservers) > 1 {
		summary = "存在多个 nameserver，可能有 DNS 旁路/泄漏"
	}
	b.add("网络与防泄漏", "dns_resolver", "DNS 解析入口", envCheckFail, summary,
		"nameservers="+strings.Join(nameservers, ", "),
		"重启或重建主机，让 entrypoint 将 /etc/resolv.conf 锁定为仅 nameserver 127.0.0.1；不要手动添加公共 DNS")
}

func parseNameservers(raw string) []string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if !strings.HasPrefix(line, "nameserver") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			out = append(out, fields[1])
		}
	}
	return out
}

func addDNSResolutionCheck(b *envCheckBuilder, ctx context.Context, containerName string) {
	out, err := runEnvCheckDockerExec(ctx, containerName, 6*time.Second, "getent", "ahostsv4", "example.com")
	if err != nil || strings.TrimSpace(out) == "" {
		detail := truncateEnvDetail(strings.TrimSpace(out) + " " + errString(err))
		b.add("网络与防泄漏", "dns_resolution", "DNS 解析可用性", envCheckFail,
			"通过容器 DNS 解析 example.com 失败", detail,
			"检查 sing-box 运行状态与出口代理连通性；可先重启容器/主机")
		return
	}
	ip := ""
	fields := strings.Fields(out)
	if len(fields) > 0 {
		ip = fields[0]
	}
	b.add("网络与防泄漏", "dns_resolution", "DNS 解析可用性", envCheckPass,
		"通过 127.0.0.1 → sing-box 解析成功", "example.com → "+ip, "")
}

func addPublicDNSBlockedCheck(b *envCheckBuilder, ctx context.Context, containerName string) {
	out, err := runEnvCheckDockerExec(ctx, containerName, 6*time.Second, "timeout", "3", "dig", "+time=1", "+tries=1", "+short", "@8.8.8.8", "example.com")
	lowerOut := strings.ToLower(out)
	if strings.Contains(lowerOut, "executable file not found") || strings.Contains(lowerOut, "no such file or directory") || strings.Contains(lowerOut, "command not found") {
		b.add("网络与防泄漏", "public_dns_blocked", "公网 DNS 旁路阻断", envCheckUnknown,
			"容器内缺少 dig，无法检测公网 DNS 阻断", truncateEnvDetail(out),
			"使用默认镜像（含 dnsutils）或手动确认 dig @8.8.8.8 超时/被拒绝")
		return
	}
	hasAnswer := false
	for _, field := range strings.Fields(out) {
		if net.ParseIP(strings.TrimSpace(field)) != nil {
			hasAnswer = true
			break
		}
	}
	if hasAnswer {
		b.add("网络与防泄漏", "public_dns_blocked", "公网 DNS 旁路阻断", envCheckFail,
			"可直接向 8.8.8.8:53 解析域名，存在 DNS 旁路泄漏", truncateEnvDetail(out),
			"检查 nft extdns-udp-drop/tcp-drop 规则并重启容器；禁止放行外部 53/853")
		return
	}
	detail := "dig @8.8.8.8 无应答"
	if err != nil {
		detail = "dig @8.8.8.8 被拒绝或超时"
	}
	b.add("网络与防泄漏", "public_dns_blocked", "公网 DNS 旁路阻断", envCheckPass,
		"直接访问 8.8.8.8:53 被阻断", detail, "")
}

func addIPv6Check(b *envCheckBuilder, ctx context.Context, containerName string) {
	out, err := runEnvCheckDockerExec(ctx, containerName, 4*time.Second, "cat", "/proc/sys/net/ipv6/conf/all/disable_ipv6")
	val := strings.TrimSpace(out)
	if err != nil {
		b.add("网络与防泄漏", "ipv6_disabled", "IPv6 禁用", envCheckFail,
			"无法读取 IPv6 disable_ipv6 状态", truncateEnvDetail(errString(err)),
			"重建/重启主机；entrypoint 会执行 sysctl net.ipv6.conf.all.disable_ipv6=1")
		return
	}
	if val == "1" {
		b.add("网络与防泄漏", "ipv6_disabled", "IPv6 禁用", envCheckPass,
			"IPv6 已禁用（disable_ipv6=1）", "", "")
		return
	}
	b.add("网络与防泄漏", "ipv6_disabled", "IPv6 禁用", envCheckFail,
		fmt.Sprintf("IPv6 未禁用（disable_ipv6=%s）", val), "",
		"重建/重启主机，确认容器内 /proc/sys/net/ipv6/conf/all/disable_ipv6=1")
}

func addEgressChecks(b *envCheckBuilder, ctx context.Context, host repository.Host, detail repository.HostDetail, containerName string) {
	expectedIP := expectedEgressIP(detail)

	type sourceResult struct {
		label string
		url   string
		ip    string
		err   string
	}
	sources := []struct {
		label string
		url   string
	}{
		{label: "ip.me", url: "https://ip.me"},
		{label: "ifconfig.io", url: "https://ifconfig.io"},
		{label: "ipinfo.io", url: "https://ipinfo.io/ip"},
	}

	results := make([]sourceResult, len(sources))
	var wg sync.WaitGroup
	for i, src := range sources {
		wg.Add(1)
		go func(i int, label, url string) {
			defer wg.Done()
			out, err := runEnvCheckDockerExec(ctx, containerName, envCheckEgressTimeout,
				"curl", "-x", "socks5h://127.0.0.1:1080", "-4", "--max-time", "7", "-sS", url)
			ip := ""
			for _, field := range strings.Fields(out) {
				if net.ParseIP(strings.TrimSpace(field)) != nil {
					ip = strings.TrimSpace(field)
					break
				}
			}
			if err != nil || ip == "" {
				results[i] = sourceResult{label: label, url: url, err: truncateEnvDetail(out + " " + errString(err))}
				return
			}
			results[i] = sourceResult{label: label, url: url, ip: ip}
		}(i, src.label, src.url)
	}

	var ipAPIResult struct {
		raw string
		err error
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		out, err := runEnvCheckDockerExec(ctx, containerName, envCheckEgressTimeout,
			"curl", "-x", "socks5h://127.0.0.1:1080", "-4", "--max-time", "7", "-sS",
			"http://ip-api.com/json/?fields=status,country,regionName,city,timezone,proxy,hosting,mobile,query")
		ipAPIResult.raw = out
		ipAPIResult.err = err
	}()
	wg.Wait()

	// 出口 IP 匹配
	detailParts := make([]string, 0, len(results))
	validIPs := make(map[string]int)
	for _, r := range results {
		if r.ip != "" {
			validIPs[r.ip]++
			detailParts = append(detailParts, r.label+"="+r.ip)
		} else {
			detailParts = append(detailParts, r.label+"=<失败>")
		}
	}
	ipDetail := strings.Join(detailParts, ", ")
	switch len(validIPs) {
	case 0:
		b.add("出口与传输", "egress_ip_match", "出口 IP 一致性", envCheckFail,
			"无法通过本机 SOCKS5 探测出口 IP（代理或外网不可达）", ipDetail,
			"确认 sing-box 正常运行且 127.0.0.1:1080 可连接、出口代理可用；稍后重试")
	case 1:
		var actual string
		for ip := range validIPs {
			actual = ip
		}
		if expectedIP == "" {
			b.add("出口与传输", "egress_ip_match", "出口 IP 一致性", envCheckWarn,
				fmt.Sprintf("实际出口 IP %s，但主机未记录预期出口 IP", actual), ipDetail,
				"为主机绑定出口 IP 并重新探测出口，确保记录预期 IP")
		} else if actual == expectedIP {
			b.add("出口与传输", "egress_ip_match", "出口 IP 一致性", envCheckPass,
				fmt.Sprintf("出口 IP %s 与绑定预期一致", actual), ipDetail, "")
		} else {
			b.add("出口与传输", "egress_ip_match", "出口 IP 一致性", envCheckFail,
				fmt.Sprintf("出口 IP 不一致：实际 %s，绑定预期 %s", actual, expectedIP), ipDetail,
				"检查出口 IP 绑定与代理配置，避免流量从非预期出口泄漏；必要时重新分配出口 IP 并重建主机")
		}
	default:
		b.add("出口与传输", "egress_ip_match", "出口 IP 一致性", envCheckFail,
			"多源探测得到不同出口 IP，出口不稳定或存在泄漏", ipDetail,
			"检查出口代理配置及主机出网路径，确认所有流量走同一绑定出口 IP")
	}

	// 出口 IP 属性（地区、时区、代理/机房标记）
	addEgressAttributesCheck(b, host, expectedIP, ipAPIResult.raw, ipAPIResult.err)

	// 传输加密
	addEgressTransportCheck(b, detail)
}

type ipAPIResponse struct {
	Status     string `json:"status"`
	Country    string `json:"country"`
	RegionName string `json:"regionName"`
	City       string `json:"city"`
	Timezone   string `json:"timezone"`
	Proxy      bool   `json:"proxy"`
	Hosting    bool   `json:"hosting"`
	Mobile     bool   `json:"mobile"`
	Query      string `json:"query"`
}

func addEgressAttributesCheck(b *envCheckBuilder, host repository.Host, expectedIP, raw string, err error) {
	if err != nil {
		b.add("出口与传输", "egress_ip_attributes", "出口 IP 地区与代理标记", envCheckUnknown,
			"出口 IP 属性检测不可用（ip-api 请求失败）", truncateEnvDetail(raw+" "+errString(err)),
			"可稍后重试，或在浏览器打开 ipleak.net / ip-api.com 手工确认出口 IP 属性")
		return
	}
	var resp ipAPIResponse
	if jsonErr := json.Unmarshal([]byte(raw), &resp); jsonErr != nil || resp.Status != "success" {
		b.add("出口与传输", "egress_ip_attributes", "出口 IP 地区与代理标记", envCheckUnknown,
			"出口 IP 属性检测返回异常", truncateEnvDetail(raw),
			"可稍后重试，或在浏览器打开 ipleak.net / ip-api.com 手工确认")
		return
	}
	detail := fmt.Sprintf("IP=%s, %s/%s/%s, timezone=%s, proxy=%v, hosting=%v, mobile=%v",
		resp.Query, resp.Country, resp.RegionName, resp.City, resp.Timezone, resp.Proxy, resp.Hosting, resp.Mobile)
	location := strings.Trim(strings.Join([]string{resp.Country, resp.RegionName, resp.City}, " / "), " /")
	if location == "" {
		location = resp.Query
	}
	if resp.Proxy || resp.Hosting {
		b.add("出口与传输", "egress_ip_attributes", "出口 IP 地区与代理标记", envCheckWarn,
			fmt.Sprintf("出口 IP 被标记为代理/机房（%s）", location), detail,
			"风控可能识别为代理环境；建议更换住宅/干净出口 IP，并核对出口 IP 归属")
		return
	}
	if host.Timezone != "" && resp.Timezone != "" && resp.Timezone != host.Timezone {
		b.add("出口与传输", "egress_ip_attributes", "出口 IP 地区与代理标记", envCheckWarn,
			fmt.Sprintf("出口 IP 时区（%s）与主机时区（%s）不一致", resp.Timezone, host.Timezone), detail,
			"调整主机时区或更换与该地区时区一致的出口 IP，避免时区不一致暴露")
		return
	}
	summary := location
	if resp.Timezone != "" {
		summary += "，时区 " + resp.Timezone
	}
	summary += "，无代理/机房标记"
	b.add("出口与传输", "egress_ip_attributes", "出口 IP 地区与代理标记", envCheckPass,
		summary, detail, "")
}

func expectedEgressIP(detail repository.HostDetail) string {
	if len(detail.Bindings) == 0 {
		return ""
	}
	e := detail.Bindings[0].EgressIP
	if e.DetectedIPAddress != nil {
		ip := strings.TrimSpace(*e.DetectedIPAddress)
		if ip != "" && ip != "0.0.0.0" && net.ParseIP(ip) != nil {
			return ip
		}
	}
	ip := strings.TrimSpace(e.IPAddress)
	if ip != "" && ip != "0.0.0.0" && net.ParseIP(ip) != nil {
		return ip
	}
	return ""
}

func addEgressTransportCheck(b *envCheckBuilder, detail repository.HostDetail) {
	if len(detail.Bindings) == 0 || len(detail.Bindings[0].EgressIP.ProxyConfig) == 0 {
		b.add("出口与传输", "egress_transport", "出口传输加密", envCheckUnknown,
			"未找到出口代理配置，无法检查传输加密", "",
			"为主机绑定带完整 proxy_config 的出口 IP 后重新检查")
		return
	}
	var cfg struct {
		Type       string `json:"type"`
		Server     string `json:"server"`
		ServerPort int    `json:"server_port"`
		TLS        *struct {
			Enabled bool `json:"enabled"`
			Reality struct {
				Enabled bool `json:"enabled"`
			} `json:"reality"`
		} `json:"tls"`
		Transport map[string]any `json:"transport"`
	}
	if err := json.Unmarshal(detail.Bindings[0].EgressIP.ProxyConfig, &cfg); err != nil {
		b.add("出口与传输", "egress_transport", "出口传输加密", envCheckUnknown,
			"出口代理配置不是有效 JSON，无法检查传输加密", errString(err),
			"在控制面重新编辑出口 IP 的代理配置")
		return
	}
	tlsEnabled := cfg.TLS != nil && (cfg.TLS.Enabled || cfg.TLS.Reality.Enabled)
	realityEnabled := cfg.TLS != nil && cfg.TLS.Reality.Enabled
	transport := ""
	if cfg.Transport != nil {
		if v, ok := cfg.Transport["type"].(string); ok {
			transport = v
		}
	}
	detailText := fmt.Sprintf("type=%s, server=%s:%d, tls=%v, reality=%v", cfg.Type, cfg.Server, cfg.ServerPort, tlsEnabled, realityEnabled)
	if transport != "" {
		detailText += ", transport=" + transport
	}

	switch cfg.Type {
	case "vless":
		if tlsEnabled {
			summary := "VLESS 出口已启用 TLS"
			if realityEnabled {
				summary = "VLESS + REALITY 已启用"
			}
			b.add("出口与传输", "egress_transport", "出口传输加密", envCheckPass, summary, detailText, "")
			return
		}
		b.add("出口与传输", "egress_transport", "出口传输加密", envCheckWarn,
			"VLESS 出口未启用 TLS/REALITY（明文传输）", detailText,
			"请更换为支持 TLS 或 REALITY 的出口节点（如 VLESS+Reality）；明文 VLESS 仅供临时排查，不建议长期使用")
	case "trojan":
		if tlsEnabled {
			b.add("出口与传输", "egress_transport", "出口传输加密", envCheckPass,
				"Trojan 出口已启用 TLS", detailText, "")
			return
		}
		b.add("出口与传输", "egress_transport", "出口传输加密", envCheckWarn,
			"Trojan 出口未启用 TLS（明文传输）", detailText,
			"请更换为启用 TLS 的 Trojan 出口节点")
	case "vmess":
		summary := "VMess 协议加密出口"
		if tlsEnabled {
			summary += "（外层 TLS 已启用）"
		}
		b.add("出口与传输", "egress_transport", "出口传输加密", envCheckPass, summary, detailText, "")
	case "shadowsocks":
		b.add("出口与传输", "egress_transport", "出口传输加密", envCheckPass,
			"Shadowsocks 协议加密出口", detailText, "")
	case "http", "socks":
		if tlsEnabled {
			b.add("出口与传输", "egress_transport", "出口传输加密", envCheckPass,
				strings.ToUpper(cfg.Type)+" 代理已启用 TLS", detailText, "")
			return
		}
		b.add("出口与传输", "egress_transport", "出口传输加密", envCheckWarn,
			strings.ToUpper(cfg.Type)+" 代理未启用 TLS（明文传输）", detailText,
			"请更换为启用 TLS 的代理出口，或改用加密协议出口")
	default:
		b.add("出口与传输", "egress_transport", "出口传输加密", envCheckUnknown,
			fmt.Sprintf("未知出口协议类型 %q", cfg.Type), detailText,
			"检查出口 IP 的代理配置")
	}
}
