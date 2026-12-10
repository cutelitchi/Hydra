#!/usr/bin/env bash
# Hydra Agent 一键彻底卸载脚本（不留残余）
set -euo pipefail

echo "[hydra-uninstall] 停止并移除 systemd 服务..."
if command -v systemctl >/dev/null 2>&1; then
  systemctl stop hydra-agent 2>/dev/null || true
  systemctl disable hydra-agent 2>/dev/null || true
  rm -f /etc/systemd/system/hydra-agent.service
  systemctl daemon-reload
fi

echo "[hydra-uninstall] 清理安装目录与日志..."
rm -rf /opt/hydra-agent /etc/hydra-agent /var/log/hydra-agent

echo "[hydra-uninstall] 卸载完成，已彻底清理。"
