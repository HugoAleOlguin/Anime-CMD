package history

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/HugoAleOlguin/Anime-CMD/internal/models"
)

func TestHistorySaveDedupeSecretIsolationAndPurge(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(filepath.Join(dir, "history.json"))

	if store.GetLastWatched(false) != nil {
		t.Fatal("expected nil on empty store")
	}

	_ = store.SaveProgress(models.HistoryEntry{
		AnimeTitle: "Dead Anime", URL: "https://ww4.animeonline.ninja/online/dead/", Provider: "animeonline", LastEpisode: "10", Progress: "00:05:00",
	}, false)
	time.Sleep(5 * time.Millisecond)

	_ = store.SaveProgress(models.HistoryEntry{
		AnimeTitle: "Naruto Latino", URL: "https://latanime.org/anime/naruto-latino", Provider: "latanime", LastEpisode: "1", Progress: "00:01:00",
	}, false)
	time.Sleep(5 * time.Millisecond)

	// Guardar entrada secreta: no debe aparecer en GetLastWatched(false)
	_ = store.SaveProgress(models.HistoryEntry{
		AnimeTitle: "Secret OVA", URL: "https://tiohentai.com/hentai/s1", Provider: "secret", LastEpisode: "1",
	}, true)

	last := store.GetLastWatched(false)
	if last == nil || last.AnimeTitle != "Naruto Latino" {
		t.Fatalf("expected Naruto Latino, got %+v", last)
	}
	lastSec := store.GetLastWatched(true)
	if lastSec == nil || lastSec.AnimeTitle != "Secret OVA" {
		t.Fatalf("expected Secret OVA in secret mode, got %+v", lastSec)
	}

	// Actualizar mismo anime con distinto casing -> deduplica
	_ = store.SaveProgress(models.HistoryEntry{
		AnimeTitle: "naruto latino", URL: "https://latanime.org/anime/naruto-latino/", Provider: "latanime", LastEpisode: "4", Progress: "00:12:30",
	}, false)
	all := store.GetAllHistory(50, false)
	if len(all) != 2 {
		t.Fatalf("expected 2 non-secret entries after dedupe, got %d", len(all))
	}
	if all[0].LastEpisode != "4" || all[0].Progress != "00:12:30" {
		t.Fatalf("unexpected updated entry: %+v", all[0])
	}

	// Purgar muertos
	if purged := store.PurgeDeadEntries(); purged != 1 {
		t.Fatalf("expected 1 purged dead entry, got %d", purged)
	}
	if len(store.GetAllHistory(50, false)) != 1 {
		t.Fatalf("expected 1 remaining non-secret entry")
	}

	// ClearHistory(false) mantiene secretos aislados
	if cleared := store.ClearHistory(false); cleared != 1 {
		t.Fatalf("expected 1 cleared, got %d", cleared)
	}
	if store.GetLastWatched(true) == nil {
		t.Fatal("secret entry should remain after non-secret ClearHistory")
	}
}
