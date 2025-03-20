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

