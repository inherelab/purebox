# 受管用户镜像说明

该镜像是“一用户一主机”模型下的标准模板容器，提供默认 SSH 工作环境、基础 Shell 工具以及按需安装命令（不再预装易过期的 `claude code`）。

运行时约定如下：

- 主目录持久化挂载点固定为 `/workspace`
- 默认用户固定为 `workspace`
- 控制面与 host-agent 必须统一读取 `image.lock` 中的同一个镜像全名
- 默认重建模式是 `preserve-home`，即重建系统层但保留 `/workspace`
- `factory_reset_mode: wipe-/workspace` 仅作为后续显式工厂重置入口的契约，不在 Phase 1 自动执行

Phase 2 只允许在这个模板旁边新增网络准备钩子接口，不在本计划内落地隧道、出口 IP 绑定或其他网络强约束实现。

## 容器内运维脚本

- `restart-vnc`：重启 KasmVNC + 桌面进程（不重建容器）。
- `install-claude [version]`：按需下载并校验 Claude Code CLI 到 `~/.local/bin/claude`（默认 latest）。
- `install-eget [version]`：按需下载 eget 到 `~/.local/bin/eget`（默认 latest）。
- 登录 shell 会自动把 `~/.local/bin` 加入 `PATH`。
- 基础工具（`linux/setup-tools.sh`）：已内置 `build-essential`、`vim`、`python3`、`net-tools`、`netcat-openbsd`、`iputils-ping`、`iputils-tracepath`、`tree`、`zip`、`sshpass` 以及 `dnsutils`/`jq`/`unzip` 等。
