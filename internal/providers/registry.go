package providers

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/HugoAleOlguin/Anime-CMD/internal/models"
)

type Provider interface {
	ID() string
	Name() string
	Search(ctx context.Context, query string, forceSub bool) []models.AnimeResult
	GetEpisodes(ctx context.Context, animeURL string) []models.EpisodeItem
	GetEmbedURLs(ctx context.Context, episodeURL, prefAudio string, episodeNum int) []models.EmbedItem
}

var (
	reNonAlnum   = regexp.MustCompile(`[^a-z0-9]+`)
	queryAliases = map[string]string{
		"rezero":          "Re:Zero",
		"re zero":         "Re:Zero",
		"re-zero":         "Re:Zero",
		"steinsgate":      "Steins;Gate",
		"steins gate":     "Steins;Gate",
		"hxh":             "Hunter x Hunter",
		"hunterxhunter":   "Hunter x Hunter",
		"hunter hunter":   "Hunter x Hunter",
		"spyxfamily":      "Spy x Family",
		"spy family":      "Spy x Family",
		"jjk":             "Jujutsu Kaisen",
		"dbz":             "Dragon Ball Z",
		"dbs":             "Dragon Ball Super",
		"dragonball":      "Dragon Ball",
		"onepiece":        "One Piece",
		"aot":             "Shingeki no Kyojin",
		"snk":             "Shingeki no Kyojin",
		"attack on titan": "Shingeki no Kyojin",
		"kny":             "Kimetsu no Yaiba",
		"demon slayer":    "Kimetsu no Yaiba",
		"demonslayer":     "Kimetsu no Yaiba",
		"csm":             "Chainsaw Man",
		"chainsawman":     "Chainsaw Man",
		"opm":             "One Punch Man",
		"onepunchman":     "One Punch Man",
		"sao":             "Sword Art Online",
		"fmab":            "Fullmetal Alchemist",
		"fma":             "Fullmetal Alchemist",
		"mha":             "Boku no Hero",
		"bnha":            "Boku no Hero",
		"my hero academia": "Boku no Hero",
		"deathnote":       "Death Note",
		"blackclover":     "Black Clover",
		"fairytail":       "Fairy Tail",
		"tokyoghoul":      "Tokyo Ghoul",
		"sololeveling":    "Solo Leveling",
		"bluelock":        "Blue Lock",
		"dandadan":        "Dan Da Dan",
		"konosuba":        "KonoSuba",
		"mushoku":         "Mushoku Tensei",
		"tokyorevengers":  "Tokyo Revengers",
		"tokyo rev":       "Tokyo Revengers",
		"vinlandsaga":     "Vinland Saga",
		"mobpsycho":       "Mob Psycho",
		"drstone":         "Dr. Stone",
		"dr stone":        "Dr. Stone",
	}
)

func NormalizeQuery(query string) string {
	cleaned := strings.Join(strings.Fields(strings.TrimSpace(query)), " ")
	if cleaned == "" {
		return ""
	}
	key := strings.ToLower(cleaned)
	if v, ok := queryAliases[key]; ok {
		return v
	}
	compact := reNonAlnum.ReplaceAllString(key, "")
	if v, ok := queryAliases[compact]; ok {
		return v
	}
	return cleaned
}

type Registry struct {
	providers      map[string]Provider
	aliases        map[string]string
	SecretProvider Provider
}

func NewRegistry() *Registry {
	return &Registry{
		providers: map[string]Provider{
			"latanime": NewLatanimeProvider(),
			"veranime": NewVerAnimeProvider(),
			"tioanime": NewTioAnimeProvider(),
		},
		aliases: map[string]string{
			"animeonline": "veranime",
		},
		SecretProvider: NewSecretProvider(),
	}
}

func (r *Registry) Get(id string) Provider {
	if id == "secret" {
		return r.SecretProvider
	}
	if realID, ok := r.aliases[id]; ok {
		id = realID
	}
	return r.providers[id]
}

func (r *Registry) SearchAll(ctx context.Context, query string, forceSub, secretMode bool, timeout time.Duration) []models.AnimeResult {
	if timeout <= 0 {
		timeout = 4 * time.Second
	}
	if secretMode {
		sCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return r.SecretProvider.Search(sCtx, query, forceSub)
	}

	effective := NormalizeQuery(query)
	var (
		mu      sync.Mutex
		seen    = make(map[string]struct{})
		results []models.AnimeResult
	)

	runBatch := func(qStr string, budget time.Duration) {
		bCtx, cancel := context.WithTimeout(ctx, budget)
		defer cancel()
		var wg sync.WaitGroup
		for _, prov := range r.providers {
			prov := prov
			wg.Add(1)
			go func() {
				defer wg.Done()
				items := prov.Search(bCtx, qStr, forceSub)
				if len(items) == 0 {
					return
				}
				mu.Lock()
				for _, it := range items {
					key := strings.ToLower(strings.TrimRight(it.URL, "/"))
					if _, dup := seen[key]; !dup {
						seen[key] = struct{}{}
						results = append(results, it)
					}
				}
				mu.Unlock()
			}()
		}
		done := make(chan struct{})
		go func() {
			wg.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-bCtx.Done():
		}
	}

	runBatch(effective, timeout)

	hasLat := false
	for _, it := range results {
		if it.AudioType == models.AudioLatino || it.AudioType == models.AudioMulti {
			hasLat = true
			break
		}
	}
	if !hasLat && !strings.EqualFold(effective, strings.TrimSpace(query)) {
		runBatch(strings.TrimSpace(query), 2500*time.Millisecond)
	}

	qLow := strings.ToLower(strings.TrimSpace(effective))
	qComp := reNonAlnum.ReplaceAllString(qLow, "")

	audioRank := func(a models.AudioType) int {
		if forceSub {
			switch a {
			case models.AudioSub:
				return 0
			case models.AudioMulti:
				return 1
			case models.AudioLatino:
				return 2
			default:
				return 3
			}
		}
		switch a {
		case models.AudioLatino:
			return 0
		case models.AudioMulti:
			return 1
		case models.AudioCastellano:
			return 2
		default:
			return 3
		}
	}

	provRank := func(id string) int {
		switch id {
		case "latanime":
			return 0
		case "veranime":
			return 1
		case "tioanime":
			return 2
		default:
			return 5
		}
	}

	isMovie := func(it models.AnimeResult) int {
		tl := strings.ToLower(it.Title)
		ul := strings.ToLower(it.URL)
		if strings.Contains(ul, "/pelicula/") || strings.Contains(tl, "movie") ||
			strings.Contains(tl, "pelicula") || strings.Contains(tl, "película") || strings.Contains(tl, " ova") {
			return 1
		}
		return 0
	}

	matchRank := func(title string) int {
		if qLow == "" {
			return 0
		}
		tl := strings.ToLower(title)
		tc := reNonAlnum.ReplaceAllString(tl, "")
		if tl == qLow || tl == qLow+" latino" || tc == qComp {
			return 0
		}
		if strings.HasPrefix(tl, qLow) || (qComp != "" && strings.HasPrefix(tc, qComp)) {
			return 1
		}
		if strings.Contains(tl, qLow) || (qComp != "" && strings.Contains(tc, qComp)) {
			return 2
		}
		return 3
	}

	sort.SliceStable(results, func(i, j int) bool {
		a, b := results[i], results[j]
		if ra, rb := audioRank(a.AudioType), audioRank(b.AudioType); ra != rb {
			return ra < rb
		}
		if ma, mb := isMovie(a), isMovie(b); ma != mb {
			return ma < mb
		}
		if fa, fb := matchRank(a.Title), matchRank(b.Title); fa != fb {
			return fa < fb
		}
		if pa, pb := provRank(a.ProviderID), provRank(b.ProviderID); pa != pb {
			return pa < pb
		}
		return len(a.Title) < len(b.Title)
	})

	return results
}
