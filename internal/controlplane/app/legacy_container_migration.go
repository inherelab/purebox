package app

import (
	"context"
	"log/slog"
	"os/exec"
	"strings"

	"github.com/inherelab/purebox/internal/naming"
)

// migrateLegacyHostContainers 在启动时把旧版本命名的
// cloudproxy-<host_id> 用户容器重命名为 purebox-user<shorthash>。
//
// 迁移只处理带 cloud-cli-proxy.host_id 标签的 managed-user 容器，
// 幂等且失败仅告警，不阻塞控制面启动。运行中/已停止的容器都支持 rename。
func migrateLegacyHostContainers(ctx context.Context, logger *slog.Logger) {
	cmd := exec.CommandContext(ctx, "docker", "ps", "-a",
		"--filter", "label=cloud-cli-proxy.managed=true",
		"--format", `{{.Names}}`+"\t"+`{{.Label "cloud-cli-proxy.host_id"}}`)
	out, err := cmd.Output()
	if err != nil {
		if logger != nil {
			logger.Debug("legacy container migration skipped (docker ps failed)", "error", err)
		}
		return
	}

	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), "\t", 2)
		if len(parts) != 2 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		hostID := strings.TrimSpace(parts[1])
		if name == "" || hostID == "" {
			continue
		}
		legacyName := naming.LegacyUserContainerName(hostID)
		if name != legacyName {
			continue
		}
		targetName := naming.UserContainerName(hostID)
		if targetName == legacyName {
			continue
		}

		// 目标名已存在（例如已经重建过）：保留现状，避免覆盖现有容器。
		if err := exec.CommandContext(ctx, "docker", "inspect", targetName).Run(); err == nil {
			continue
		}
		if err := exec.CommandContext(ctx, "docker", "rename", legacyName, targetName).Run(); err != nil {
			if logger != nil {
				logger.Warn("rename legacy host container failed",
					"host_id", hostID, "from", legacyName, "to", targetName, "error", err)
			}
			continue
		}
		if logger != nil {
			logger.Info("renamed legacy host container",
				"host_id", hostID, "from", legacyName, "to", targetName)
		}
	}
}
