---
layout: home

hero:
  name: Purebox
  text: 可复现、强隔离的纯净容器主机平台
  tagline: 一条命令创建带独立出口 IP、SSH 与远程桌面的干净开发环境；内置环境检查，Claude Code 等工具按需安装
  image:
    src: /logo.svg
    alt: Purebox Logo
  actions:
    - theme: brand
      text: 快速开始
      link: /zh/guide/quickstart
    - theme: alt
      text: GitHub
      link: https://github.com/inherelab/purebox

features:
  - icon: <svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>
    title: 严格网络隔离与出口控制
    details: 每个主机绑定独立出口 IP，所有流量走 sing-box tun 隧道；nftables 默认丢弃直连流量，锁定本地 DNS，禁用 IPv6，并阻断外部 DNS/mDNS/LLMNR/NetBIOS 旁路。
  - icon: <svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6h16"/><path d="M4 12h16"/><path d="M4 18h16"/><circle cx="8" cy="6" r="2"/><circle cx="16" cy="12" r="2"/><circle cx="10" cy="18" r="2"/></svg>
    title: 内置环境检查
    details: 只读检查容器状态、时区、WebRTC/WebGL、资源配额、DNS/IPv6、nft 规则、出口 IP 与传输加密，直接显示实测值、警告与修复建议。
  - icon: <svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/></svg>
    title: 干净、可复现的环境
    details: Ubuntu 24.04 基础镜像 + 完整基础工具链；不预装易过期的 AI CLI，提供 install-claude / install-eget 按需安装；/workspace 持久化，支持重建与工厂重置。
  - icon: <svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="2" ry="2"/><line x1="3" y1="9" x2="21" y2="9"/><line x1="9" y1="21" x2="9" y2="9"/></svg>
    title: 远程桌面与 SSH
    details: 容器内置 KasmVNC + Chromium 与 OpenSSH，支持一键 curl 接入、SSH 密钥、tmux 会话；host.docker.internal 自动映射到宿主机服务。
  - icon: <svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>
    title: 管理后台与 Bypass
    details: 用户/主机全生命周期管理、出口 IP 管理、Bypass 白名单、快照回滚、审计事件、SSE 实时推送；创建主机默认对齐 Docker/WSL2 可见资源。
---
