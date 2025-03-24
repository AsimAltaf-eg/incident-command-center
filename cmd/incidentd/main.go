"""
Enhanced main module.
"""
package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/AsimAltaf-eg/incident-command-center/internal/incidents"
)

//go:embed web/*
var web embed.FS

func main() {
	assets, err := fs.Sub(web, "web")
	if err != nil {
		log.Fatal(err)
	}
	hub := incidents.NewHub(2_000)
	api := incidents.NewAPI(hub, map[string]string{
		env("ADMIN_TOKEN", "demo-admin-token"):         "admin",
		env("RESPONDER_TOKEN", "demo-responder-token"): "responder",
		env("VIEWER_TOKEN", "demo-viewer-token"):       "viewer",
	})
	server := &http.Server{
		Addr:              env("LISTEN_ADDR", ":8081"),
		Handler:           api.Handler(http.FileServer(http.FS(assets))),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("incident command center listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

