package main

import (
	"log/slog"
	"regexp"
	"strings"
)

type AppInfo struct {
	Version string `json:"version"`
	Stage   string `json:"stage"`
	DataDir string `json:"dataDir"`
}

type AppService struct {
	reporter crashTrace
	Info     AppInfo
}

type crashTrace interface {
	Note(action string)
}

func (s *AppService) AppInfo() AppInfo { return s.Info }

func (s *AppService) TraceNote(note string) {
	clean := sanitizeTraceNote(note)
	if clean == "" {
		return
	}
	s.reporter.Note("frontend: " + clean)
	slog.Warn("frontend note", "note", clean)
}

const maxTraceNote = 200

var urlPattern = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://\S*`)

func sanitizeTraceNote(note string) string {
	note = urlPattern.ReplaceAllString(note, "…")
	note = strings.Join(strings.Fields(note), " ")
	if len(note) > maxTraceNote {
		note = note[:maxTraceNote]
	}
	return strings.TrimSpace(note)
}
