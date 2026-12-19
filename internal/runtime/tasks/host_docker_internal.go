package tasks

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

const hostDockerInternalHostname = "host.docker.internal"

// lookupHostDockerInternalIP 解析 Docker 宿主机映射地址（host-gateway）。
//
// 优先使用 HOST_DOCKER_INTERNAL_IP 显式覆盖；否则通过 Docker Desktop 内置 DNS
// 解析 host.docker.internal（Docker Desktop 返回 192.168.65.254 等 host-gateway 地址）。
// 抽成包级变量便于单测注入 fake。
var lookupHostDockerInternalIP = func(ctx context.Context) (string, error) {
	if envIP := strings.TrimSpace(os.Getenv("HOST_DOCKER_INTERNAL_IP")); envIP != "" {
		if ip := net.ParseIP(envIP); ip != nil && ip.To4() != nil {
			return ip.To4().String(), nil
		}
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(lookupCtx, "ip4", hostDockerInternalHostname)
	if err != nil {
		return "", err
	}
	for _, ip := range ips {
		if v4 := ip.To4(); v4 != nil {
			return v4.String(), nil
		}
	}
	return "", fmt.Errorf("no ipv4 address for %s", hostDockerInternalHostname)
}

// resolveHostDockerInternalIP 先走 Docker Desktop DNS / 显式环境变量解析，
// 失败时回退到容器默认网关（原生 Linux Docker 下 host-gateway 即 bridge 网关）。
func resolveHostDockerInternalIP(ctx context.Context, containerName string) (string, error) {
	if ip, err := lookupHostDockerInternalIP(ctx); err == nil && ip != "" {
		return ip, nil
	}
	out, err := execInContainer(ctx, containerName, "ip route show default", "")
	if err != nil {
		return "", fmt.Errorf("resolve %s and read default route: %w", hostDockerInternalHostname, err)
	}
	if ip := parseDefaultGatewayIP(string(out)); ip != "" {
		return ip, nil
	}
	return "", fmt.Errorf("cannot resolve %s (default route: %s)", hostDockerInternalHostname, strings.TrimSpace(string(out)))
}

func parseDefaultGatewayIP(routeOut string) string {
	for _, line := range strings.Split(routeOut, "\n") {
		fields := strings.Fields(line)
		for i := 0; i+1 < len(fields); i++ {
			if fields[i] != "via" {
				continue
			}
			ip := net.ParseIP(fields[i+1])
			if ip != nil {
				if v4 := ip.To4(); v4 != nil {
					return v4.String()
				}
			}
		}
	}
	return ""
}

// upsertHostsEntry 在 /etc/hosts 内容中幂等写入 hostname -> ip 映射。
// 保留其他主机名和注释；移除旧的同名映射（避免出现重复/过期 IP）。
func upsertHostsEntry(content, hostname, ip string) string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines)+1)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			out = append(out, line)
			continue
		}
		body, comment := line, ""
		if idx := strings.Index(line, "#"); idx >= 0 {
			body = line[:idx]
			comment = line[idx:]
		}
		fields := strings.Fields(body)
		if len(fields) < 2 {
			out = append(out, line)
			continue
		}
		kept := make([]string, 0, len(fields)-1)
		hadHostname := false
		for _, name := range fields[1:] {
			if name == hostname {
				hadHostname = true
				continue
			}
			kept = append(kept, name)
		}
		if !hadHostname {
			out = append(out, line)
			continue
		}
		if len(kept) > 0 {
			rebuilt := fields[0] + "\t" + strings.Join(kept, " ")
			if comment != "" {
				rebuilt += " " + comment
			}
			out = append(out, rebuilt)
		}
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	out = append(out, ip+"\t"+hostname)
	return strings.Join(out, "\n") + "\n"
}

// ensureHostDockerInternal 确保容器 /etc/hosts 中始终存在 host.docker.internal -> 宿主机地址。
//
// 新建容器在 docker create 时已通过 --add-host host.docker.internal:host-gateway 注入；
// 该函数主要用于旧容器/重启后（Docker 会重建 /etc/hosts）补齐或更新映射。
func (w *Worker) ensureHostDockerInternal(ctx context.Context, containerName string) error {
	content, ok := containerReadFile(ctx, containerName, "/etc/hosts")
	if !ok {
		return fmt.Errorf("read /etc/hosts in %s failed", containerName)
	}
	ip, err := resolveHostDockerInternalIP(ctx, containerName)
	if err != nil {
		return err
	}
	updated := upsertHostsEntry(content, hostDockerInternalHostname, ip)
	if updated == content {
		return nil
	}
	script := strings.Join([]string{
		"set -e",
		"cat > /etc/hosts",
		"chmod 0644 /etc/hosts",
	}, "\n")
	if out, err := execInContainer(ctx, containerName, script, updated); err != nil {
		return fmt.Errorf("write /etc/hosts: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
