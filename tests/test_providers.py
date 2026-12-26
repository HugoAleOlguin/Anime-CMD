"""Pruebas unitarias para proveedores, registro de búsqueda y ordenamiento Latino-first."""
import time
import base64
import json
import unittest
from unittest.mock import patch, MagicMock
from src.core.models import AudioType, AnimeResult
from src.providers.registry import ProviderRegistry
from src.providers.latanime import LatanimeProvider
from src.providers.veranime import VerAnimeProvider
from src.providers.tioanime import TioAnimeProvider


class TestProviders(unittest.TestCase):
    def test_provider_registry_init(self):
        reg = ProviderRegistry()
        self.assertIsNotNone(reg.get("latanime"))
        self.assertIsNotNone(reg.get("veranime"))
        self.assertIsNotNone(reg.get("tioanime"))
        # Alias retrocompatible para historiales antiguos en SQLite
        self.assertIsNotNone(reg.get("animeonline"))
        self.assertIsNone(reg.get("inexistente"))

    def test_audio_type_detection(self):
        self.assertEqual(AudioType.from_text("Dragon Ball Z Audio Latino"), AudioType.LATINO)
        self.assertEqual(AudioType.from_text("Naruto Castellano"), AudioType.CASTELLANO)
        self.assertEqual(AudioType.from_text("One Piece Subtitulado"), AudioType.SUBTITULADO)

    def test_anime_result_format(self):
        item = AnimeResult(
            title="Naruto",
            url="https://latanime.org/anime/naruto-latino",
            provider_id="latanime",
            provider_name="Latanime",
            audio_type=AudioType.LATINO,
        )
        line = item.format_menu_line()
        self.assertIn("[LAT]", line)
        self.assertIn("Latanime", line)
        self.assertIn("https://latanime.org/anime/naruto-latino", line)

    def test_latanime_search_and_audio_classification(self):
        sample_html = """
        <div class="row">
          <a href="https://latanime.org/anime/naruto-latino">
            <div class="seriedetails"><h3>Naruto Latino</h3><span>Latino</span><span>2002</span></div>
          </a>
          <a href="https://latanime.org/anime/naruto-castellano">
            <div class="seriedetails"><h3>Naruto Castellano</h3><span>Castellano</span><span>2002</span></div>
          </a>
          <a href="https://latanime.org/anime/naruto">
            <div class="seriedetails"><h3>Naruto</h3><span>Anime</span><span>2002</span></div>
          </a>
          <a href="https://latanime.org/anime/naruto-latino">
            <div class="seriedetails"><h3>Naruto Latino</h3></div>
          </a>
        </div>
        """
        prov = LatanimeProvider()
        with patch.object(prov, "fetch_html", return_value=sample_html):
            res = prov.search("naruto")

        self.assertEqual(len(res), 3)
        by_url = {r.url: r for r in res}
        self.assertEqual(by_url["https://latanime.org/anime/naruto-latino"].audio_type, AudioType.LATINO)
        self.assertEqual(by_url["https://latanime.org/anime/naruto-latino"].title, "Naruto Latino")
        self.assertEqual(by_url["https://latanime.org/anime/naruto-castellano"].audio_type, AudioType.CASTELLANO)
        self.assertEqual(by_url["https://latanime.org/anime/naruto"].audio_type, AudioType.SUBTITULADO)

    def test_latanime_episodes_and_embeds(self):
        anime_html = """
        <div>
          <a href="https://latanime.org/ver/naruto-latino-episodio-2">Episodio 2</a>
          <a href="https://latanime.org/ver/naruto-latino-episodio-1">Episodio 1</a>
          <a href="https://latanime.org/ver/naruto-latino-episodio-1">Duplicado</a>
        </div>
        """
        b64_mega = base64.b64encode(b"https://mega.nz/embed/abc").decode()
        b64_mp4 = base64.b64encode(b"https://www.mp4upload.com/embed-123.html").decode()
        b64_ok = base64.b64encode(b"https://ok.ru/videoembed/999").decode()
        ep_html = f"""
        <a data-player="{b64_mega}">Mega</a>
        <a data-player="{b64_ok}">OK</a>
        <a data-player="{b64_mp4}">Mp4upload</a>
        """
        prov = LatanimeProvider()
        with patch.object(prov, "fetch_html", return_value=anime_html):
            eps = prov.get_episodes("https://latanime.org/anime/naruto-latino")
        self.assertEqual([e.number for e in eps], ["1", "2"])

        with patch.object(prov, "fetch_html", return_value=ep_html):
            embeds = prov.get_embed_urls("https://latanime.org/ver/naruto-latino-episodio-1", pref_audio="latino")
        urls = [e["url"] for e in embeds]
        # Mega debe quedar descartado y mp4upload priorizado sobre ok.ru
        self.assertNotIn("https://mega.nz/embed/abc", urls)
        self.assertEqual(urls[0], "https://www.mp4upload.com/embed-123.html")
        self.assertIn("https://ok.ru/videoembed/999", urls)

    def test_veranime_search_ignores_sidebar_and_decodes_darkanimes_xor(self):
        search_html = """
        <div class="search-page">
          <div class="result-item">
            <article>
              <div class="title"><a href="https://veranime.ninja/anime/naruto/">Naruto</a></div>
              <div class="contenido"><p>Un ninja en Konoha.</p></div>
            </article>
          </div>
        </div>
        <aside class="sidebar">
          <article>
            <div class="title"><a href="https://veranime.ninja/anime/ruido-sidebar/">Ruido Sidebar</a></div>
          </article>
        </aside>
        """
        prov = VerAnimeProvider()
        with patch.object(prov, "fetch_html", return_value=search_html):
            res = prov.search("naruto")
        self.assertEqual(len(res), 1)
        self.assertEqual(res[0].title, "Naruto")
        self.assertEqual(res[0].audio_type, AudioType.MULTI)

        # Verificar decodificación XOR de darkanimes
        pk = "5c76f0f64d8e"
        def xor_encode(text: str) -> str:
            raw = bytes(ord(c) ^ ord(pk[i % len(pk)]) for i, c in enumerate(text))
            return base64.b64encode(raw).decode()

        payload = {
            "ok": True,
            "pk": pk,
            "langs": [
                {
                    "code": "SUB",
                    "name": "Subtitulado",
                    "items": [{"name": "Mp4Upload", "url": xor_encode("https://www.mp4upload.com/embed-sub.html")}],
                },
                {
                    "code": "LAT",
                    "name": "Latino",
                    "items": [
                        {"name": "OK.ru", "url": xor_encode("https://ok.ru/videoembed/111")},
                        {"name": "Mp4Upload", "url": xor_encode("https://www.mp4upload.com/embed-lat.html")},
                    ],
                },
            ],
        }
        ep_html = '<li id="player-option-1" data-post="42522" data-nume="1" data-type="tv">MULTISERVER</li>'
        ajax_json = json.dumps({"embed_url": "https://darkanimes.com/naruto-1/"})
        dark_html = f'<script type="application/json">{json.dumps(payload)}</script>'

        with patch.object(prov, "fetch_html", side_effect=[ep_html, dark_html]), \
             patch.object(prov, "post_form", return_value=ajax_json):
            embeds_lat = prov.get_embed_urls("https://veranime.ninja/ver/naruto-episodio-1/", pref_audio="latino")

        self.assertGreaterEqual(len(embeds_lat), 2)
        # Latino debe ir antes que SUB y Mp4Upload antes que OK.ru
        self.assertEqual(embeds_lat[0]["url"], "https://www.mp4upload.com/embed-lat.html")
        self.assertEqual(embeds_lat[0]["lang"], "latino")
        self.assertEqual(embeds_lat[1]["url"], "https://ok.ru/videoembed/111")
        self.assertEqual(embeds_lat[-1]["lang"], "sub")

    def test_tioanime_single_request_search(self):
        html = """
        <li class="anime">
          <a href="/anime/naruto"><h3 class="title">Naruto</h3></a>
        </li>
        """
        prov = TioAnimeProvider()
        with patch.object(prov, "fetch_html", return_value=html) as mock_fetch:
            res = prov.search("naruto")
        # Debe hacer 1 sola petición HTTP (sin el segundo request lento "+ latino")
        self.assertEqual(mock_fetch.call_count, 1)
        self.assertEqual(len(res), 1)
        self.assertEqual(res[0].audio_type, AudioType.SUBTITULADO)

    def test_registry_sorts_latino_first_and_respects_timeout(self):
        reg = ProviderRegistry()
        fast_lat = MagicMock()
        fast_lat.search.return_value = [
            AnimeResult("Naruto Pelicula Latino", "https://latanime.org/anime/naruto-pelicula-latino", "latanime", "Latanime", AudioType.LATINO),
            AnimeResult("Naruto Latino", "https://latanime.org/anime/naruto-latino", "latanime", "Latanime", AudioType.LATINO),
        ]
        fast_sub = MagicMock()
        fast_sub.search.return_value = [
            AnimeResult("Naruto", "https://tioanime.com/anime/naruto", "tioanime", "TioAnime", AudioType.SUBTITULADO),
        ]
        slow_prov = MagicMock()
        def slow_search(*args, **kwargs):
            time.sleep(2.0)
            return [AnimeResult("Slow", "https://slow/1", "veranime", "Anime Ninja", AudioType.MULTI)]
        slow_prov.search.side_effect = slow_search

        reg._providers = {"latanime": fast_lat, "tioanime": fast_sub, "veranime": slow_prov}
        t0 = time.perf_counter()
        results = reg.search_all("naruto", timeout=0.35)
        elapsed = time.perf_counter() - t0

        self.assertLess(elapsed, 1.0)
        self.assertEqual(len(results), 3)
        # Serie LAT primero, luego película LAT, luego SUB de respaldo
        self.assertEqual(results[0].title, "Naruto Latino")
        self.assertEqual(results[1].title, "Naruto Pelicula Latino")
        self.assertEqual(results[2].audio_type, AudioType.SUBTITULADO)

    def test_query_normalization_aliases(self):
        from src.providers.registry import normalize_query
        self.assertEqual(normalize_query("rezero"), "Re:Zero")
        self.assertEqual(normalize_query("re zero"), "Re:Zero")
        self.assertEqual(normalize_query("jjk"), "Jujutsu Kaisen")
        self.assertEqual(normalize_query("hxh"), "Hunter x Hunter")
        self.assertEqual(normalize_query("demon slayer"), "Kimetsu no Yaiba")
        self.assertEqual(normalize_query("naruto"), "naruto")


if __name__ == "__main__":
    unittest.main()
