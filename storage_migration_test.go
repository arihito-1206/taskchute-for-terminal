package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

const legacyProjectSnapshot = `{
  "schema": 1,
  "tasks": [
    {"id":"task", "day":"2026-12-01", "title":"Task", "state":"pending", "work_code":"PJ-042"},
    {"id":"mixed", "project":"New project", "work_code":"old"},
    {"id":"clear", "project":"", "work_code":"old"},
    {"id":"null", "project":null, "work_code":"old"}
  ],
  "routines": {
    "later": {"id":"later", "work_code":"Routine project", "days":["wed"], "scheduled_start":"12:00"},
    "earlier": {"id":"earlier", "work_code":"old", "project":"New routine project"}
  }
}`

func TestLoadLegacyProjectsAndUpgradeOnlyWhenWriting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.json")
	legacy := []byte(legacyProjectSnapshot)
	if err := os.WriteFile(path, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	repo := repository{path: path}
	s, err := repo.load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var projects []string
	for _, task := range s.Tasks {
		projects = append(projects, task.Project)
	}
	if !slices.Equal(projects, []string{"PJ-042", "New project", "", ""}) {
		t.Fatalf("task projects = %v", projects)
	}
	if r := s.Routines["later"]; r.Project != "Routine project" || r.ScheduledStart != "12:00" {
		t.Fatalf("legacy routine = %+v", r)
	}
	if s.Routines["earlier"].Project != "New routine project" || !slices.Equal(s.Order, []string{"later", "earlier"}) {
		t.Fatalf("routine projects or order changed: %+v, %v", s.Routines, s.Order)
	}
	if raw, err := os.ReadFile(path); err != nil || !bytes.Equal(raw, legacy) {
		t.Fatalf("read modified the legacy file: %v", err)
	}
	app := application{store: repo}
	now := time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)
	if _, err := app.execute(t.Context(), "2026-12-01", "project", []string{"task", "Project with spaces"}, now); err != nil {
		t.Fatal(err)
	}
	assertProjectSnapshotV2(t, path)
	saved, err := repo.load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if saved.Tasks[0].Project != "Project with spaces" || saved.Routines["later"].Project != "Routine project" ||
		!slices.Equal(saved.Order, []string{"later", "earlier"}) {
		t.Fatalf("reloaded snapshot has incorrect projects or order: %+v", saved)
	}
}

func TestImportLegacyProjectsWritesSchema2(t *testing.T) {
	dir := t.TempDir()
	source, destination := filepath.Join(dir, "legacy.json"), filepath.Join(dir, "tasks.json")
	if err := os.WriteFile(source, []byte(legacyProjectSnapshot), 0600); err != nil {
		t.Fatal(err)
	}
	repo := repository{path: destination}
	if empty, err := repo.load(t.Context()); err != nil || empty.Schema != currentSchema {
		t.Fatalf("empty snapshot = %+v, %v", empty, err)
	}
	if err := repo.importFile(source); err != nil {
		t.Fatal(err)
	}
	assertProjectSnapshotV2(t, destination)
	if raw, err := os.ReadFile(source); err != nil || string(raw) != legacyProjectSnapshot {
		t.Fatalf("import changed source: %v", err)
	}
}

func assertProjectSnapshotV2(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"schema": 2`)) || !bytes.Contains(raw, []byte(`"project":`)) || bytes.Contains(raw, []byte(`"work_code":`)) {
		t.Fatalf("incorrect v2 output: %s", raw)
	}
}
