---
layout: home

hero:
  name: Purebox
  text: Reproducible, strongly isolated clean container hosts
  tagline: One command to create a clean development environment with dedicated egress IP, SSH and remote desktop. Built-in environment checks; install Claude Code or other tools on demand
  image:
    src: /logo.svg
    alt: Purebox Logo
  actions:
    - theme: brand
      text: Quick Start
      link: /en/guide/quickstart
    - theme: alt
      text: GitHub
      link: https://github.com/inherelab/purebox

features:
  - icon: <svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>
    title: Strict Network Isolation & Egress Control
    details: Every host binds its own egress IP and routes all traffic through a sing-box tun tunnel. nftables default-deny, local DNS lock, IPv6 disabled, and explicit blocks for external DNS, mDNS, LLMNR and NetBIOS leaks.
  - icon: <svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6h16"/><path d="M4 12h16"/><path d="M4 18h16"/><circle cx="8" cy="6" r="2"/><circle cx="16" cy="12" r="2"/><circle cx="10" cy="18" r="2"/></svg>
    title: Built-in Environment Check
    details: Read-only checks for container state, timezone, WebRTC/WebGL, resource consistency, DNS/IPv6, nft rules, egress IP and transport encryption — with observed values, warnings and fix hints.
  - icon: <svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/></svg>
    title: Clean, Reproducible Environments
    details: Minimal Ubuntu 24.04 image with base toolchain. No baked-in ephemeral AI CLI — install Claude Code / eget on demand. Persistent /workspace with rebuild and factory reset.
  - icon: <svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="2" ry="2"/><line x1="3" y1="9" x2="21" y2="9"/><line x1="9" y1="21" x2="9" y2="9"/></svg>
    title: Remote Desktop & SSH
    details: KasmVNC + Chromium and OpenSSH inside the container. One-command curl entry, SSH keys, tmux sessions, and automatic host.docker.internal mapping to host services.
  - icon: <svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>
    title: Admin Dashboard & Bypass
    details: Full user/host lifecycle, egress IP management, Bypass whitelist with snapshots and rollback, audit events and SSE. New hosts default to Docker/WSL2 visible resources.
---
