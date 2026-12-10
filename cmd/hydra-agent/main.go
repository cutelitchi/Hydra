package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/cutelitchi/Hydra/internal/agent"
	"github.com/cutelitchi/Hydra/pkg/version"
)

func main() {
	var (
		showVer      = flag.Bool("version", false, "print version and exit")
		managerURL   = flag.String("manager", "http://127.0.0.1:8080", "Hydra Manager URL")
		remoteWrite  = flag.String("remote-write", "http://127.0.0.1:8428/api/v1/write", "Prometheus remote_write endpoint")
		token        = flag.String("token", "hydra-dev-token", "registration auth token")
		group        = flag.String("group", "default", "agent config group")
		biz          = flag.String("biz", "demo", "business system tag")
		env          = flag.String("env", "local", "environment tag")
		metricsAddr  = flag.String("metrics-addr", ":9100", "optional local /metrics pull listen addr (empty to disable)")
		dockerSock   = flag.String("docker-sock", "/var/run/docker.sock", "read-only Docker socket path")
		idFile       = flag.String("id-file", "/tmp/hydra-agent.id", "persistent agent_id file path")
		disableFile  = flag.String("disable-file", "/tmp/hydra-agent.disable", "local emergency stop file path")
		pidFile      = flag.String("pid-file", "/tmp/hydra-agent.pid", "single-instance PID lock file")
	)
	flag.Parse()

	if *showVer {
		fmt.Printf("hydra-agent %s\n", version.Version)
		return
	}

	// Single-instance file lock to guarantee at most one agent runs per host
	lockFile, err := acquirePIDLock(*pidFile)
	if err != nil {
		log.Fatalf("[hydra-agent] failed to acquire single-instance lock (%s): %v", *pidFile, err)
	}
	defer func() {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
		_ = lockFile.Close()
		_ = os.Remove(*pidFile)
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	a := agent.New(agent.Options{
		ManagerURL:       *managerURL,
		RemoteWriteURL:   *remoteWrite,
		Token:            *token,
		Group:            *group,
		Biz:              *biz,
		Env:              *env,
		MetricsAddr:      *metricsAddr,
		DockerSocket:     *dockerSock,
		IdentityFile:     *idFile,
		DisableFlagFile:  *disableFile,
		BufferCapacity:   20000,
		HeartbeatSeconds: 15,
	})

	if err := a.Run(ctx); err != nil {
		log.Fatalf("[hydra-agent] exited with error: %v", err)
	}
}

func acquirePIDLock(path string) (*os.File, error) {
	if path == "" {
		return nil, fmt.Errorf("empty pid file path")
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("another hydra-agent instance is already running")
	}
	_ = f.Truncate(0)
	_, _ = fmt.Fprintf(f, "%d\n", os.Getpid())
	return f, nil
}
