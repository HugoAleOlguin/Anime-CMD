package providers

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/HugoAleOlguin/Anime-CMD/internal/models"
)

func TestNormalizeQueryAliases(t *testing.T) {
	cases := map[string]string{
		"rezero":       "Re:Zero",
		"re zero":      "Re:Zero",
		"jjk":          "Jujutsu Kaisen",
		"hxh":          "Hunter x Hunter",
		"demon slayer": "Kimetsu no Yaiba",
		"aot":          "Shingeki no Kyojin",
		"naruto":       "naruto",
	}
	for in, want := range cases {
		if got := NormalizeQuery(in); got != want {
			t.Errorf("NormalizeQuery(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLatanimeParsers(t *testing.T) {
	p := NewLatanimeProvider()
	searchHTML := `
	<div>
	  <a href="https://latanime.org/anime/naruto-latino"><h3>Naruto Latino</h3><span>Latino</span></a>
	  <a href="https://latanime.org/anime/naruto-castellano"><h3>Naruto Castellano</h3></a>
	  <a href="https://latanime.org/anime/naruto"><h3>Naruto</h3></a>
	</div>`
	res := p.ParseSearchHTML(searchHTML)
	if len(res) != 3 {
		t.Fatalf("expected 3 results, got %d", len(res))
	}
	if res[0].AudioType != models.AudioLatino || res[1].AudioType != models.AudioCastellano || res[2].AudioType != models.AudioSub {
		t.Fatalf("unexpected audio types: %+v", res)
	}

	epHTML := `<a href="https://latanime.org/ver/naruto-latino-episodio-2">2</a><a href="https://latanime.org/ver/naruto-latino-episodio-1">1</a>`
	eps := p.ParseEpisodesHTML(epHTML)
	if len(eps) != 2 || eps[0].Number != "1" || eps[1].Number != "2" {
		t.Fatalf("unexpected episodes: %+v", eps)
	}

	bMega := base64.StdEncoding.EncodeToString([]byte("https://mega.nz/embed/abc"))
	bOk := base64.StdEncoding.EncodeToString([]byte("https://ok.ru/videoembed/123"))
	bMp4 := base64.StdEncoding.EncodeToString([]byte("https://www.mp4upload.com/embed-xyz.html"))
	embeds := p.ParseEmbedsHTML(`<a data-player="`+bMega+`"></a><a data-player="`+bOk+`"></a><a data-player="`+bMp4+`"></a>`, "https://latanime.org/ver/1", "latino")
	if len(embeds) != 2 || embeds[0].URL != "https://www.mp4upload.com/embed-xyz.html" {
		t.Fatalf("expected mp4upload first without mega, got %+v", embeds)
	}
}

func TestVerAnimeSidebarFilterAndXORDecode(t *testing.T) {
	p := NewVerAnimeProvider()
	searchHTML := `
	<div class="result-item"><article><div class="title"><a href="https://veranime.ninja/anime/naruto/">Naruto</a></div></article></div>
	<aside><article><div class="title"><a href="https://veranime.ninja/anime/ruido/">Ruido</a></div></article></aside>`
	res := p.ParseSearchHTML(searchHTML)
	if len(res) != 1 || res[0].Title != "Naruto" || res[0].AudioType != models.AudioMulti {
		t.Fatalf("unexpected veranime results: %+v", res)
	}

	pk := "5c76f0f64d8e"
	xorEnc := func(s string) string {
		b := make([]byte, len(s))
		for i := range s {
			b[i] = s[i] ^ pk[i%len(pk)]
		}
		return base64.StdEncoding.EncodeToString(b)
	}
	payload := map[string]any{
		"ok": true,
		"pk": pk,
		"langs": []any{
			map[string]any{"code": "SUB", "items": []any{map[string]any{"name": "Mp4", "url": xorEnc("https://www.mp4upload.com/embed-sub.html")}}},
			map[string]any{"code": "LAT", "items": []any{
				map[string]any{"name": "OK", "url": xorEnc("https://ok.ru/videoembed/999")},
				map[string]any{"name": "Mp4", "url": xorEnc("https://www.mp4upload.com/embed-lat.html")},
			}},
		},
	}
	js, _ := json.Marshal(payload)
	embeds := p.ParseMultiserverHTML(`<script type="application/json">`+string(js)+`</script>`, "https://darkanimes.com/naruto-1/", "latino")
	if len(embeds) != 3 || embeds[0].URL != "https://www.mp4upload.com/embed-lat.html" || embeds[0].Lang != "latino" {
		t.Fatalf("unexpected decoded embeds: %+v", embeds)
	}
}
