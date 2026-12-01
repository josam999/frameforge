// FrameForge turns a written script into a full narrated video:
// Gemini plans the scenes, Pexels/Pixabay supply trimmed clips,
// ElevenLabs voices the script, and ffmpeg does the edit.
// One Go binary, embedded web dashboard, phone (Termux) or desktop.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"strings"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address (use 0.0.0.0:8080 to open from another device)")
	dataDir := flag.String("data", "data", "data directory (settings, projects, cache)")
	demo := flag.Bool("demo", false, "seed a demo project to explore the dashboard")
	flag.Parse()

	st, err := OpenStore(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	if *demo {
		st.SeedDemo()
	}
	if missing := checkTools(); len(missing) > 0 {
		log.Printf("WARNING: %s not found in PATH; rendering will fail until it is installed", strings.Join(missing, ", "))
	}
	fmt.Printf("FrameForge dashboard: http://%s\n", *addr)
	log.Fatal(http.ListenAndServe(*addr, NewServer(st)))
}
