// Command frameforge runs the FrameForge server: a single binary that turns a
// written script into a narrated video and serves the dashboard.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"frameforge/internal/app"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address (use 0.0.0.0:8080 to open from another device)")
	dataDir := flag.String("data", "data", "data directory (settings, projects, cache)")
	demo := flag.Bool("demo", false, "seed a demo project to explore the dashboard")
	flag.Parse()

	st, err := app.OpenStore(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	if *demo {
		st.SeedDemo()
	}
	if missing := app.CheckTools(); len(missing) > 0 {
		log.Printf("WARNING: %s not found in PATH; rendering will fail until it is installed", strings.Join(missing, ", "))
	}
	fmt.Printf("FrameForge dashboard: http://%s\n", *addr)
	if host, _, err := net.SplitHostPort(*addr); err == nil {
		if ip := net.ParseIP(host); host == "" || (ip != nil && !ip.IsLoopback()) {
			fmt.Println("NOTE: the dashboard has no password. Anyone on this network can open it and use your API keys. Use it on a network you trust.")
		}
	}
	srv := &http.Server{Addr: *addr, Handler: app.NewServer(st), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	log.Fatal(srv.ListenAndServe())
}
