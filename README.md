# Hydra

面向普通物理机 / 虚拟机 / Docker 环境的轻量级、安全可控监控探针与管控服务（Prometheus 生态全兼容）。

## 核心特性 (v0.1.0 MVP)

- **安全优先的三道防线**：
  1. `systemd` Cgroup 硬限制（`CPUQuota=5%`、`MemoryMax=128M`、`StartLimitBurst=5`）
  2. 插件级 3s 超时 + `panic` 隔离 + 内存有界环形缓冲（断网丢旧不写业务盘）+ 频率下限 ≥15s
  3. 宿主机高负载自降级（CPU > 85% 降频停重采集项）+ 本地 `disable` 文件紧急停采 + 探针自身资源指标自证
- **宿主机 + Docker 零侵入采集**：每台宿主机仅部署 1 个 Agent，只读访问 `/var/run/docker.sock` 自动发现容器并按 Cgroup 配额计算真实利用率。
- **Prometheus 全兼容**：默认采用标准 `remote_write`（Protobuf + Snappy）直推 VictoriaMetrics，同时支持本地 `/metrics` 拉取与 `/api/sd/targets` 服务发现。
- **极简管控中心 + 内置 Web UI**：节点实时状态、一键暂停/恢复、接入向导、采集配置热下发、变更审计、版本记录。

## 本地快速启动

```bash
# 1. 启动 VictoriaMetrics (:8428) 与 Grafana (:3001, 账号 admin/admin)
make docker-up

# 2. 编译 Agent 与 Manager
make build

# 3. 启动管控中心 (Web UI: http://127.0.0.1:18080)
make run-manager

# 4. 启动本地探针
make run-agent
```

访问入口：
- **Hydra 管控台**：http://127.0.0.1:18080
- **Grafana 监控大盘**：http://127.0.0.1:3001/d/hydra-overview （默认匿名可看，管理员 `admin` / `admin`）
- **VictoriaMetrics**：http://127.0.0.1:8428/vmui
