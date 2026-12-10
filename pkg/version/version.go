package version

// Version is the current release version of Hydra.
const Version = "v0.1.0"

// ReleaseNote describes a single release version shown on the Web UI and /api/changelog.
type ReleaseNote struct {
	Version    string   `json:"version"`
	Date       string   `json:"date"`
	Title      string   `json:"title"`
	Type       string   `json:"type"` // mvp / feature / fix
	Highlights []string `json:"highlights"`
}

// Changelog holds the full ordered release history (newest first).
var Changelog = []ReleaseNote{
	{
		Version: "v0.1.0",
		Date:    "2026-12-10",
		Title:   "Hydra MVP 初始版本发布",
		Type:    "mvp",
		Highlights: []string{
			"Go 探针 Agent：支持宿主机 OS 指标（CPU/内存/负载/磁盘/网络）与 Docker 容器指标（只读 Socket 自动发现 + Cgroup 限额利用率/重启/OOM）",
			"基础业务探测插件：支持 HTTP/TCP 端口存活与耗时拨测、本机 /metrics 拉取",
			"三道安全防线：systemd 硬限制（CPU≤5%、内存≤128M、重启次数上限）、插件 3s 超时与 panic 隔离、内存有界环形队列（断网丢旧不写业务盘）",
			"宿主机压力感知自降级（CPU>85% 降频停重采集项、CPU>95% 最小模式）与本地紧急停止开关（disable 文件）",
			"探针自身资源自监控指标上报（CPU/RSS 内存/采集耗时/丢弃数），支持故障自证",
			"双模式输出：默认 Prometheus remote_write（Protobuf + Snappy）直推 VictoriaMetrics，同时支持本地 /metrics 拉取",
			"极简管控中心 + 内置 Web 管理页面：节点列表与实时状态、一键暂停/恢复、接入安装向导、采集配置热下发、变更审计与版本记录",
			"内置 Docker Compose（VictoriaMetrics + Grafana 自动预置数据源与 Hydra 总览大盘）及 Linux systemd 一键安装/卸载脚本",
		},
	},
}
