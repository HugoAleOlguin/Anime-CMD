package providers

import (
	"context"
	"encoding/base64"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/HugoAleOlguin/Anime-CMD/internal/config"
	"github.com/HugoAleOlguin/Anime-CMD/internal/models"
	"golang.org/x/net/html"
)

type LatanimeProvider struct {
	BaseURL string
}

func NewLatanimeProvider() *LatanimeProvider {
	return &LatanimeProvider{BaseURL: "https://latanime.org"}
}

func (p *LatanimeProvider) ID() string   { return "latanime" }
func (p *LatanimeProvider) Name() string { return "Latanime" }

var (
	reYearTail   = regexp.MustCompile(`\s+\b(19\d\d|20\d\d)\b.*$`)
	reEpNumLat   = regexp.MustCompile(`(?i)episodio-(\d+(?:\.\d+)?)`)
	reEpNumEnd   = regexp.MustCompile(`-(\d+)/?$`)
	reDataPlayer = regexp.MustCompile(`data-player=["']([^"']+)["']`)
)

func (p *LatanimeProvider) Search(ctx context.Context, query string, forceSub bool) []models.AnimeResult {
	target := p.BaseURL + "/buscar?q=" + url.QueryEscape(query)
	raw := config.FetchHTML(ctx, target, 4500*time.Millisecond, p.BaseURL+"/")
	if raw == "" {
		return nil
	}
	return p.ParseSearchHTML(raw)
}

func (p *LatanimeProvider) ParseSearchHTML(raw string) []models.AnimeResult {
	doc := parseHTML(raw)
	if doc == nil {
		return nil
	}
	var results []models.AnimeResult
	seen := make(map[string]struct{})

	walkNodes(doc, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "a" {
			return true
		}
		href := strings.TrimSpace(getAttr(n, "href"))
		if !strings.Contains(href, "/anime/") {
			return true
		}
		if !strings.HasPrefix(href, "http") {
			href = strings.TrimRight(p.BaseURL, "/") + "/" + strings.TrimLeft(href, "/")
		}
		if _, dup := seen[href]; dup {
			return true
		}
		seen[href] = struct{}{}

		title := ""
		if h := findFirst(n, func(c *html.Node) bool {
			return c.Type == html.ElementNode && (c.Data == "h3" || c.Data == "h2" || c.Data == "h4" || c.Data == "h5")
		}); h != nil {
			title = nodeText(h)
		}
		if title == "" {
			if img := findFirst(n, func(c *html.Node) bool {
				return c.Type == html.ElementNode && c.Data == "img" && getAttr(c, "alt") != ""
			}); img != nil {
				title = strings.Join(strings.Fields(getAttr(img, "alt")), " ")
			}
		}
		if title == "" {
			title = strings.TrimSpace(reYearTail.ReplaceAllString(nodeText(n), ""))
		}
		if title == "" {
			return true
		}

		cardLow := strings.ToLower(nodeText(n))
		hrefLow := strings.ToLower(href)
		tLow := strings.ToLower(title)

		audio := models.AudioSub
		if strings.Contains(tLow, "latino") || strings.Contains(hrefLow, "-latino") || strings.Contains(hrefLow, "audio-latino") || strings.Contains(cardLow, "latino") {
			audio = models.AudioLatino
		} else if strings.Contains(tLow, "castellano") || strings.Contains(hrefLow, "-castellano") || strings.Contains(cardLow, "castellano") {
			audio = models.AudioCastellano
		}

		results = append(results, models.AnimeResult{
			Title:        title,
			URL:          href,
			ProviderID:   p.ID(),
			ProviderName: p.Name(),
			AudioType:    audio,
		})
		return true
	})
	return results
}

func (p *LatanimeProvider) GetEpisodes(ctx context.Context, animeURL string) []models.EpisodeItem {
	raw := config.FetchHTML(ctx, animeURL, 5*time.Second, p.BaseURL+"/")
	if raw == "" {
		return nil
	}
	return p.ParseEpisodesHTML(raw)
}

func (p *LatanimeProvider) ParseEpisodesHTML(raw string) []models.EpisodeItem {
	doc := parseHTML(raw)
	if doc == nil {
		return nil
	}
	type epEntry struct {
		key  float64
		item models.EpisodeItem
	}
	seen := make(map[float64]struct{})
	var list []epEntry

	walkNodes(doc, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "a" {
			return true
		}
		href := strings.TrimSpace(getAttr(n, "href"))
		if !strings.Contains(href, "/ver/") {
			return true
		}
		if !strings.HasPrefix(href, "http") {
			href = strings.TrimRight(p.BaseURL, "/") + "/" + strings.TrimLeft(href, "/")
		}
		m := reEpNumLat.FindStringSubmatch(href)
		if len(m) < 2 {
			m = reEpNumEnd.FindStringSubmatch(href)
		}
		if len(m) < 2 {
			return true
		}
		numStr := m[1]
		numVal, err := strconv.ParseFloat(numStr, 64)
		if err != nil {
			return true
		}
		if _, ok := seen[numVal]; ok {
			return true
		}
		seen[numVal] = struct{}{}
		list = append(list, epEntry{
			key: numVal,
			item: models.EpisodeItem{
				Number: numStr,
				Title:  "Episodio " + numStr,
				URL:    href,
			},
		})
		return true
	})

	sort.Slice(list, func(i, j int) bool { return list[i].key < list[j].key })
	out := make([]models.EpisodeItem, len(list))
	for i, e := range list {
		out[i] = e.item
	}
	return out
}

func (p *LatanimeProvider) GetEmbedURLs(ctx context.Context, episodeURL, prefAudio string, episodeNum int) []models.EmbedItem {
	target := episodeURL
	if !strings.Contains(target, "/ver/") && episodeNum > 0 {
		parts := strings.Split(strings.TrimRight(episodeURL, "/"), "/")
		slug := parts[len(parts)-1]
		target = p.BaseURL + "/ver/" + slug + "-episodio-" + strconv.Itoa(episodeNum)
	}
	raw := config.FetchHTML(ctx, target, 5*time.Second, p.BaseURL+"/")
	if raw == "" {
		return nil
	}
	return p.ParseEmbedsHTML(raw, target, prefAudio)
}

func (p *LatanimeProvider) ParseEmbedsHTML(raw, referer, prefAudio string) []models.EmbedItem {
	matches := reDataPlayer.FindAllStringSubmatch(raw, -1)
	seen := make(map[string]struct{})
	var urls []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		decBytes, err := base64.StdEncoding.DecodeString(m[1])
		if err != nil {
			decBytes, err = base64.RawStdEncoding.DecodeString(m[1])
			if err != nil {
				continue
			}
		}
		u := strings.TrimSpace(string(decBytes))
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			continue
		}
		if strings.Contains(strings.ToLower(u), "mega.nz") {
			continue
		}
		if _, dup := seen[u]; dup {
			continue
		}
		seen[u] = struct{}{}
		urls = append(urls, u)
	}

	sort.SliceStable(urls, func(i, j int) bool {
		return serverScore(urls[i]) < serverScore(urls[j])
	})

	out := make([]models.EmbedItem, 0, len(urls))
	for _, u := range urls {
		out = append(out, models.EmbedItem{
			Server:  "latanime",
			URL:     u,
			Referer: referer,
			Lang:    prefAudio,
		})
	}
	return out
}
