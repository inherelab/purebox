package http

import (
	"context"
	"fmt"
	"math"
	nethttp "net/http"
	"os/exec"
	"strconv"
	"strings"
)

// HostResourceDefaults 是创建主机时的推荐资源默认值。
//
// 默认值根据当前 Docker daemon 可见的 CPU/内存计算：
//   - CPU 取 Docker info NCPU；
//   - 内存取 Docker info MemTotal 并向上取整到整 GiB（如 24033 MiB -> 24 GB）；
//   - PidsLimit 使用平台默认值。
//
// 这样新主机的 cgroup 配额与浏览器在容器内看到的可见资源保持一致，
// 避免 navigator.hardwareConcurrency / deviceMemory 与配额不一致。
type HostResourceDefaults struct {
	CPULimit           int    `json:"cpu_limit"`
	MemoryLimitMB      int    `json:"memory_limit_mb"`
	PidsLimit          int    `json:"pids_limit"`
	Detected           bool   `json:"detected"`
	VisibleNCPU        int    `json:"visible_ncpu,omitempty"`
	VisibleMemoryBytes int64  `json:"visible_memory_bytes,omitempty"`
	VisibleMemoryMB    int    `json:"visible_memory_mb,omitempty"`
	Hint               string `json:"hint,omitempty"`
}

// dockerHostResourceInfo 返回 Docker daemon 可见的 CPU 核数与内存字节数。
// 抽成包级变量便于单元测试注入 fake。
var dockerHostResourceInfo = func(ctx context.Context) (ncpu int, memBytes int64, err error) {
	cmd := exec.CommandContext(ctx, "docker", "info", "--format", "{{.NCPU}}|{{.MemTotal}}")
	out, err := cmd.Output()
	if err != nil {
		return 0, 0, err
	}
	parts := strings.Split(strings.TrimSpace(string(out)), "|")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("unexpected docker info output: %q", strings.TrimSpace(string(out)))
	}
	ncpu, err = strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, 0, fmt.Errorf("parse docker NCPU: %w", err)
	}
	memBytes, err = strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("parse docker MemTotal: %w", err)
	}
	if ncpu <= 0 || memBytes <= 0 {
		return 0, 0, fmt.Errorf("invalid docker resources: ncpu=%d mem=%d", ncpu, memBytes)
	}
	return ncpu, memBytes, nil
}

func detectHostResourceDefaults(ctx context.Context) HostResourceDefaults {
	res := HostResourceDefaults{
		CPULimit:      int(defaultHostCPULimit),
		MemoryLimitMB: defaultHostMemoryLimitMB,
		PidsLimit:     defaultHostPidsLimit,
	}
	ncpu, memBytes, err := dockerHostResourceInfo(ctx)
	if err != nil || ncpu <= 0 || memBytes <= 0 {
		return res
	}
	cpu := ncpu
	if cpu > 64 {
		cpu = 64
	}
	if cpu < 1 {
		cpu = 1
	}
	// 向上取整到整 GiB，和 WSL2/桌面常见规格（16/24/32 GB）对齐。
	memGB := int(math.Ceil(float64(memBytes) / (1024 * 1024 * 1024)))
	if memGB < 1 {
		memGB = 1
	}
	memMB := memGB * 1024
	if memMB > 262144 {
		memMB = 262144
	}
	visibleMemMB := int(math.Ceil(float64(memBytes) / (1024 * 1024)))

	res.CPULimit = cpu
	res.MemoryLimitMB = memMB
	res.Detected = true
	res.VisibleNCPU = ncpu
	res.VisibleMemoryBytes = memBytes
	res.VisibleMemoryMB = visibleMemMB
	res.Hint = fmt.Sprintf("当前 Docker/WSL2 可见资源：%d 核 / %.1f GiB；已默认填入 %d 核 / %s 以保持容器配额与可见资源一致",
		ncpu, float64(memBytes)/(1024*1024*1024), cpu, formatMemoryMBLabel(memMB))
	return res
}

func formatMemoryMBLabel(memMB int) string {
	if memMB > 0 && memMB%1024 == 0 {
		return fmt.Sprintf("%d GB", memMB/1024)
	}
	return fmt.Sprintf("%d MB", memMB)
}

// ResourceDefaults 处理 GET /v1/admin/hosts/resource-defaults。
func (h *AdminHostsHandler) ResourceDefaults() nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		defaults := detectHostResourceDefaults(r.Context())
		writeJSON(w, nethttp.StatusOK, defaults)
	})
}
