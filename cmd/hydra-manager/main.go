package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"

	"github.com/cutelitchi/Hydra/internal/manager"
	"github.com/cutelitchi/Hydra/pkg/version"
)

func main() {
	var (
		showVer    = flag.Bool("version", false, "print version and exit")
		listenAddr = flag.String("listen", ":8080", "HTTP listen address")
		token      = flag.String("token", "hydra-dev-token", "agent auth token")
		grafanaURL = flag.String("grafana-url", "http://127.0.0.1:3001", "Grafana base URL for dashboard links")
		storeFile  = flag.String("store", "/tmp/hydra-manager-state.json", "state persistence file")
	)
	flag.Parse()

	if *showVer {
		fmt.Printf("hydra-manager %s\n", version.Version)
		return
	}

	srv := manager.NewServer(manager.ServerOptions{
		ListenAddr: *listenAddr,
		Token:      *token,
		GrafanaURL: *grafanaURL,
		StoreFile:  *storeFile,
	})

	log.Printf("[hydra-manager] %s listening on http://127.0.0.1%s (Grafana: %s)", version.Version, *listenAddr, *grafanaURL)
	if err := http.ListenAndServe(*listenAddr, srv.Handler()); err != nil {
		log.Fatalf("[hydra-manager] server error: %v", err)
	}
}
