package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"radio-tui/internal/radio"
)

// newTestAutoplays creates an Autoplays instance with a temp file for testing.
func newTestAutoplays(t *testing.T) *Autoplays {
	t.Helper()
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "autoplay.json")
	return &Autoplays{
		path:  path,
		items: make(map[string]Autoplay),
	}
}

func TestAutoplays_Toggle_Add(t *testing.T) {
	aps := newTestAutoplays(t)

	station := radio.Station{
		UUID:    "test-uuid-1",
		Name:    "Test FM",
		Country: "US",
		Tags:    "rock,pop",
	}

	added, err := aps.Toggle(station)
	if err != nil {
		t.Fatalf("Toggle() error = %v", err)
	}
	if !added {
		t.Error("Toggle() should return true when adding an autoplay station")
	}

	if !aps.IsAutoplay(station.UUID) {
		t.Error("IsAutoplay() should return true after adding")
	}
}

func TestAutoplays_Toggle_Remove(t *testing.T) {
	aps := newTestAutoplays(t)

	station := radio.Station{
		UUID:    "test-uuid-2",
		Name:    "Test FM 2",
		Country: "UK",
		Tags:    "news",
	}

	// First add
	if _, err := aps.Toggle(station); err != nil {
		t.Fatalf("Toggle() add error = %v", err)
	}

	// Then remove
	added, err := aps.Toggle(station)
	if err != nil {
		t.Fatalf("Toggle() remove error = %v", err)
	}
	if added {
		t.Error("Toggle() should return false when removing an autoplay station")
	}

	if aps.IsAutoplay(station.UUID) {
		t.Error("IsAutoplay() should return false after removing")
	}
}

func TestAutoplays_Toggle_EmptyUUID(t *testing.T) {
	aps := newTestAutoplays(t)

	station := radio.Station{
		UUID: "",
		Name: "No UUID Station",
	}

	_, err := aps.Toggle(station)
	if err == nil {
		t.Error("Toggle() should return error for empty UUID")
	}
}

func TestAutoplays_IsAutoplay_NotFound(t *testing.T) {
	aps := newTestAutoplays(t)

	if aps.IsAutoplay("nonexistent-uuid") {
		t.Error("IsAutoplay() should return false for unknown UUID")
	}
}

func TestAutoplays_Persistence(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "autoplay.json")

	// Create and add autoplay stations. Autoplay is a single default station:
	// each new mark replaces the previous one, so only the last is persisted.
	aps := &Autoplays{
		path:  path,
		items: make(map[string]Autoplay),
	}

	stations := []radio.Station{
		{UUID: "uuid-1", Name: "Station 1", Country: "US", Tags: "rock"},
		{UUID: "uuid-2", Name: "Station 2", Country: "UK", Tags: "pop"},
		{UUID: "uuid-3", Name: "Station 3", Country: "JP", Tags: "jazz"},
	}

	for _, s := range stations {
		if _, err := aps.Toggle(s); err != nil {
			t.Fatalf("Toggle() error = %v", err)
		}
	}

	// Only the last added station should be persisted.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	var stored autoplayFile
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if len(stored.Stations) != 1 {
		t.Fatalf("Persisted %d stations, want 1 (single autoplay station)", len(stored.Stations))
	}
	if stored.Stations[0].UUID != "uuid-3" {
		t.Errorf("Persisted station UUID = %q, want %q (last added wins)", stored.Stations[0].UUID, "uuid-3")
	}
	if !aps.IsAutoplay("uuid-3") {
		t.Error("Station 3 should be flagged for autoplay")
	}
	if aps.IsAutoplay("uuid-1") || aps.IsAutoplay("uuid-2") {
		t.Error("Stations 1 and 2 should no longer be flagged for autoplay")
	}
}

func TestAutoplays_ConcurrentAccess(t *testing.T) {
	aps := newTestAutoplays(t)

	var wg sync.WaitGroup
	numGoroutines := 10
	numOperations := 100

	// Concurrent toggles
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			station := radio.Station{
				UUID:    "concurrent-uuid",
				Name:    "Concurrent Station",
				Country: "US",
			}
			for j := 0; j < numOperations; j++ {
				_, _ = aps.Toggle(station)
			}
		}(i)
	}

	// Concurrent reads
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < numOperations; j++ {
				_ = aps.IsAutoplay("concurrent-uuid")
			}
		}()
	}

	wg.Wait()
	// Test passes if no race conditions or deadlocks occurred
}

func TestAutoplays_MultipleAutoplays_SingleStation(t *testing.T) {
	aps := newTestAutoplays(t)

	stations := []radio.Station{
		{UUID: "a", Name: "Station A", Country: "US", Tags: "rock"},
		{UUID: "b", Name: "Station B", Country: "UK", Tags: "pop"},
		{UUID: "c", Name: "Station C", Country: "JP", Tags: "jazz"},
	}

	// Add all: autoplay is a single default station, so each new mark replaces
	// the previous one. Only the last added remains flagged.
	for _, s := range stations {
		added, err := aps.Toggle(s)
		if err != nil {
			t.Fatalf("Toggle() error = %v", err)
		}
		if !added {
			t.Errorf("Expected station %s to be added", s.UUID)
		}
	}

	// Only the last station added is flagged for autoplay.
	if !aps.IsAutoplay("c") {
		t.Error("Station C should be flagged for autoplay")
	}
	if aps.IsAutoplay("a") {
		t.Error("Station A should no longer be flagged for autoplay")
	}
	if aps.IsAutoplay("b") {
		t.Error("Station B should no longer be flagged for autoplay")
	}

	// Count should be exactly one.
	if got := aps.Count(); got != 1 {
		t.Fatalf("Count() = %d, want 1", got)
	}

	// Toggling the marked station removes the mark entirely.
	removed, err := aps.Toggle(stations[2])
	if err != nil {
		t.Fatalf("Toggle() error = %v", err)
	}
	if removed {
		t.Error("Expected station to be removed (false)")
	}
	if aps.IsAutoplay("c") {
		t.Error("Station C should not be flagged for autoplay after removing")
	}
	if got := aps.Count(); got != 0 {
		t.Fatalf("Count() = %d, want 0", got)
	}
}

func TestAutoplay_StoresStationData(t *testing.T) {
	aps := newTestAutoplays(t)

	station := radio.Station{
		UUID:    "data-test",
		Name:    "Data Test FM",
		Country: "Mongolia",
		Tags:    "news,talk,culture",
	}

	_, err := aps.Toggle(station)
	if err != nil {
		t.Fatalf("Toggle() error = %v", err)
	}

	// Read the persisted file
	data, err := os.ReadFile(aps.path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	var stored autoplayFile
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if len(stored.Stations) != 1 {
		t.Fatalf("Expected 1 station, got %d", len(stored.Stations))
	}

	ap := stored.Stations[0]
	if ap.UUID != station.UUID {
		t.Errorf("UUID = %q, want %q", ap.UUID, station.UUID)
	}
	if ap.Name != station.Name {
		t.Errorf("Name = %q, want %q", ap.Name, station.Name)
	}
	if ap.Country != station.Country {
		t.Errorf("Country = %q, want %q", ap.Country, station.Country)
	}
	if ap.Tags != station.Tags {
		t.Errorf("Tags = %q, want %q", ap.Tags, station.Tags)
	}
}

func TestAutoplays_CountAndList(t *testing.T) {
	aps := newTestAutoplays(t)

	stations := []radio.Station{
		{UUID: "2", Name: "Zulu FM", Country: "US"},
		{UUID: "1", Name: "Alpha FM", Country: "US"},
	}
	for _, s := range stations {
		if _, err := aps.Toggle(s); err != nil {
			t.Fatalf("Toggle() error = %v", err)
		}
	}

	// Autoplay is a single default station: only the last added remains.
	if got := aps.Count(); got != 1 {
		t.Fatalf("Count() = %d, want 1", got)
	}

	list := aps.List()
	if len(list) != 1 {
		t.Fatalf("List() len = %d, want 1", len(list))
	}
	if list[0].UUID != "1" || list[0].Name != "Alpha FM" {
		t.Errorf("List() = %+v, want UUID 1 / Name Alpha FM (last added wins)", list[0])
	}
}
