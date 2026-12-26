package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/HugoAleOlguin/Anime-CMD/internal/config"
	"github.com/HugoAleOlguin/Anime-CMD/internal/models"
)

var DeadDomains = []string{"animeonline.ninja"}

type Store struct {
	path string
}

func NewStore(customPath ...string) *Store {
	p := config.HistoryPath()
	if len(customPath) > 0 && customPath[0] != "" {
		p = customPath[0]
	}
	return &Store{path: p}
}

func (s *Store) loadAll() []models.HistoryEntry {
	data, err := os.ReadFile(s.path)
	if err != nil || len(data) == 0 {
		return nil
	}
	var entries []models.HistoryEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].UpdatedAt > entries[j].UpdatedAt
	})
	return entries
}

func (s *Store) saveAll(entries []models.HistoryEntry) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func normTitle(t string) string {
	return strings.ToLower(strings.TrimSpace(t))
}

func normURL(u string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(u), "/"))
}

func isSecretEntry(e models.HistoryEntry) bool {
	return e.IsSecret || strings.EqualFold(e.Provider, "secret")
}

func (s *Store) GetLastWatched(includeSecret bool) *models.HistoryEntry {
	for _, e := range s.loadAll() {
		if !includeSecret && isSecretEntry(e) {
			continue
		}
		cp := e
		return &cp
	}
	return nil
}

func (s *Store) GetAnime(title, url string) *models.HistoryEntry {
	nt := normTitle(title)
	nu := normURL(url)
	if nt == "" && nu == "" {
		return nil
	}
	for _, e := range s.loadAll() {
		if (nt != "" && normTitle(e.AnimeTitle) == nt) || (nu != "" && normURL(e.URL) == nu) {
			cp := e
			return &cp
		}
	}
	return nil
}

func (s *Store) SaveProgress(entry models.HistoryEntry, forceSecret bool) error {
	entries := s.loadAll()
	nt := normTitle(entry.AnimeTitle)
	nu := normURL(entry.URL)
	secret := forceSecret || isSecretEntry(entry)

	filtered := make([]models.HistoryEntry, 0, len(entries)+1)
	for _, e := range entries {
		same := (nt != "" && normTitle(e.AnimeTitle) == nt) || (nu != "" && normURL(e.URL) == nu)
		if same {
			if isSecretEntry(e) {
				secret = true
			}
			continue // deduplicar
		}
		filtered = append(filtered, e)
	}

	if entry.Progress == "" {
		entry.Progress = "00:00:00"
	}
	entry.IsSecret = secret
	entry.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)

	// Insertar al inicio (más reciente primero)
	result := append([]models.HistoryEntry{entry}, filtered...)
	return s.saveAll(result)
}

func (s *Store) DeleteAnime(title, url string) bool {
	entries := s.loadAll()
	nt := normTitle(title)
	nu := normURL(url)
	filtered := make([]models.HistoryEntry, 0, len(entries))
	removed := false
	for _, e := range entries {
		if (nt != "" && normTitle(e.AnimeTitle) == nt) || (nu != "" && normURL(e.URL) == nu) {
			removed = true
			continue
		}
		filtered = append(filtered, e)
	}
	if removed {
		_ = s.saveAll(filtered)
	}
	return removed
}

func (s *Store) ClearHistory(includeSecret bool) int {
	entries := s.loadAll()
	if includeSecret {
		_ = s.saveAll(nil)
		return len(entries)
	}
	kept := make([]models.HistoryEntry, 0)
	removed := 0
	for _, e := range entries {
		if isSecretEntry(e) {
			kept = append(kept, e)
		} else {
			removed++
		}
	}
	_ = s.saveAll(kept)
	return removed
}

func (s *Store) PurgeDeadEntries(deadDomains ...string) int {
	if len(deadDomains) == 0 {
		deadDomains = DeadDomains
	}
	entries := s.loadAll()
	kept := make([]models.HistoryEntry, 0, len(entries))
	removed := 0
	for _, e := range entries {
		low := strings.ToLower(e.URL)
		dead := false
		for _, d := range deadDomains {
			if strings.Contains(low, strings.ToLower(d)) {
				dead = true
				break
			}
		}
		if dead {
			removed++
		} else {
			kept = append(kept, e)
		}
	}
	if removed > 0 {
		_ = s.saveAll(kept)
	}
	return removed
}

func (s *Store) GetAllHistory(limit int, includeSecret bool) []models.HistoryEntry {
	entries := s.loadAll()
	out := make([]models.HistoryEntry, 0, len(entries))
	for _, e := range entries {
		if !includeSecret && isSecretEntry(e) {
			continue
		}
		out = append(out, e)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}
