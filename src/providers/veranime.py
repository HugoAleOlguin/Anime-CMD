"""Proveedor Anime Ninja (veranime.ninja) con soporte multiserver darkanimes.com (LAT/ES/SUB)."""
import re
import json
import base64
import urllib.parse
from concurrent.futures import ThreadPoolExecutor
from bs4 import BeautifulSoup
from typing import List, Optional
from src.providers.base import BaseProvider
from src.core.models import AnimeResult, EpisodeItem, AudioType
from src.core.config import ANIME_DIR


def _xor_decode_url(encoded: str, pk: str) -> str:
    """Decodifica URLs protegidas por XOR+Base64 del reproductor Multiserver Pro."""
    if not encoded or not pk:
        return encoded
    try:
        raw = base64.b64decode(encoded)
        pk_bytes = pk.encode("utf-8")
        return bytes(b ^ pk_bytes[i % len(pk_bytes)] for i, b in enumerate(raw)).decode("utf-8", errors="ignore")
    except Exception:
        return encoded


def _veranime_server_score(url: str) -> int:
    u = url.lower()
    if ".m3u8" in u or "/m3u8/" in u or ".mp4" in u:
        return 0
    if "mp4upload" in u:
        return 1
    if "streamtape" in u:
        return 2
    if "yourupload" in u:
        return 3
    if "voe.sx" in u or "voe-" in u:
        return 4
    if any(k in u for k in ("streamwish", "swdyu", "sfastwish", "wishfast", "wishembed", "strwish", "hgcloud")):
        return 5
    if "ok.ru" in u:
        return 6
    if "uqload" in u:
        return 7
    if "filemoon" in u or "byse" in u:
        return 8
    return 15


class VerAnimeProvider(BaseProvider):
    name = "Anime Ninja"
    provider_id = "veranime"
    base_url = "https://veranime.ninja"

    def search(self, query: str, force_sub: bool = False) -> List[AnimeResult]:
        results: List[AnimeResult] = []
        url = f"{self.base_url}/?s=" + urllib.parse.quote(query)
        html = self.fetch_html(url, timeout=4.5)
        if not html:
            return results

        soup = BeautifulSoup(html, "html.parser")
        seen = set()

        # Solo seleccionar resultados principales (evitar widgets/sidebar basura)
        items = soup.select(".result-item article")
        if not items:
            items = soup.select(".search-page article")

        for art in items:
            title_el = art.select_one(".title a, h3 a")
            if not title_el:
                continue

            href = (title_el.get("href") or "").strip()
            if not href or "/episodio/" in href or "/ver/" in href:
                continue
            if href in seen:
                continue
            seen.add(href)

            title = " ".join(title_el.get_text(" ", strip=True).split())
            if not title:
                continue

            desc = art.select_one(".contenido, p")
            desc_text = desc.get_text(" ", strip=True).lower() if desc else ""
            t_lower = title.lower()

            if "latino" in t_lower or "audio latino" in desc_text:
                audio = AudioType.LATINO
            elif "castellano" in t_lower or "castellano" in desc_text:
                audio = AudioType.CASTELLANO
            else:
                # Anime Ninja aloja multiserver (LAT/ES/SUB) dentro de cada episodio
                audio = AudioType.MULTI

            results.append(
                AnimeResult(
                    title=title,
                    url=href,
                    provider_id=self.provider_id,
                    provider_name=self.name,
                    audio_type=audio,
                )
            )
        return results

    def get_episodes(self, anime_url: str) -> List[EpisodeItem]:
        html = self.fetch_html(anime_url, timeout=5.0)
        if not html:
            return []

        soup = BeautifulSoup(html, "html.parser")

        # Soporte para películas / OVAs de un solo capítulo
        if "/pelicula/" in anime_url or not soup.select(".se-c, ul.episodios li, .episodios li"):
            if soup.select("#playeroptionsul li, .playeroptions li, [data-post]"):
                title_el = soup.select_one(".data h1, h1")
                title_txt = title_el.get_text(strip=True) if title_el else "Película Completa"
                return [
                    EpisodeItem(
                        number="1",
                        title=title_txt,
                        url=anime_url,
                        season="Película",
                    )
                ]

        se_blocks = soup.select(".se-c")
        ep_items: List[EpisodeItem] = []
        cache_list: List[str] = []

        def parse_li_list(lis, s_title: str):
            for li in lis:
                a = li.find("a", href=True)
                if not a:
                    continue
                href = a["href"]
                if "/ver/" not in href and "/episodio/" not in href:
                    continue

                num = li.select_one(".numerando")
                num_txt = num.get_text(strip=True) if num else ""
                if re.search(r"-\s*0$", num_txt) or num_txt == "0":
                    continue

                title_el = li.select_one(".episodiotitle a, .episodiotitle")
                title_txt = title_el.get_text(" ", strip=True) if title_el else ""
                title_txt = re.sub(r"[A-Za-z]{3,}\.?\s+\d{1,2},\s+\d{4}$", "", title_txt).strip()

                cache_list.append(href)
                ep_num = str(len(cache_list))
                ep_items.append(
                    EpisodeItem(
                        number=ep_num,
                        title=title_txt or f"Episodio {ep_num}",
                        url=href,
                        season=s_title,
                    )
                )

        if se_blocks:
            for s_idx, s in enumerate(se_blocks, 1):
                num_span = s.select_one(".se-t")
                s_num = num_span.get_text(strip=True) if num_span else str(s_idx)
                s_title = f"Temporada {s_num}"
                ep_items.append(
                    EpisodeItem(
                        number="HEADER",
                        title=s_title,
                        url=anime_url,
                        season=s_title,
                        is_season_header=True,
                    )
                )
                parse_li_list(s.select("ul.episodios li, .episodios li"), s_title)
        else:
            parse_li_list(soup.select("ul.episodios li, .episodios li"), "Temporada 1")

        if cache_list:
            try:
                cache_file = ANIME_DIR / "va_eps.json"
                with open(cache_file, "w", encoding="utf-8") as f:
                    json.dump({"url": anime_url, "episodes": cache_list}, f)
            except Exception:
                pass

        return ep_items

    def _parse_multiserver_html(
        self,
        ms_html: str,
        embed_url: str,
        pref_audio: str
    ) -> List[dict]:
        """Extrae y decodifica servidores del JSON embebido de Multiserver Pro (darkanimes.com)."""
        servers: List[dict] = []
        payload = None

        decoder = json.JSONDecoder()
        for script_body in re.findall(r"<script[^>]*>(.*?)</script>", ms_html, re.DOTALL):
            if '"langs"' not in script_body:
                continue
            stripped = script_body.strip()
            try:
                candidate = json.loads(stripped)
                if isinstance(candidate, dict) and isinstance(candidate.get("langs"), list):
                    payload = candidate
                    break
            except Exception:
                pass
            idx = stripped.find("{")
            while idx != -1:
                try:
                    candidate, _ = decoder.raw_decode(stripped, idx)
                    if isinstance(candidate, dict) and isinstance(candidate.get("langs"), list):
                        payload = candidate
                        break
                except Exception:
                    pass
                idx = stripped.find("{", idx + 1)
            if payload:
                break

        if not payload or not isinstance(payload.get("langs"), list):
            return servers

        pk = payload.get("pk") or ""
        desired_order = (
            ["LAT", "SUB", "ES"] if pref_audio == "latino" else ["SUB", "LAT", "ES"]
        )
        lang_map = {}
        for lang_obj in payload["langs"]:
            code = str(lang_obj.get("code") or "").upper()
            name = str(lang_obj.get("name") or "").lower()
            if not code:
                if "latino" in name:
                    code = "LAT"
                elif "castellano" in name or "español" in name:
                    code = "ES"
                else:
                    code = "SUB"
            lang_map.setdefault(code, []).extend(lang_obj.get("items") or [])

        ordered_codes = [c for c in desired_order if c in lang_map]
        for c in lang_map:
            if c not in ordered_codes:
                ordered_codes.append(c)

        base_referer = "/".join(embed_url.split("/")[:3]) + "/" if "://" in embed_url else f"{self.base_url}/"
        seen = set()

        for code in ordered_codes:
            lang_label = "latino" if code == "LAT" else ("castellano" if code == "ES" else "sub")
            decoded_items: List[tuple] = []
            for item in lang_map[code]:
                raw_url = item.get("url") or ""
                if not raw_url:
                    continue
                dec = _xor_decode_url(raw_url, pk).strip()
                if not (dec.startswith("http://") or dec.startswith("https://")):
                    continue
                if "mega.nz" in dec.lower():
                    continue
                if dec not in seen:
                    seen.add(dec)
                    decoded_items.append((item.get("name") or "veranime", dec))

            decoded_items.sort(key=lambda pair: _veranime_server_score(pair[1]))
            for srv_name, dec_url in decoded_items:
                servers.append(
                    {
                        "server": str(srv_name),
                        "url": dec_url,
                        "referer": base_referer,
                        "lang": lang_label,
                    }
                )

        return servers

    def get_embed_urls(
        self,
        episode_url: str,
        pref_audio: str = "latino",
        episode_num: Optional[int] = None
    ) -> List[dict]:
        target_ep = episode_url
        if "/ver/" not in target_ep and "/episodio/" not in target_ep and "/pelicula/" not in target_ep:
            cache_file = ANIME_DIR / "va_eps.json"
            if cache_file.exists() and episode_num:
                try:
                    with open(cache_file, "r", encoding="utf-8") as f:
                        c_data = json.load(f)
                    if c_data.get("url") == episode_url:
                        idx = int(episode_num) - 1
                        if 0 <= idx < len(c_data.get("episodes", [])):
                            target_ep = c_data["episodes"][idx]
                except Exception:
                    pass
            if "/ver/" not in target_ep and "/episodio/" not in target_ep:
                eps = self.get_episodes(episode_url)
                real_eps = [e for e in eps if not e.is_season_header]
                if episode_num and 1 <= episode_num <= len(real_eps):
                    target_ep = real_eps[episode_num - 1].url
                elif real_eps:
                    target_ep = real_eps[0].url

        html = self.fetch_html(target_ep, timeout=5.0)
        if not html:
            return []

        soup = BeautifulSoup(html, "html.parser")
        tabs = []
        for li in soup.select("#playeroptionsul li, .playeroptions li, [data-post]"):
            p = li.get("data-post")
            n = li.get("data-nume")
            t = li.get("data-type", "tv")
            if p and n:
                tabs.append((p, n, t))

        if not tabs:
            p_matches = re.findall(r'data-post=["\'](\d+)["\']', html)
            n_matches = re.findall(r'data-nume=["\'](\d+)["\']', html)
            for p, n in zip(p_matches, n_matches):
                tabs.append((p, n, "tv"))

        embed_urls: List[str] = []
        base_host = "/".join(target_ep.split("/")[:3]) if "://" in target_ep else self.base_url

        if tabs:
            def fetch_tab(item):
                t_post, t_nume, t_type = item
                ajax_url = f"{base_host}/wp-admin/admin-ajax.php"
                res = self.post_form(
                    ajax_url,
                    {"action": "doo_player_ajax", "post": t_post, "nume": t_nume, "type": t_type},
                    timeout=4.5,
                    referer=target_ep,
                )
                if res:
                    try:
                        return json.loads(res).get("embed_url")
                    except Exception:
                        pass
                return None

            with ThreadPoolExecutor(max_workers=min(3, len(tabs))) as executor:
                for emb in executor.map(fetch_tab, tabs[:3]):
                    if emb and emb not in embed_urls:
                        embed_urls.append(emb)

        servers: List[dict] = []
        for emb in embed_urls:
            if not isinstance(emb, str) or not emb.startswith(("http://", "https://")):
                continue
            ms_html = self.fetch_html(emb, timeout=5.0, referer=target_ep)
            if ms_html and '"langs"' in ms_html:
                parsed = self._parse_multiserver_html(ms_html, emb, pref_audio=pref_audio)
                servers.extend(parsed)
            else:
                servers.append(
                    {
                        "server": "direct",
                        "url": emb,
                        "referer": target_ep,
                        "lang": "sub",
                    }
                )

        return servers
