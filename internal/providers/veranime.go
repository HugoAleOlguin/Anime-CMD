package providers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HugoAleOlguin/Anime-CMD/internal/config"
	"github.com/HugoAleOlguin/Anime-CMD/internal/models"
	"golang.org/x/net/html"
)

type VerAnimeProvider struct {
	BaseURL string
}

func NewVerAnimeProvider() *VerAnimeProvider {
	return &VerAnimeProvider{BaseURL: "https://veranime.ninja"}
}

func (p *VerAnimeProvider) ID() string   { return "veranime" }
func (p *VerAnimeProvider) Name() string { return "Anime Ninja" }

var (
	reEpDateTail = regexp.MustCompile(`[A-Za-z]{3,}\.?\s+\d{1,2},\s+\d{4}$`)
	reZeroNum    = regexp.MustCompile(`-\s*0$`)
	reScriptBody = regexp.MustCompile(`(?is)<script[^>]*>(.*?)</script>`)
	reDataPost   = regexp.MustCompile(`data-post=["'](\d+)["']`)
	reDataNume   = regexp.MustCompile(`data-nume=["'](\d+)["']`)
)

func XORDecodeURL(encoded, pk string) string {
	if encoded == "" || pk == "" {
		return encoded
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(encoded)
		if err != nil {
			return encoded
		}
	}
	pkBytes := []byte(pk)
	out := make([]byte, len(raw))
	for i, b := range raw {
		out[i] = b ^ pkBytes[i%len(pkBytes)]
	}
	return string(out)
}

func (p *VerAnimeProvider) Search(ctx context.Context, query string, forceSub bool) []models.AnimeResult {
	target := p.BaseURL + "/?s=" + url.QueryEscape(query)
	raw := config.FetchHTML(ctx, target, 4500*time.Millisecond, p.BaseURL+"/")
	if raw == "" {
		return nil
	}
	return p.ParseSearchHTML(raw)
}

func (p *VerAnimeProvider) ParseSearchHTML(raw string) []models.AnimeResult {
	doc := parseHTML(raw)
	if doc == nil {
		return nil
	}

	var resultItems []*html.Node
	walkNodes(doc, func(n *html.Node) bool {
		if hasClass(n, "result-item") {
			if art := findFirst(n, func(c *html.Node) bool { return c.Type == html.ElementNode && c.Data == "article" }); art != nil {
				resultItems = append(resultItems, art)
			}
			return false
		}
		return true
	})

	if len(resultItems) == 0 {
		walkNodes(doc, func(n *html.Node) bool {
			if hasClass(n, "search-page") {
				walkNodes(n, func(c *html.Node) bool {
					if c.Type == html.ElementNode && c.Data == "article" {
						resultItems = append(resultItems, c)
						return false
					}
					return true
				})
				return false
			}
			return true
		})
	}

	var results []models.AnimeResult
	seen := make(map[string]struct{})
	for _, art := range resultItems {
		titleLink := findFirst(art, func(c *html.Node) bool {
			if c.Type != html.ElementNode || c.Data != "a" || getAttr(c, "href") == "" {
				return false
			}
			if c.Parent != nil && (hasClass(c.Parent, "title") || c.Parent.Data == "h3") {
				return true
			}
			return false
		})
		if titleLink == nil {
			continue
		}
		href := strings.TrimSpace(getAttr(titleLink, "href"))
		if href == "" || strings.Contains(href, "/episodio/") || strings.Contains(href, "/ver/") {
			continue
		}
		if _, dup := seen[href]; dup {
			continue
		}
		seen[href] = struct{}{}

		title := nodeText(titleLink)
		if title == "" {
			continue
		}

		descNode := findFirst(art, func(c *html.Node) bool {
			return hasClass(c, "contenido") || (c.Type == html.ElementNode && c.Data == "p")
		})
		descLow := strings.ToLower(nodeText(descNode))
		tLow := strings.ToLower(title)

		audio := models.AudioMulti
		if strings.Contains(tLow, "latino") || strings.Contains(descLow, "audio latino") {
			audio = models.AudioLatino
		} else if strings.Contains(tLow, "castellano") || strings.Contains(descLow, "castellano") {
			audio = models.AudioCastellano
		}

		results = append(results, models.AnimeResult{
			Title:        title,
			URL:          href,
			ProviderID:   p.ID(),
			ProviderName: p.Name(),
			AudioType:    audio,
		})
	}
	return results
}

func (p *VerAnimeProvider) GetEpisodes(ctx context.Context, animeURL string) []models.EpisodeItem {
	raw := config.FetchHTML(ctx, animeURL, 5*time.Second, p.BaseURL+"/")
	if raw == "" {
		return nil
	}
	return p.ParseEpisodesHTML(raw, animeURL)
}

func (p *VerAnimeProvider) ParseEpisodesHTML(raw, animeURL string) []models.EpisodeItem {
	doc := parseHTML(raw)
	if doc == nil {
		return nil
	}

	var seBlocks []*html.Node
	walkNodes(doc, func(n *html.Node) bool {
		if hasClass(n, "se-c") {
			seBlocks = append(seBlocks, n)
			return false
		}
		return true
	})

	var items []models.EpisodeItem
	epCounter := 0

	parseLis := func(container *html.Node, seasonTitle string) {
		walkNodes(container, func(n *html.Node) bool {
			if n.Type != html.ElementNode || n.Data != "li" {
				return true
			}
			a := findFirst(n, func(c *html.Node) bool {
				return c.Type == html.ElementNode && c.Data == "a" && getAttr(c, "href") != ""
			})
			if a == nil {
				return true
			}
			href := strings.TrimSpace(getAttr(a, "href"))
			if !strings.Contains(href, "/ver/") && !strings.Contains(href, "/episodio/") {
				return true
			}

			numNode := findFirst(n, func(c *html.Node) bool { return hasClass(c, "numerando") })
			numTxt := nodeText(numNode)
			if reZeroNum.MatchString(numTxt) || numTxt == "0" {
				return false
			}

			epTitleNode := findFirst(n, func(c *html.Node) bool { return hasClass(c, "episodiotitle") })
			epTitle := ""
			if epTitleNode != nil {
				if ta := findFirst(epTitleNode, func(c *html.Node) bool { return c.Type == html.ElementNode && c.Data == "a" }); ta != nil {
					epTitle = nodeText(ta)
				} else {
					epTitle = nodeText(epTitleNode)
				}
				epTitle = strings.TrimSpace(reEpDateTail.ReplaceAllString(epTitle, ""))
			}

			epCounter++
			epNum := strconv.Itoa(epCounter)
			if epTitle == "" {
				epTitle = "Episodio " + epNum
			}
			items = append(items, models.EpisodeItem{
				Number: epNum,
				Title:  epTitle,
				URL:    href,
				Season: seasonTitle,
			})
			return false
		})
	}

	if len(seBlocks) > 0 {
		for idx, blk := range seBlocks {
			sNumNode := findFirst(blk, func(c *html.Node) bool { return hasClass(c, "se-t") })
			sNum := nodeText(sNumNode)
			if sNum == "" {
				sNum = strconv.Itoa(idx + 1)
			}
			sTitle := "Temporada " + sNum
			items = append(items, models.EpisodeItem{
				Number:         "HEADER",
				Title:          sTitle,
				URL:            animeURL,
				Season:         sTitle,
				IsSeasonHeader: true,
			})
			parseLis(blk, sTitle)
		}
	} else {
		walkNodes(doc, func(n *html.Node) bool {
			if hasClass(n, "episodios") {
				parseLis(n, "Temporada 1")
				return false
			}
			return true
		})
	}

	if len(items) == 0 && (strings.Contains(animeURL, "/pelicula/") || strings.Contains(raw, "data-post=")) {
		h1 := findFirst(doc, func(c *html.Node) bool { return c.Type == html.ElementNode && c.Data == "h1" })
		title := nodeText(h1)
		if title == "" {
			title = "Película Completa"
		}
		return []models.EpisodeItem{{
			Number: "1",
			Title:  title,
			URL:    animeURL,
			Season: "Película",
		}}
	}

	return items
}

type mspPayload struct {
	OK    bool `json:"ok"`
	PK    string `json:"pk"`
	Langs []struct {
		Code  string `json:"code"`
		Name  string `json:"name"`
		Items []struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"items"`
	} `json:"langs"`
}

func (p *VerAnimeProvider) ParseMultiserverHTML(msHTML, embedURL, prefAudio string) []models.EmbedItem {
	var payload *mspPayload
	for _, m := range reScriptBody.FindAllStringSubmatch(msHTML, -1) {
		if len(m) < 2 || !strings.Contains(m[1], `"langs"`) {
			continue
		}
		body := strings.TrimSpace(m[1])
		var cand mspPayload
		if err := json.Unmarshal([]byte(body), &cand); err == nil && len(cand.Langs) > 0 {
			payload = &cand
			break
		}
		// Fallback decode desde primer '{'
		for idx := strings.IndexByte(body, '{'); idx >= 0; {
			dec := json.NewDecoder(strings.NewReader(body[idx:]))
			var cand2 mspPayload
			if err := dec.Decode(&cand2); err == nil && len(cand2.Langs) > 0 {
				payload = &cand2
				break
			}
			next := strings.IndexByte(body[idx+1:], '{')
			if next < 0 {
				break
			}
			idx += 1 + next
		}
		if payload != nil {
			break
		}
	}

	if payload == nil {
		return nil
	}

	desired := []string{"LAT", "SUB", "ES"}
	if prefAudio == "sub" {
		desired = []string{"SUB", "LAT", "ES"}
	}

	type srvPair struct {
		name string
		url  string
	}
	byCode := make(map[string][]srvPair)
	var codeOrder []string

	for _, lg := range payload.Langs {
		code := strings.ToUpper(strings.TrimSpace(lg.Code))
		if code == "" {
			nLow := strings.ToLower(lg.Name)
			switch {
			case strings.Contains(nLow, "latino"):
				code = "LAT"
			case strings.Contains(nLow, "castellano") || strings.Contains(nLow, "español"):
				code = "ES"
			default:
				code = "SUB"
			}
		}
		if _, exists := byCode[code]; !exists {
			codeOrder = append(codeOrder, code)
		}
		for _, it := range lg.Items {
			byCode[code] = append(byCode[code], srvPair{name: it.Name, url: it.URL})
		}
	}

	var ordered []string
	used := make(map[string]bool)
	for _, c := range desired {
		if _, ok := byCode[c]; ok {
			ordered = append(ordered, c)
			used[c] = true
		}
	}
	for _, c := range codeOrder {
		if !used[c] {
			ordered = append(ordered, c)
		}
	}

	baseRef := p.BaseURL + "/"
	if u, err := url.Parse(embedURL); err == nil && u.Scheme != "" && u.Host != "" {
		baseRef = fmt.Sprintf("%s://%s/", u.Scheme, u.Host)
	}

	var out []models.EmbedItem
	seen := make(map[string]struct{})
	for _, code := range ordered {
		langLabel := "sub"
		if code == "LAT" {
			langLabel = "latino"
		} else if code == "ES" {
			langLabel = "castellano"
		}

		var decoded []srvPair
		for _, it := range byCode[code] {
			decURL := strings.TrimSpace(XORDecodeURL(it.url, payload.PK))
			if !strings.HasPrefix(decURL, "http://") && !strings.HasPrefix(decURL, "https://") {
				continue
			}
			if strings.Contains(strings.ToLower(decURL), "mega.nz") {
				continue
			}
			if _, dup := seen[decURL]; dup {
				continue
			}
			seen[decURL] = struct{}{}
			name := it.name
			if name == "" {
				name = "veranime"
			}
			decoded = append(decoded, srvPair{name: name, url: decURL})
		}

		sort.SliceStable(decoded, func(i, j int) bool {
			return serverScore(decoded[i].url) < serverScore(decoded[j].url)
		})
		for _, d := range decoded {
			out = append(out, models.EmbedItem{
				Server:  d.name,
				URL:     d.url,
				Referer: baseRef,
				Lang:    langLabel,
			})
		}
	}
	return out
}

func (p *VerAnimeProvider) GetEmbedURLs(ctx context.Context, episodeURL, prefAudio string, episodeNum int) []models.EmbedItem {
	target := episodeURL
	if !strings.Contains(target, "/ver/") && !strings.Contains(target, "/episodio/") && !strings.Contains(target, "/pelicula/") {
		eps := p.GetEpisodes(ctx, episodeURL)
		var realEps []models.EpisodeItem
		for _, e := range eps {
			if !e.IsSeasonHeader {
				realEps = append(realEps, e)
			}
		}
		if episodeNum >= 1 && episodeNum <= len(realEps) {
			target = realEps[episodeNum-1].URL
		} else if len(realEps) > 0 {
			target = realEps[0].URL
		}
	}

	raw := config.FetchHTML(ctx, target, 5*time.Second, p.BaseURL+"/")
	if raw == "" {
		return nil
	}

	type tab struct{ post, nume, typ string }
	var tabs []tab
	doc := parseHTML(raw)
	if doc != nil {
		walkNodes(doc, func(n *html.Node) bool {
			if n.Type == html.ElementNode {
				post := getAttr(n, "data-post")
				nume := getAttr(n, "data-nume")
				if post != "" && nume != "" {
					typ := getAttr(n, "data-type")
					if typ == "" {
						typ = "tv"
					}
					tabs = append(tabs, tab{post: post, nume: nume, typ: typ})
				}
			}
			return true
		})
	}
	if len(tabs) == 0 {
		pm := reDataPost.FindAllStringSubmatch(raw, -1)
		nm := reDataNume.FindAllStringSubmatch(raw, -1)
		for i := 0; i < len(pm) && i < len(nm); i++ {
			tabs = append(tabs, tab{post: pm[i][1], nume: nm[i][1], typ: "tv"})
		}
	}
	if len(tabs) > 3 {
		tabs = tabs[:3]
	}

	baseHost := p.BaseURL
	if u, err := url.Parse(target); err == nil && u.Scheme != "" && u.Host != "" {
		baseHost = fmt.Sprintf("%s://%s", u.Scheme, u.Host)
	}

	var (
		mu        sync.Mutex
		wg        sync.WaitGroup
		embedURLs []string
		seenEmb   = make(map[string]struct{})
	)
	for _, t := range tabs {
		t := t
		wg.Add(1)
		go func() {
			defer wg.Done()
			form := url.Values{
				"action": {"doo_player_ajax"},
				"post":   {t.post},
				"nume":   {t.nume},
				"type":   {t.typ},
			}
			res := config.PostForm(ctx, baseHost+"/wp-admin/admin-ajax.php", form, 4500*time.Millisecond, target)
			if res == "" {
				return
			}
			var resp struct {
				EmbedURL string `json:"embed_url"`
			}
			if err := json.Unmarshal([]byte(res), &resp); err == nil &&
				(strings.HasPrefix(resp.EmbedURL, "http://") || strings.HasPrefix(resp.EmbedURL, "https://")) {
				mu.Lock()
				if _, ok := seenEmb[resp.EmbedURL]; !ok {
					seenEmb[resp.EmbedURL] = struct{}{}
					embedURLs = append(embedURLs, resp.EmbedURL)
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	var servers []models.EmbedItem
	for _, emb := range embedURLs {
		msHTML := config.FetchHTML(ctx, emb, 5*time.Second, target)
		if msHTML != "" && strings.Contains(msHTML, `"langs"`) {
			servers = append(servers, p.ParseMultiserverHTML(msHTML, emb, prefAudio)...)
		} else {
			servers = append(servers, models.EmbedItem{
				Server:  "direct",
				URL:     emb,
				Referer: target,
				Lang:    "sub",
			})
		}
	}
	return servers
}
