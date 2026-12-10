#!/usr/bin/env bash
# Hydra Agent Linux 一键安装脚本（幂等、前置检查、systemd 硬限流与有节制保活）
set -euo pipefail

MANAGER_URL="http://127.0.0.1:8080"
REMOTE_WRITE="http://127.0.0.1:8428/api/v1/write"
TOKEN="hydra-dev-token"
BIZ="default"
ENV_NAME="prod"
GROUP="default"
BIN_SRC="./bin/hydra-agent-linux-amd64"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --manager) MANAGER_URL="$2"; shift 2 ;;
    --remote-write) REMOTE_WRITE="$2"; shift 2 ;;
    --token) TOKEN="$2"; shift 2 ;;
    --biz) BIZ="$2"; shift 2 ;;
    --env) ENV_NAME="$2"; shift 2 ;;
    --group) GROUP="$2"; shift 2 ;;
    --bin) BIN_SRC="$2"; shift 2 ;;
    *) echo "Unknown arg: $1"; exit 1 ;;
  esac
done

echo "[hydra-install] 1/5 前置环境检查..."
if [[ "$(uname -s)" != "Linux" ]]; then
  echo "ERROR: 此安装脚本仅用于 Linux systemd 服务器（macOS 本地请直接运行 make run-agent）"
  exit 1
fi
if ! command -v systemctl >/dev/null 2>&1; then
  echo "ERROR: 未检测到 systemd，退出安装"
  exit 1
fi
if [[ ! -f "$BIN_SRC" ]]; then
  echo "ERROR: 未找到二进制文件 $BIN_SRC，请通过 --bin 指定路径"
  exit 1
fi

echo "[hydra-install] 2/5 创建专用低权限账号与固定目录..."
id -u hydra-agent >/dev/null 2>&1 || useradd --system --no-create-home --shell /sbin/nologin hydra-agent
if getent group docker >/dev/null 2>&1; then
  usermod -aG docker hydra-agent || true
fi
mkdir -p /opt/hydra-agent /etc/hydra-agent /var/log/hydra-agent
chown -R hydra-agent:hydra-agent /opt/hydra-agent /etc/hydra-agent /var/log/hydra-agent

echo "[hydra-install] 3/5 安装二进制文件..."
systemctl stop hydra-agent 2>/dev/null || true
install -m 0755 "$BIN_SRC" /opt/hydra-agent/hydra-agent

echo "[hydra-install] 4/5 写入 systemd 服务（CPU<=5%, 内存<=128M, 5分钟最多重启5次）..."
cat >/etc/systemd/system/hydra-agent.service <<EOF
[Unit]
Description=Hydra Monitoring Agent
After=network-online.target docker.service
Wants=network-online.target
StartLimitIntervalSec=300
StartLimitBurst=5

[Service]
Type=simple
User=hydra-agent
Group=hydra-agent
ExecStart=/opt/hydra-agent/hydra-agent \\
  --manager=${MANAGER_URL} \\
  --remote-write=${REMOTE_WRITE} \\
  --token=${TOKEN} \\
  --biz=${BIZ} \\
  --env=${ENV_NAME} \\
  --group=${GROUP} \\
  --id-file=/etc/hydra-agent/agent.id \\
  --disable-file=/etc/hydra-agent/disable \\
  --pid-file=/var/log/hydra-agent/agent.pid

# 第一道安全防线：操作系统层 Cgroup 硬限制
CPUQuota=5%
MemoryHigh=100M
MemoryMax=128M
IOWeight=10
TasksMax=64
LimitNOFILE=1024
Nice=19

# 有节制保活
Restart=on-failure
RestartSec=10s

[Install]
WantedBy=multi-user.target
EOF

echo "[hydra-install] 5/5 启动并设置开机自启..."
systemctl daemon-reload
systemctl enable --now hydra-agent
systemctl status hydra-agent --no-pager
echo "[hydra-install] 安装完成。紧急本地停止命令: sudo touch /etc/hydra-agent/disable"
