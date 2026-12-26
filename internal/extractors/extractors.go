package extractors

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HugoAleOlguin/Anime-CMD/internal/config"
	"github.com/HugoAleOlguin/Anime-CMD/internal/models"
)

var (
	reDirectStream  = regexp.MustCompile(`(?i)(?:\.(?:mp4|m3u8)(?:[?#]|$)|/m3u8/[a-zA-Z0-9]+)`)
	reMp4PlayerSrc  = regexp.MustCompile(`player\.src\(\s*\{\s*type:\s*["']video/mp4["'],\s*src:\s*["'](https?://[^'"]+)["']`)
	reMp4DirectSrc  = regexp.MustCompile(`src\s*[:=]\s*["'](https?://[^'"]+\.mp4(?:[?#][^'"]*)?)["']`)
	reYUFile        = regexp.MustCompile(`file:\s*["'](https?://[^'"]+\.mp4[^'"]*)["']`)
	reYUDataURL     = regexp.MustCompile(`data-url=["']([^"']+\.mp4[^"']*)["']`)
	reVoeRedirect   = regexp.MustCompile(`window\.location\.href\s*=\s*["'](https?://[^'"]+)["']`)
	reVoeHLS        = regexp.MustCompile(`["']hls["']\s*:\s*["'](https?://[^'"]+)["']`)
	reVoeMP4        = regexp.MustCompile(`["']mp4["']\s*:\s*["'](https?://[^'"]+)["']`)
	rePackedJS      = regexp.MustCompile(`(?s)eval\(function\(p,a,c,k,e,d\)\{.*?return p\}\('(.*?)',(\d+),(\d+),'([^']+)'\.split\('\|'\)`)
	reM3U8URL       = regexp.MustCompile(`https?://[^\s"']+\.m3u8[^\s"']*`)
	reSWFile        = regexp.MustCompile(`file:\s*["'](https?://[^'"]+\.m3u8[^'"]*)["']`)
	reSWSources     = regexp.MustCompile(`sources:\s*\[\{\s*file:\s*["'](https?://[^'"]+)["']`)
	reMFDownload    = regexp.MustCompile(`href=["'](https?://download[^'"]+)["']`)
	reMFAria        = regexp.MustCompile(`aria-label=["']Download file["']\s+href=["']([^"']+)["']`)
	reSTDomain      = regexp.MustCompile(`streamtape\.[a-z0-9]+`)
	reWordBoundary  = regexp.MustCompile(`\b[0-9a-zA-Z]+\b`)
	reSTRobotLink   = regexp.MustCompile(`document\.getElementById\(['"](?:robotlink|botlink)['"]\)\.innerHTML\s*=\s*['"]([^'"]+)['"]\s*\+\s*\(['"]([^'"]+)['"]\)\.substring\((\d+)\)(?:\.substring\((\d+)\))?`)
)

func IsSafeHTTPURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		return false
	}
	if strings.HasPrefix(s, "-") || strings.Contains(s, `\`) {
		return false
	}
	low := strings.ToLower(s)
	if strings.Contains(low, "smb:") || strings.Contains(low, "file:") {
		return false
	}
	return true
}

func VerifyStream(ctx context.Context, rawURL, referer string) bool {
	if !IsSafeHTTPURL(rawURL) {
		return false
	}
	reqCtx, cancel := context.WithTimeout(ctx, 1600*time.Millisecond)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", config.UserAgent)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	if !strings.Contains(strings.ToLower(rawURL), ".m3u8") {
		req.Header.Set("Range", "bytes=0-1024")
	}

	resp, err := config.InsecureClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode == 401 || resp.StatusCode == 403 || resp.StatusCode == 404 || resp.StatusCode == 410 {
		return false
	}
	ctype := strings.ToLower(resp.Header.Get("Content-Type"))
	for _, bad := range []string{"text/html", "javascript", "text/css", "image/", "application/json"} {
		if strings.Contains(ctype, bad) {
			return false
		}
	}
	return resp.StatusCode == 200 || resp.StatusCode == 206
}

func UnpackPackedJS(html string) string {
	m := rePackedJS.FindStringSubmatch(html)
	if len(m) < 5 {
		return ""
	}
	p := m[1]
	base, err1 := strconv.Atoi(m[2])
	count, err2 := strconv.Atoi(m[3])
	if err1 != nil || err2 != nil || base < 2 || base > 62 {
		return ""
	}
	keywords := strings.Split(m[4], "|")
	const digits = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	toBase := func(n int) string {
		if n == 0 {
			return "0"
		}
		var buf []byte
		for n > 0 {
			buf = append(buf, digits[n%base])
			n /= base
		}
		for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
			buf[i], buf[j] = buf[j], buf[i]
		}
		return string(buf)
	}

	dict := make(map[string]string, count)
	for i := 0; i < count && i < len(keywords); i++ {
		if keywords[i] != "" {
			dict[toBase(i)] = keywords[i]
		}
	}
	unpacked := reWordBoundary.ReplaceAllStringFunc(p, func(tok string) string {
		if repl, ok := dict[tok]; ok {
			return repl
		}
		return tok
	})
	return reM3U8URL.FindString(unpacked)
}

func extractMp4upload(ctx context.Context, embedURL, referer string) *models.StreamSource {
	html := config.FetchHTML(ctx, embedURL, 3*time.Second, referer)
	if html == "" {
		return nil
	}
	if m := reMp4PlayerSrc.FindStringSubmatch(html); len(m) > 1 {
		return &models.StreamSource{ServerName: "Mp4upload", StreamURL: m[1], Referer: "https://www.mp4upload.com/"}
	}
	if m := reMp4DirectSrc.FindStringSubmatch(html); len(m) > 1 {
		return &models.StreamSource{ServerName: "Mp4upload", StreamURL: m[1], Referer: "https://www.mp4upload.com/"}
	}
	return nil
}

func extractStreamtape(ctx context.Context, embedURL, referer string) *models.StreamSource {
	html := config.FetchHTML(ctx, embedURL, 3*time.Second, referer)
	if html == "" {
		return nil
	}
	if m := reSTRobotLink.FindStringSubmatch(html); len(m) >= 4 {
		base := m[1]
		tok := m[2]
		s1, _ := strconv.Atoi(m[3])
		s2 := 0
		if len(m) > 4 && m[4] != "" {
			s2, _ = strconv.Atoi(m[4])
		}
		if s1 >= 0 && s1 <= len(tok) {
			tok = tok[s1:]
		}
		if s2 >= 0 && s2 <= len(tok) {
			tok = tok[s2:]
		}
		full := base + tok
		if strings.HasPrefix(full, "//") {
			full = "https:" + full
		}
		full = reSTDomain.ReplaceAllString(full, "streamtape.com")
		if !strings.Contains(full, "&stream=1") {
			full += "&stream=1"
		}
		return &models.StreamSource{ServerName: "Streamtape", StreamURL: full, Referer: "https://streamtape.com/"}
	}
	return nil
}

func extractYourUpload(ctx context.Context, embedURL, referer string) *models.StreamSource {
	html := config.FetchHTML(ctx, embedURL, 3*time.Second, referer)
	if html == "" {
		return nil
	}
	for _, re := range []*regexp.Regexp{reYUFile, reYUDataURL} {
		if m := re.FindStringSubmatch(html); len(m) > 1 && !strings.Contains(strings.ToLower(m[1]), "novideo.mp4") {
			return &models.StreamSource{ServerName: "YourUpload", StreamURL: m[1], Referer: "https://www.yourupload.com/"}
		}
	}
	return nil
}

func extractVoe(ctx context.Context, embedURL, referer string) *models.StreamSource {
	html := config.FetchHTML(ctx, embedURL, 3*time.Second, referer)
	if html == "" {
		return nil
	}
	if m := reVoeRedirect.FindStringSubmatch(html); len(m) > 1 && m[1] != embedURL {
		if h2 := config.FetchHTML(ctx, m[1], 3*time.Second, embedURL); h2 != "" {
			html = h2
		}
	}
	if m := reVoeHLS.FindStringSubmatch(html); len(m) > 1 {
		return &models.StreamSource{ServerName: "Voex", StreamURL: m[1], Referer: "https://voe.sx/"}
	}
	if m := reVoeMP4.FindStringSubmatch(html); len(m) > 1 {
		return &models.StreamSource{ServerName: "Voex", StreamURL: m[1], Referer: "https://voe.sx/"}
	}
	return nil
}

func extractStreamwish(ctx context.Context, embedURL, referer string) *models.StreamSource {
	html := config.FetchHTML(ctx, embedURL, 3*time.Second, referer)
	if html == "" {
		return nil
	}
	if u := UnpackPackedJS(html); u != "" {
		return &models.StreamSource{ServerName: "Streamwish", StreamURL: u, Referer: embedURL}
	}
	if m := reSWFile.FindStringSubmatch(html); len(m) > 1 {
		return &models.StreamSource{ServerName: "Streamwish", StreamURL: m[1], Referer: embedURL}
	}
	if m := reSWSources.FindStringSubmatch(html); len(m) > 1 {
		return &models.StreamSource{ServerName: "Streamwish", StreamURL: m[1], Referer: embedURL}
	}
	return nil
}

func extractMediafire(ctx context.Context, embedURL, referer string) *models.StreamSource {
	html := config.FetchHTML(ctx, embedURL, 3*time.Second, referer)
	if html == "" {
		return nil
	}
	for _, re := range []*regexp.Regexp{reMFDownload, reMFAria} {
		if m := re.FindStringSubmatch(html); len(m) > 1 {
			return &models.StreamSource{ServerName: "Mediafire", StreamURL: m[1], Referer: "https://www.mediafire.com/"}
		}
	}
	return nil
}

// Resolve converts a single embed URL into a verified playable StreamSource.
func Resolve(ctx context.Context, embedURL, referer string, checkStream bool) *models.StreamSource {
	clean := strings.TrimSpace(embedURL)
	if !IsSafeHTTPURL(clean) {
		return nil
	}
	low := strings.ToLower(clean)

	if reDirectStream.MatchString(low) {
		if !checkStream || VerifyStream(ctx, clean, referer) {
			return &models.StreamSource{ServerName: "direct", StreamURL: clean, Referer: referer}
		}
	}

	var src *models.StreamSource
	switch {
	case strings.Contains(low, "mp4upload.com"):
		src = extractMp4upload(ctx, clean, referer)
	case strings.Contains(low, "streamtape"):
		src = extractStreamtape(ctx, clean, referer)
	case strings.Contains(low, "yourupload.com"):
		src = extractYourUpload(ctx, clean, referer)
	case strings.Contains(low, "voe.sx") || strings.Contains(low, "voe-"):
		src = extractVoe(ctx, clean, referer)
	case strings.Contains(low, "streamwish") || strings.Contains(low, "swdyu") || strings.Contains(low, "sfastwish") ||
		strings.Contains(low, "wishfast") || strings.Contains(low, "wishembed") || strings.Contains(low, "strwish") ||
		strings.Contains(low, "hgcloud") || strings.Contains(low, "luluvid") || strings.Contains(low, "luluvdo") || strings.Contains(low, "luplaylu"):
		src = extractStreamwish(ctx, clean, referer)
	case strings.Contains(low, "mediafire.com"):
		src = extractMediafire(ctx, clean, referer)
	}

	if src != nil && src.StreamURL != "" {
		ref := src.Referer
		if ref == "" {
			ref = referer
		}
		if !checkStream || VerifyStream(ctx, src.StreamURL, ref) {
			return src
		}
		return nil
	}

	for _, gen := range []string{"ok.ru", "filemoon", "vidhide", "doodstream", "uqload", "byse"} {
		if strings.Contains(low, gen) {
			return &models.StreamSource{ServerName: "generic", StreamURL: clean, Referer: referer}
		}
	}
	return nil
}

// ResolveStreamChannel resolves up to maxCandidates concurrently and streams each valid
// StreamSource immediately over the returned channel (direct extractors first, generics deferred
// up to a 4.5s budget so slow hosts never hang playback).
func ResolveStreamChannel(ctx context.Context, embeds []models.EmbedItem, maxCandidates int) <-chan models.StreamSource {
	out := make(chan models.StreamSource, maxCandidates)
	go func() {
		defer close(out)
		if len(embeds) == 0 {
			return
		}
		if maxCandidates <= 0 {
			maxCandidates = 6
		}
		limit := maxCandidates
		if len(embeds) < limit {
			limit = len(embeds)
		}
		batch := embeds[:limit]

		batchCtx, cancel := context.WithTimeout(ctx, 4500*time.Millisecond)
		defer cancel()

		resCh := make(chan *models.StreamSource, limit)
		var wg sync.WaitGroup
		for _, emb := range batch {
			emb := emb
			wg.Add(1)
			go func() {
				defer wg.Done()
				src := Resolve(batchCtx, emb.URL, emb.Referer, true)
				select {
				case resCh <- src:
				case <-batchCtx.Done():
				}
			}()
		}
		go func() {
			wg.Wait()
			close(resCh)
		}()

		yielded := make(map[string]struct{})
		var deferredGenerics []models.StreamSource

	loop:
		for {
			select {
			case <-ctx.Done():
				return
			case <-batchCtx.Done():
				break loop
			case src, ok := <-resCh:
				if !ok {
					break loop
				}
				if src == nil || src.StreamURL == "" {
					continue
				}
				if _, dup := yielded[src.StreamURL]; dup {
					continue
				}
				if src.ServerName == "generic" {
					deferredGenerics = append(deferredGenerics, *src)
					continue
				}
				yielded[src.StreamURL] = struct{}{}
				select {
				case out <- *src:
				case <-ctx.Done():
					return
				}
			}
		}

		for _, gen := range deferredGenerics {
			if _, dup := yielded[gen.StreamURL]; dup {
				continue
			}
			yielded[gen.StreamURL] = struct{}{}
			select {
			case out <- gen:
			case <-ctx.Done():
				return
			}
		}

		// Último respaldo fuera del primer lote
		for _, emb := range embeds[limit:] {
			if ctx.Err() != nil {
				return
			}
			if src := Resolve(ctx, emb.URL, emb.Referer, true); src != nil && src.StreamURL != "" {
				if _, dup := yielded[src.StreamURL]; !dup {
					yielded[src.StreamURL] = struct{}{}
					select {
					case out <- *src:
					case <-ctx.Done():
						return
					}
				}
			}
		}
	}()
	return out
}
