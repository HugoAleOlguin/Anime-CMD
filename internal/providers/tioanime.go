package providers

import (
	"context"
	"encoding/json"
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

type TioAnimeProvider struct {
	BaseURL string
}

func NewTioAnimeProvider() *TioAnimeProvider {
	return &TioAnimeProvider{BaseURL: "https://tioanime.com"}
}

func (p *TioAnimeProvider) ID() string   { return "tioanime" }
func (p *TioAnimeProvider) Name() string { return "TioAnime" }

var (
	reTioEpisodes = regexp.MustCompile(`var episodes = (\[.*?\]);`)
	reTioVideos   = regexp.MustCompile(`var videos = (\[.*?\]);`)
)

func (p *TioAnimeProvider) Search(ctx context.Context, query string, forceSub bool) []models.AnimeResult {
	target := p.BaseURL + "/directorio?q=" + url.QueryEscape(query)
	raw := config.FetchHTML(ctx, target, 4500*time.Millisecond, p.BaseURL+"/")
	if raw == "" {
		return nil
	}
	doc := parseHTML(raw)
	if doc == nil {
		return nil
	}

	var results []models.AnimeResult
	seen := make(map[string]struct{})

	walkNodes(doc, func(n *html.Node) bool {
		if n.Type != html.ElementNode || !hasClass(n, "anime") {
			return true
		}
		a := findFirst(n, func(c *html.Node) bool { return c.Type == html.ElementNode && c.Data == "a" && getAttr(c, "href") != "" })
		titleEl := findFirst(n, func(c *html.Node) bool { return hasClass(c, "title") })
		if a == nil || titleEl == nil {
			return true
		}
		href := strings.TrimSpace(getAttr(a, "href"))
		if !strings.HasPrefix(href, "http") {
			href = p.BaseURL + href
		}
		if _, dup := seen[href]; dup {
			return false
		}
		seen[href] = struct{}{}

		title := nodeText(titleEl)
		if title == "" {
			return false
		}
		tLow := strings.ToLower(title)
		hLow := strings.ToLower(href)
		audio := models.AudioSub
		if strings.Contains(tLow, "latino") || strings.HasSuffix(hLow, "-latino") {
			audio = models.AudioLatino
		} else if strings.Contains(tLow, "castellano") || strings.HasSuffix(hLow, "-castellano") {
			audio = models.AudioCastellano
		}

		results = append(results, models.AnimeResult{
			Title:        title,
			URL:          href,
			ProviderID:   p.ID(),
			ProviderName: p.Name(),
			AudioType:    audio,
		})
		return false
	})
	return results
}

func (p *TioAnimeProvider) GetEpisodes(ctx context.Context, animeURL string) []models.EpisodeItem {
	raw := config.FetchHTML(ctx, animeURL, 5*time.Second, p.BaseURL+"/")
	if raw == "" {
		return nil
	}
	total := 1
	if m := reTioEpisodes.FindStringSubmatch(raw); len(m) > 1 {
		var eps []int
		if err := json.Unmarshal([]byte(m[1]), &eps); err == nil {
			for _, n := range eps {
				if n > total {
					total = n
				}
			}
		}
	}
	parts := strings.Split(strings.TrimRight(animeURL, "/"), "/")
	slug := parts[len(parts)-1]
	out := make([]models.EpisodeItem, 0, total)
	for i := 1; i <= total; i++ {
		num := strconv.Itoa(i)
		out = append(out, models.EpisodeItem{
			Number: num,
			Title:  "Episodio " + num,
			URL:    p.BaseURL + "/ver/" + slug + "-" + num,
		})
	}
	return out
}

func (p *TioAnimeProvider) GetEmbedURLs(ctx context.Context, episodeURL, prefAudio string, episodeNum int) []models.EmbedItem {
	target := episodeURL
	if !strings.Contains(target, "/ver/") && episodeNum > 0 {
		parts := strings.Split(strings.TrimRight(episodeURL, "/"), "/")
		slug := parts[len(parts)-1]
		target = p.BaseURL + "/ver/" + slug + "-" + strconv.Itoa(episodeNum)
	}
	raw := config.FetchHTML(ctx, target, 5*time.Second, p.BaseURL+"/")
	if raw == "" {
		return nil
	}
	m := reTioVideos.FindStringSubmatch(raw)
	if len(m) < 2 {
		return nil
	}
	var videos [][]any
	if err := json.Unmarshal([]byte(m[1]), &videos); err != nil {
		return nil
	}

	var embeds []models.EmbedItem
	for _, row := range videos {
		if len(row) < 2 {
			continue
		}
		srv, _ := row[0].(string)
		u, _ := row[1].(string)
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			continue
		}
		if strings.Contains(strings.ToLower(u), "mega.nz") {
			continue
		}
		embeds = append(embeds, models.EmbedItem{
			Server:  srv,
			URL:     u,
			Referer: target,
			Lang:    "sub",
		})
	}
	sort.SliceStable(embeds, func(i, j int) bool {
		return serverScore(embeds[i].URL) < serverScore(embeds[j].URL)
	})
	return embeds
}
