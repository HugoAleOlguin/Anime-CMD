package models

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type AudioType string

const (
	AudioLatino     AudioType = "[LAT]"
	AudioMulti      AudioType = "[LAT+]"
	AudioCastellano AudioType = "[CAST]"
	AudioSub        AudioType = "[SUB]"
)

func AudioTypeFromText(text string) AudioType {
	t := strings.ToLower(text)
	if strings.Contains(t, "latino") || strings.Contains(t, "audio latino") {
		return AudioLatino
	}
	if strings.Contains(t, "castellano") {
		return AudioCastellano
	}
	return AudioSub
}

type AnimeResult struct {
	Title        string
	URL          string
	ProviderID   string
	ProviderName string
	AudioType    AudioType
}

type EpisodeItem struct {
	Number         string
	Title          string
	URL            string
	Season         string
	IsSeasonHeader bool
}

type EmbedItem struct {
	Server  string
	URL     string
	Referer string
	Lang    string
}

type StreamSource struct {
	ServerName string
	StreamURL  string
	Referer    string
}

type HistoryEntry struct {
	AnimeTitle  string `json:"anime_title"`
	URL         string `json:"url"`
	Provider    string `json:"provider"`
	LastEpisode string `json:"last_episode"`
	Progress    string `json:"progress"`
	UpdatedAt   string `json:"updated_at"`
	IsSecret    bool   `json:"is_secret"`
}

var reSeasonNum = regexp.MustCompile(`(\d+)`)

func (e EpisodeItem) SeasonBadgePlain() string {
	s := strings.TrimSpace(e.Season)
	if s == "" {
		return ""
	}
	if m := reSeasonNum.FindStringSubmatch(s); len(m) > 1 {
		return fmt.Sprintf("[T%s]", m[1])
	}
	low := strings.ToLower(s)
	switch {
	case strings.Contains(low, "pelicula") || strings.Contains(low, "película"):
		return "[PELI]"
	case strings.Contains(low, "ova"):
		return "[OVA]"
	case strings.Contains(low, "especial"):
		return "[ESP]"
	default:
		return ""
	}
}

func (e EpisodeItem) CleanDisplayTitle() string {
	raw := strings.TrimSpace(e.Title)
	low := strings.ToLower(raw)
	if raw == "" ||
		low == "episodio "+strings.ToLower(e.Number) ||
		low == "capitulo "+strings.ToLower(e.Number) ||
		low == "capítulo "+strings.ToLower(e.Number) {
		return "Capítulo " + e.Number
	}
	return raw
}

func (e EpisodeItem) PaddedNumber() string {
	if n, err := strconv.Atoi(e.Number); err == nil && n >= 0 && n < 100 {
		return fmt.Sprintf("%02d", n)
	}
	return e.Number
}
