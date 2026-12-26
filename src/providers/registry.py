"""Registro y orquestador multi-proveedor concurrente Latino-first con presupuesto de tiempo."""
import re
from concurrent.futures import ThreadPoolExecutor, wait
from typing import List, Dict, Optional
from src.providers.base import BaseProvider
from src.providers.latanime import LatanimeProvider
from src.providers.veranime import VerAnimeProvider
from src.providers.tioanime import TioAnimeProvider
from src.providers.secret import SecretProvider
from src.core.models import AnimeResult, AudioType


# Alias y normalizaciones frecuentes para búsquedas sin puntuación o abreviaturas
_QUERY_ALIASES: Dict[str, str] = {
    "rezero": "Re:Zero",
    "re zero": "Re:Zero",
    "re-zero": "Re:Zero",
    "steinsgate": "Steins;Gate",
    "steins gate": "Steins;Gate",
    "hxh": "Hunter x Hunter",
    "hunterxhunter": "Hunter x Hunter",
    "hunter hunter": "Hunter x Hunter",
    "spyxfamily": "Spy x Family",
    "spy family": "Spy x Family",
    "jjk": "Jujutsu Kaisen",
    "dbz": "Dragon Ball Z",
    "dbs": "Dragon Ball Super",
    "dragonball": "Dragon Ball",
    "onepiece": "One Piece",
    "aot": "Shingeki no Kyojin",
    "snk": "Shingeki no Kyojin",
    "attack on titan": "Shingeki no Kyojin",
    "kny": "Kimetsu no Yaiba",
    "demon slayer": "Kimetsu no Yaiba",
    "demonslayer": "Kimetsu no Yaiba",
    "csm": "Chainsaw Man",
    "chainsawman": "Chainsaw Man",
    "opm": "One Punch Man",
    "onepunchman": "One Punch Man",
    "sao": "Sword Art Online",
    "fmab": "Fullmetal Alchemist",
    "fma": "Fullmetal Alchemist",
    "mha": "Boku no Hero",
    "bnha": "Boku no Hero",
    "my hero academia": "Boku no Hero",
    "deathnote": "Death Note",
    "blackclover": "Black Clover",
    "fairytail": "Fairy Tail",
    "tokyoghoul": "Tokyo Ghoul",
    "sololeveling": "Solo Leveling",
    "bluelock": "Blue Lock",
    "dandadan": "Dan Da Dan",
    "konosuba": "KonoSuba",
    "mushoku": "Mushoku Tensei",
    "tokyorevengers": "Tokyo Revengers",
    "tokyo rev": "Tokyo Revengers",
    "vinlandsaga": "Vinland Saga",
    "mobpsycho": "Mob Psycho",
    "drstone": "Dr. Stone",
    "dr stone": "Dr. Stone",
}


def normalize_query(query: str) -> str:
    """Normaliza abreviaturas o títulos escritos sin puntuación (ej: 'rezero' -> 'Re:Zero')."""
    cleaned = " ".join((query or "").strip().split())
    if not cleaned:
        return ""
    key = cleaned.lower()
    if key in _QUERY_ALIASES:
        return _QUERY_ALIASES[key]
    # Quitar espacios/símbolos para detectar variantes pegadas (ej. 're_zero')
    compact = re.sub(r"[^a-z0-9]+", "", key)
    if compact in _QUERY_ALIASES:
        return _QUERY_ALIASES[compact]
    return cleaned


class ProviderRegistry:
    def __init__(self):
        self._providers: Dict[str, BaseProvider] = {
            "latanime": LatanimeProvider(),
            "veranime": VerAnimeProvider(),
            "tioanime": TioAnimeProvider(),
        }
        self._aliases: Dict[str, str] = {
            "animeonline": "veranime",
        }
        self.secret_provider: BaseProvider = SecretProvider()

    def get(self, provider_id: str) -> Optional[BaseProvider]:
        if provider_id == "secret":
            return self.secret_provider
        resolved_id = self._aliases.get(provider_id, provider_id)
        return self._providers.get(resolved_id)

    def list_providers(self) -> List[BaseProvider]:
        """Devuelve los proveedores públicos activos (sin exponer el secreto)."""
        return list(self._providers.values())

    def search_all(
        self,
        query: str,
        force_sub: bool = False,
        max_workers: int = 4,
        secret_mode: bool = False,
        timeout: float = 4.0,
    ) -> List[AnimeResult]:
        """Ejecuta la búsqueda en paralelo con tope estricto de tiempo y prioridad Latino-first."""
        if secret_mode:
            try:
                return self.secret_provider.search(query, force_sub=force_sub)
            except Exception:
                return []

        if not self._providers:
            return []

        effective_query = normalize_query(query)
        all_results: List[AnimeResult] = []
        seen_urls = set()

        def _run_batch(q_str: str, budget: float):
            executor = ThreadPoolExecutor(max_workers=min(max_workers, len(self._providers)))
            try:
                future_to_provider = {
                    executor.submit(prov.search, q_str, force_sub): p_id
                    for p_id, prov in self._providers.items()
                }
                done, _not_done = wait(future_to_provider.keys(), timeout=budget)
                for future in done:
                    try:
                        res = future.result()
                        if res:
                            for item in res:
                                norm_url = item.url.rstrip("/").lower()
                                if norm_url not in seen_urls:
                                    seen_urls.add(norm_url)
                                    all_results.append(item)
                    except Exception:
                        pass
            finally:
                executor.shutdown(wait=False, cancel_futures=True)

        _run_batch(effective_query, timeout)

        # Fallback inteligente: si se normalizó un alias (ej. 'dandadan' -> 'Dan Da Dan') y hubo pocos resultados LAT,
        # o si la búsqueda sin espacios no devolvió ningún LAT, probar la consulta original en paralelo
        has_lat = any(r.audio_type in (AudioType.LATINO, AudioType.MULTI) for r in all_results)
        if not has_lat and effective_query.lower() != query.strip().lower():
            _run_batch(query.strip(), min(timeout, 2.5))

        q_lower = effective_query.strip().lower()
        q_compact = re.sub(r"[^a-z0-9]+", "", q_lower)

        def sort_priority(item: AnimeResult):
            if force_sub:
                audio_map = {
                    AudioType.SUBTITULADO: 0,
                    AudioType.MULTI: 1,
                    AudioType.LATINO: 2,
                    AudioType.CASTELLANO: 3,
                }
            else:
                audio_map = {
                    AudioType.LATINO: 0,
                    AudioType.MULTI: 1,
                    AudioType.CASTELLANO: 2,
                    AudioType.SUBTITULADO: 3,
                }
            audio_prio = audio_map.get(item.audio_type, 3)

            t_lower = item.title.lower()
            is_movie = (
                1
                if (
                    "/pelicula/" in item.url.lower()
                    or "movie" in t_lower
                    or "pelicula" in t_lower
                    or "película" in t_lower
                    or " ova" in t_lower
                )
                else 0
            )

            # Priorizar coincidencias exactas o que comienzan con la búsqueda
            t_compact = re.sub(r"[^a-z0-9]+", "", t_lower)
            if q_lower:
                if t_lower == q_lower or t_lower == f"{q_lower} latino" or t_compact == q_compact:
                    match_prio = 0
                elif t_lower.startswith(q_lower) or (q_compact and t_compact.startswith(q_compact)):
                    match_prio = 1
                elif q_lower in t_lower or (q_compact and q_compact in t_compact):
                    match_prio = 2
                else:
                    match_prio = 3
            else:
                match_prio = 0

            prov_map = {"latanime": 0, "veranime": 1, "tioanime": 2}
            prov_prio = prov_map.get(item.provider_id, 5)
            return (audio_prio, is_movie, match_prio, prov_prio, len(item.title))

        all_results.sort(key=sort_priority)
        return all_results
