package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"radio-tui/internal/radio"
)

// Autoplay marks a station to be played automatically every time the app starts.
type Autoplay struct {
	UUID    string `json:"uuid"`
	Name    string `json:"name"`
	Country string `json:"country"`
	Tags    string `json:"tags"`
}

// Autoplays is a thread-safe store of stations flagged for autoplay.
// Stations are persisted to ~/.config/valvefm/autoplay.json.
type Autoplays struct {
	mu    sync.Mutex
	path  string
	items map[string]Autoplay
}

type autoplayFile struct {
	Stations []Autoplay `json:"stations"`
}

// LoadAutoplays reads the persisted autoplay stations from disk.
// Returns an empty Autoplays store if the file does not exist yet.
func LoadAutoplays() (*Autoplays, error) {
	path, err := autoplayPath()
	if err != nil {
		return nil, err
	}

	ap := &Autoplays{
		path:  path,
		items: map[string]Autoplay{},
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ap, nil
		}
		return nil, err
	}

	var stored autoplayFile
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, err
	}
	for _, a := range stored.Stations {
		if a.UUID != "" {
			ap.items[a.UUID] = a
		}
	}

	return ap, nil
}

// Toggle adds the station to the autoplay set, or removes it if already present.
// Returns true when the station was added, false when removed.
func (a *Autoplays) Toggle(station radio.Station) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if station.UUID == "" {
		return false, errors.New("station uuid is required")
	}

	if _, ok := a.items[station.UUID]; ok {
		delete(a.items, station.UUID)
		return false, a.saveLocked()
	}

	// Autoplay is a single default station: unmark any previously marked
	// station so exactly one station carries the (a) label at a time.
	for uuid := range a.items {
		delete(a.items, uuid)
	}

	a.items[station.UUID] = Autoplay{
		UUID:    station.UUID,
		Name:    station.Name,
		Country: station.Country,
		Tags:    station.Tags,
	}
	return true, a.saveLocked()
}

// IsAutoplay reports whether the station with the given UUID is flagged for autoplay.
func (a *Autoplays) IsAutoplay(uuid string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.items[uuid]
	return ok
}

// Count returns the number of stations flagged for autoplay.
func (a *Autoplays) Count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.items)
}

// List returns all autoplay stations sorted by name.
func (a *Autoplays) List() []Autoplay {
	a.mu.Lock()
	defer a.mu.Unlock()

	list := make([]Autoplay, 0, len(a.items))
	for _, ap := range a.items {
		list = append(list, ap)
	}
	sort.Slice(list, func(i, j int) bool {
		ni := strings.ToLower(strings.TrimSpace(list[i].Name))
		nj := strings.ToLower(strings.TrimSpace(list[j].Name))
		if ni == nj {
			return list[i].UUID < list[j].UUID
		}
		return ni < nj
	})
	return list
}

func (a *Autoplays) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(a.path), 0o755); err != nil {
		return err
	}

	list := make([]Autoplay, 0, len(a.items))
	for _, ap := range a.items {
		list = append(list, ap)
	}

	data, err := json.MarshalIndent(autoplayFile{Stations: list}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(a.path, data, 0o644)
}

func autoplayPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "valvefm", "autoplay.json"), nil
}
