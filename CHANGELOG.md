# Changelog

All notable changes to **Hydra** will be documented in this file.

## [v0.1.0] - 2026-12-10 (MVP)

### Added
- **Go 探针 (`hydra-agent`)**：
  - 持久化唯一节点身份 `agent_id`（优先 `/etc/machine-id` + UUID）
  - 宿主机 OS 采集插件（CPU、内存、负载、磁盘、网络）
  - Docker 容器只读采集插件（Socket 自动发现 + Cgroup 内存/CPU 利用率 + 运行状态）
  - 基础业务探测插件（HTTP/TCP 存活与耗时拨测）
  - 探针自监控指标（自身 CPU、RSS 内存、goroutine 数、采集耗时、缓冲丢弃数、降级等级）
  - Prometheus `remote_write`（Protobuf + Snappy）推送与本地 `/metrics` 拉取双模式
  - 三道安全防线：systemd 资源硬限制模板、3s 插件超时与 panic 隔离、有界内存环形队列、宿主机高负载自动降级、本地 `disable` 紧急停采开关、单实例 PID 锁
- **管控中心与内置 Web 管理页 (`hydra-manager`)**：
  - 探针注册、心跳保活、远程暂停/恢复、采集配置版本热下发、操作审计日志、Prometheus `http_sd` 服务发现
  - 内置单页管理 UI：探针节点实时状态列表、一键接入与卸载向导、采集配置热下发与审计日志、**版本记录（Changelog）**
- **本地中间件与部署脚本 (`deploy/`)**：
  - `docker-compose.yml`：一键启动 VictoriaMetrics + Grafana（预置数据源与 Hydra 总览大盘）
  - `install.sh` / `uninstall.sh`：Linux systemd 一键安装与彻底卸载脚本
