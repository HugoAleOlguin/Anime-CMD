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

type SecretProvider struct {
	BaseURL string
}

func NewSecretProvider() *SecretProvider {
	return &SecretProvider{BaseURL: "https://tiohentai.com"}
}

func (p *SecretProvider) ID() string   { return "secret" }
func (p *SecretProvider) Name() string { return "Secret" }

var reSecretFallback = regexp.MustCompile(`(?is)<a\s+href="(/hentai/[^"]+)"[^>]*>.*?<h3[^>]*>([^<]+)</h3>`)

func (p *SecretProvider) Search(ctx context.Context, query string, forceSub bool) []models.AnimeResult {
	target := p.BaseURL + "/directorio?q=" + url.QueryEscape(query)
	raw := config.FetchHTML(ctx, target, 5*time.Second, p.BaseURL+"/")
	if raw == "" {
		return nil
	}
	doc := parseHTML(raw)
	var results []models.AnimeResult
	seen := make(map[string]struct{})

	if doc != nil {
		walkNodes(doc, func(n *html.Node) bool {
			if n.Type != html.ElementNode || n.Data != "article" {
				return true
			}
			a := findFirst(n, func(c *html.Node) bool {
				return c.Type == html.ElementNode && c.Data == "a" && strings.Contains(getAttr(c, "href"), "/hentai/")
			})
			t := findFirst(n, func(c *html.Node) bool {
				return c.Type == html.ElementNode && (c.Data == "h3" || c.Data == "h2" || c.Data == "h4" || c.Data == "span")
			})
			if a == nil || t == nil {
				return true
			}
			href := getAttr(a, "href")
			if !strings.HasPrefix(href, "http") {
				href = p.BaseURL + href
			}
			if _, dup := seen[href]; dup {
				return false
			}
			seen[href] = struct{}{}
			results = append(results, models.AnimeResult{
				Title:        nodeText(t),
				URL:          href,
				ProviderID:   p.ID(),
				ProviderName: p.Name(),
				AudioType:    models.AudioSub,
			})
			return false
		})
	}
	if len(results) == 0 {
		for _, m := range reSecretFallback.FindAllStringSubmatch(raw, -1) {
			href := p.BaseURL + m[1]
			if _, dup := seen[href]; dup {
				continue
			}
			seen[href] = struct{}{}
			results = append(results, models.AnimeResult{
				Title:        strings.TrimSpace(m[2]),
				URL:          href,
				ProviderID:   p.ID(),
				ProviderName: p.Name(),
				AudioType:    models.AudioSub,
			})
		}
	}
	return results
}

func (p *SecretProvider) GetEpisodes(ctx context.Context, animeURL string) []models.EpisodeItem {
	parts := strings.Split(strings.TrimRight(animeURL, "/"), "/")
	slug := parts[len(parts)-1]
	raw := config.FetchHTML(ctx, animeURL, 5*time.Second, p.BaseURL+"/")
	if raw != "" {
		if m := reTioEpisodes.FindStringSubmatch(raw); len(m) > 1 {
			var eps []int
			if err := json.Unmarshal([]byte(m[1]), &eps); err == nil && len(eps) > 0 {
				sort.Ints(eps)
				out := make([]models.EpisodeItem, 0, len(eps))
				for _, n := range eps {
					ns := strconv.Itoa(n)
					out = append(out, models.EpisodeItem{
						Number: ns,
						Title:  "Capítulo " + ns,
						URL:    p.BaseURL + "/ver/" + slug + "-" + ns,
					})
				}
				return out
			}
		}
	}
	return []models.EpisodeItem{{
		Number: "1",
		Title:  "Capítulo 1",
		URL:    p.BaseURL + "/ver/" + slug + "-1",
	}}
}

func (p *SecretProvider) GetEmbedURLs(ctx context.Context, episodeURL, prefAudio string, episodeNum int) []models.EmbedItem {
	target := episodeURL
	if episodeNum > 0 && !strings.Contains(target, "/ver/") {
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
	var out []models.EmbedItem
	for _, v := range videos {
		if len(v) < 2 {
			continue
		}
		srv, _ := v[0].(string)
		u, _ := v[1].(string)
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			continue
		}
		if strings.Contains(strings.ToLower(u), "mega.nz") {
			continue
		}
		out = append(out, models.EmbedItem{
			Server:  srv,
			URL:     u,
			Referer: p.BaseURL + "/",
			Lang:    "sub",
		})
	}
	return out
}
