"""Proveedor Latanime (latanime.org) — catálogo rápido y prioritario en Audio Latino."""
import re
import base64
import urllib.parse
from bs4 import BeautifulSoup
from typing import List, Optional
from src.providers.base import BaseProvider
from src.core.models import AnimeResult, EpisodeItem, AudioType


def _server_score(url: str) -> int:
    """Ordena los servidores priorizando extractores directos rápidos sobre genéricos."""
    u = url.lower()
    if "mp4upload" in u:
        return 0
    if "streamtape" in u:
        return 1
    if "yourupload" in u:
        return 2
    if "voe.sx" in u or "voe-" in u:
        return 3
    if any(k in u for k in ("streamwish", "swdyu", "sfastwish", "wishfast", "wishembed", "strwish", "hgcloud")):
        return 4
    if "mediafire" in u:
        return 5
    if "ok.ru" in u:
        return 6
    if "uqload" in u:
        return 7
    if "filemoon" in u or "byse" in u:
        return 8
    return 15


class LatanimeProvider(BaseProvider):
    name = "Latanime"
    provider_id = "latanime"
    base_url = "https://latanime.org"

    def search(self, query: str, force_sub: bool = False) -> List[AnimeResult]:
        results: List[AnimeResult] = []
        url = f"{self.base_url}/buscar?q=" + urllib.parse.quote(query)
        html = self.fetch_html(url, timeout=4.5)
        if not html:
            return results

        soup = BeautifulSoup(html, "html.parser")
        seen = set()

        for a in soup.select("a[href*='/anime/']"):
            href = (a.get("href") or "").strip()
            if not href:
                continue
            if not href.startswith("http"):
                href = urllib.parse.urljoin(self.base_url, href)
            if href in seen:
                continue
            seen.add(href)

            title_el = a.find(["h3", "h2", "h4", "h5"])
            if title_el and title_el.get_text(strip=True):
                title = " ".join(title_el.get_text(" ", strip=True).split())
            else:
                img = a.find("img", alt=True)
                if img and img.get("alt"):
                    title = " ".join(img["alt"].split())
                else:
                    title = " ".join(a.get_text(" ", strip=True).split())
                    title = re.sub(r"\s+\b(19\d\d|20\d\d)\b.*$", "", title).strip()

            if not title:
                continue

            card_text = " ".join(a.get_text(" ", strip=True).split()).lower()
            href_lower = href.lower()
            t_lower = title.lower()

            is_lat = (
                "latino" in t_lower
                or "-latino" in href_lower
                or "audio-latino" in href_lower
                or "latino" in card_text
            )
            is_cast = (
                not is_lat
                and (
                    "castellano" in t_lower
                    or "-castellano" in href_lower
                    or "castellano" in card_text
                )
            )
            audio = (
                AudioType.LATINO
                if is_lat
                else (AudioType.CASTELLANO if is_cast else AudioType.SUBTITULADO)
            )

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
        ep_map = {}

        for a in soup.select("a[href*='/ver/']"):
            href = (a.get("href") or "").strip()
            if not href:
                continue
            if not href.startswith("http"):
                href = urllib.parse.urljoin(self.base_url, href)

            m_num = re.search(r"episodio-(\d+(?:\.\d+)?)", href, re.I)
            if not m_num:
                m_num = re.search(r"-(\d+)/?$", href)
            if not m_num:
                continue

            ep_str = m_num.group(1)
            try:
                sort_key = float(ep_str)
            except ValueError:
                continue

            if sort_key not in ep_map:
                ep_map[sort_key] = EpisodeItem(
                    number=ep_str,
                    title=f"Episodio {ep_str}",
                    url=href,
                )

        if not ep_map:
            return []

        return [ep_map[k] for k in sorted(ep_map.keys())]

    def get_embed_urls(
        self,
        episode_url: str,
        pref_audio: str = "latino",
        episode_num: Optional[int] = None
    ) -> List[dict]:
        target_ep = episode_url
        if "/ver/" not in target_ep and episode_num:
            slug = episode_url.rstrip("/").split("/")[-1]
            target_ep = f"{self.base_url}/ver/{slug}-episodio-{episode_num}"

        html = self.fetch_html(target_ep, timeout=5.0, referer=f"{self.base_url}/")
        if not html:
            return []

        raw_players = re.findall(r'data-player=["\']([^"\']+)["\']', html)
        decoded_urls: List[str] = []
        seen = set()

        for b64_str in raw_players:
            try:
                dec = base64.b64decode(b64_str).decode("utf-8", errors="ignore").strip()
            except Exception:
                continue
            if not (dec.startswith("http://") or dec.startswith("https://")):
                continue
            if "mega.nz" in dec.lower():
                continue
            if dec not in seen:
                seen.add(dec)
                decoded_urls.append(dec)

        decoded_urls.sort(key=_server_score)
        return [
            {
                "server": "latanime",
                "url": u,
                "referer": target_ep,
                "lang": pref_audio,
            }
            for u in decoded_urls
        ]
