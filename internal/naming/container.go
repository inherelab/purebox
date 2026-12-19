// Package naming 提供跨包统一的主机容器命名规则。
//
// 面板创建的 managed-user 容器统一命名为 purebox-user + 6 位短哈希，
// 便于在 docker ps / 面板中快速识别与确认。
package naming

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

const (
	// UserContainerPrefix 是面板创建的用户主机容器名前缀。
	UserContainerPrefix = "purebox-user"
	// LegacyUserContainerPrefix 是旧版本 cloudproxy-<host_id> 命名前缀。
	LegacyUserContainerPrefix = "cloudproxy-"
)

// UserContainerName 返回主机对应用户容器的规范名称：
// purebox-user + hostID 的 6 位短哈希。
//
// 对 UUID 形式的 host ID（如 3ad579b6-cbeb-4eb3-8021-04087b3dd8a8），
// 短哈希取去除连字符后的前 6 位十六进制字符（3ad579），因此容器名为
// purebox-user3ad579，与 host ID 前缀可直接对应。
func UserContainerName(hostID string) string {
	return UserContainerPrefix + ShortHash6(hostID)
}

// LegacyUserContainerName 返回旧版本的 cloudproxy-<host_id> 容器名，
// 仅用于迁移与兼容性检查。
func LegacyUserContainerName(hostID string) string {
	return LegacyUserContainerPrefix + hostID
}

// ShortHash6 从 hostID 提取 6 位短标识：
//   - 优先使用 hostID 中前 6 个字母数字字符（UUID 去连字符后的前缀）；
//   - 若不足 6 位，则退回 sha256(hostID) 的十六进制前 6 位。
func ShortHash6(hostID string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(hostID) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			if b.Len() == 6 {
				return b.String()
			}
		}
	}
	sum := sha256.Sum256([]byte(hostID))
	return hex.EncodeToString(sum[:])[:6]
}
