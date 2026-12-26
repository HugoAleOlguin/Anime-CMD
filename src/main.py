"""Punto de entrada principal de Anime-CMD con TUI moderna, carga perezosa, historial y navegación fluida."""
import os
import sys

# Asegurar que la raíz del proyecto esté en sys.path para ejecuciones directas: python src/main.py
current_dir = os.path.dirname(os.path.abspath(__file__))
project_root = os.path.abspath(os.path.join(current_dir, ".."))
if project_root not in sys.path:
    sys.path.insert(0, project_root)

# Configurar codificación UTF-8 universal para evitar errores charmap/cp1252 en Windows
if hasattr(sys.stdout, "reconfigure"):
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
if hasattr(sys.stderr, "reconfigure"):
    sys.stderr.reconfigure(encoding="utf-8", errors="replace")
if hasattr(sys.stdin, "reconfigure"):
    sys.stdin.reconfigure(encoding="utf-8", errors="replace")

# Habilitar soporte de secuencias de color ANSI en la consola de Windows
if sys.platform == "win32":
    os.system("")

import re
import time
import argparse
from typing import Optional, List
from src.core.config import VERSION
from src.core.models import HistoryEntry, EpisodeItem, AudioType
from src.core.db import DatabaseManager
from src.core.player import MPVPlayer
from src.ui.fzf import FZFSelector
from src.ui.theme import CYAN, BOLD, RESET, PURPLE, GRAY, GREEN, ORANGE, RED, WHITE
from src.ui.printer import (
    clear_screen, print_unified_card, print_quick_resume, print_banner,
    print_help, print_version, print_info, print_warn, print_error
)

# Referencias lazy para evitar cargar BeautifulSoup/SSL/proveedores antes de mostrar la UI
ProviderRegistry = None
ExtractorRegistry = None


def _build_provider_registry():
    if ProviderRegistry is not None:
        return ProviderRegistry()
    from src.providers.registry import ProviderRegistry as _ProviderRegistry
    return _ProviderRegistry()


def _build_extractor_registry():
    if ExtractorRegistry is not None:
        return ExtractorRegistry()
    from src.extractors.registry import ExtractorRegistry as _ExtractorRegistry
    return _ExtractorRegistry()


def _format_results_summary(results, elapsed_sec: float) -> str:
    n_lat = sum(1 for r in results if r.audio_type == AudioType.LATINO)
    n_multi = sum(1 for r in results if r.audio_type == AudioType.MULTI)
    n_sub = sum(1 for r in results if r.audio_type == AudioType.SUBTITULADO)
    n_cast = sum(1 for r in results if r.audio_type == AudioType.CASTELLANO)
    parts = []
    if n_lat:
        parts.append(f"{n_lat} LAT")
    if n_multi:
        parts.append(f"{n_multi} LAT+")
    if n_cast:
        parts.append(f"{n_cast} CAST")
    if n_sub:
        parts.append(f"{n_sub} SUB")
    breakdown = " · ".join(parts) if parts else "0"
    return f"{len(results)} resultados ({breakdown}) en {elapsed_sec:.2f}s"


def _build_episode_options(episodes: List[EpisodeItem], anime_history: Optional[HistoryEntry]) -> List[str]:
    """Construye la lista de episodios para FZF con atajo rápido al último visto en el tope."""
    last_ep = anime_history.last_episode if anime_history else None
    last_pos = anime_history.progress if anime_history else None

    options: List[str] = []
    if last_ep:
        matched_ep = next(
            (e for e in episodes if not e.is_season_header and str(e.number) == str(last_ep)),
            None
        )
        if matched_ep:
            pos_txt = f" • {last_pos}" if (last_pos and last_pos != "00:00:00") else ""
            quick_line = (
                f"  {GREEN}{BOLD}⚡ Continuar Cap. {last_ep}{pos_txt}{RESET}  "
                f"{GRAY}│  Salto directo al último visto{RESET}\t{matched_ep.url}\t{matched_ep.number}\tRESUME"
            )
            options.append(quick_line)

    for ep in episodes:
        options.append(ep.format_menu_line(current_watched_ep=last_ep, watched_progress=last_pos))
    return options


def _history_menu(
    db: DatabaseManager,
    fzf: FZFSelector,
    player: MPVPlayer,
    ensure_engines,
    get_engines,
    force_sub: bool,
    secret_mode: bool
) -> str:
    """Gestor interactivo de historial: ver, reanudar, borrar entradas o limpiar todo."""
    while True:
        entries = db.get_all_history(limit=50, include_secret=secret_mode)
        if not entries:
            print_warn("Tu historial está vacío.")
            try:
                input(f"{GRAY}Presiona ENTER para volver...{RESET}")
            except Exception:
                pass
            return "SEARCH"

        options = [e.format_menu_line() for e in entries]
        options.append(f"  {ORANGE}🗑  Borrar un anime del historial{RESET}\tACTION_DELETE\tACTION")
        options.append(f"  {RED}🧹 Limpiar historial completo{RESET}\tACTION_CLEAR\tACTION")

        selected = fzf.select(
            options,
            prompt="  ❯ ",
            header=f"{len(entries)} anime(s) en historial • ENTER: Reanudar • ESC: Volver",
            border_label="Anime-CMD › Historial"
        )
        if not selected:
            return "SEARCH"

        parts = selected.split("\t")
        if len(parts) >= 2 and parts[1] == "ACTION_DELETE":
            del_opts = [e.format_menu_line() for e in entries]
            to_del = fzf.select(
                del_opts,
                prompt="  🗑 ",
                header="Elegí el anime a eliminar • ENTER: Borrar • ESC: Cancelar",
                border_label="Historial › Borrar entrada"
            )
            if to_del:
                dp = to_del.split("\t")
                del_url = dp[1] if len(dp) > 1 else ""
                del_title = dp[3] if len(dp) > 3 else ""
                db.delete_anime(del_title, url=del_url)
                print_info(f"Eliminado '{del_title}' del historial.")
            continue

        if len(parts) >= 2 and parts[1] == "ACTION_CLEAR":
            confirm = fzf.select(
                ["✅ Sí, limpiar todo el historial", "↩ Cancelar"],
                prompt="  ❯ ",
                height="25%",
                header="¿Confirmás vaciar el historial?",
                border_label="Confirmar limpieza"
            )
            if confirm and "Sí" in confirm:
                removed = db.clear_history(include_secret=secret_mode)
                print_info(f"Historial limpiado ({removed} entrada(s) eliminada(s)).")
                return "SEARCH"
            continue

        if len(parts) < 6:
            continue

        h_url, h_prov, h_title, h_ep, h_pos = parts[1], parts[2], parts[3], parts[4], parts[5]
        ensure_engines()
        provider_reg, extractor_reg = get_engines()
        print_info(f"Reanudando {h_title} (Capítulo {h_ep}, Posición {h_pos})...")
        flow_res = play_flow(
            anime_title=h_title,
            anime_url=h_url,
            provider_id=h_prov,
            episode_num=h_ep,
            start_pos=h_pos,
            db=db,
            fzf=fzf,
            player=player,
            provider_reg=provider_reg,
            extractor_reg=extractor_reg,
            force_sub=force_sub,
            secret_mode=bool(secret_mode or h_prov == "secret")
        )
        if flow_res == "EXIT":
            return "EXIT"
        if flow_res == "SEARCH":
            return "SEARCH"
        # Si fue BACK, volver a la lista del historial


def main():
    parser = argparse.ArgumentParser(add_help=False)
    parser.add_argument("-s", "--sub", action="store_true", help="Forzar subtitulado")
    parser.add_argument("-H", "--history", "--historial", dest="show_history", action="store_true", help="Abrir historial")
    parser.add_argument("-r", "--resume", "--continue", "--continue-watch", dest="continue_watch", action="store_true", help="Reanudar último anime")
    parser.add_argument("-c", "-h", "--help", "--comandos", dest="help", action="store_true", help="Mostrar ayuda y comandos")
    parser.add_argument("-hh", dest="secret_mode", action="store_true", help=argparse.SUPPRESS)
    parser.add_argument("-u", "--update", action="store_true", help="Actualizar anime")
    parser.add_argument("-v", "--version", action="store_true", help="Mostrar versión")
    parser.add_argument("query", nargs="*", help="Término de búsqueda")

    args = parser.parse_args()

    if args.help:
        print_help()
        return

    if args.version:
        print_version()
        return

    db = DatabaseManager()
    fzf = FZFSelector()
    player = MPVPlayer()
    provider_reg = None
    extractor_reg = None

    def ensure_engines():
        nonlocal provider_reg, extractor_reg
        if provider_reg is None:
            provider_reg = _build_provider_registry()
        if extractor_reg is None:
            extractor_reg = _build_extractor_registry()

    def get_engines():
        return provider_reg, extractor_reg

    secret_mode = bool(args.secret_mode)

    # Modo Historial explícito (-H / --history)
    if args.show_history:
        res_h = _history_menu(db, fzf, player, ensure_engines, get_engines, args.sub, secret_mode)
        if res_h == "EXIT":
            return

    # Modo Reanudar explícito (-r / --continue)
    if args.continue_watch:
        last = db.get_last_watched(include_secret=secret_mode)
        if not last:
            print_warn("No hay ningún anime en el historial para reanudar.")
            return

        ensure_engines()
        print_info(f"Reanudando {last.anime_title} (Capítulo {last.last_episode}, Posición {last.progress})...")
        flow_res = play_flow(
            anime_title=last.anime_title,
            anime_url=last.url,
            provider_id=last.provider,
            episode_num=last.last_episode,
            start_pos=last.progress,
            db=db,
            fzf=fzf,
            player=player,
            provider_reg=provider_reg,
            extractor_reg=extractor_reg,
            force_sub=args.sub,
            secret_mode=bool(secret_mode or getattr(last, "is_secret", False) or last.provider == "secret")
        )
        if flow_res not in ("SEARCH", "BACK"):
            return

    initial_search = " ".join(args.query).strip() if args.query else None

    # Bucle principal de navegación interactiva
    while True:
        query_force_sub = bool(args.sub)

        if initial_search:
            search_term = initial_search
            initial_search = None
        else:
            clear_screen()
            last = db.get_last_watched(include_secret=secret_mode)
            print_unified_card(last)
            try:
                prompt_symbol = f"{PURPLE}▶{RESET}" if secret_mode else f"{CYAN}▶{RESET}"
                prompt_text = f"{prompt_symbol} {BOLD}Buscar anime{' secreto' if secret_mode else ''}:{RESET} "
                search_term = input(prompt_text).strip()
            except (KeyboardInterrupt, EOFError):
                print("\n¡Hasta la próxima!")
                return

            if not search_term:
                if last:
                    ensure_engines()
                    print_info(f"Reanudando {last.anime_title} (Capítulo {last.last_episode}, Posición {last.progress})...")
                    flow_res = play_flow(
                        anime_title=last.anime_title,
                        anime_url=last.url,
                        provider_id=last.provider,
                        episode_num=last.last_episode,
                        start_pos=last.progress,
                        db=db,
                        fzf=fzf,
                        player=player,
                        provider_reg=provider_reg,
                        extractor_reg=extractor_reg,
                        force_sub=args.sub,
                        secret_mode=bool(secret_mode or getattr(last, "is_secret", False) or last.provider == "secret")
                    )
                    if flow_res in ("SEARCH", "BACK"):
                        continue
                    return
                else:
                    return

        low_term = search_term.lower()
        if low_term in ("salir", "exit", "quit", ":q"):
            print("¡Hasta la próxima!")
            return

        if low_term in ("-c", "-h", "--help", "--comandos", "comandos", "ayuda", "help"):
            print_help()
            return

        if low_term in ("h", "-H".lower(), "--history", "--historial", "historial", "history"):
            res_h = _history_menu(db, fzf, player, ensure_engines, get_engines, args.sub, secret_mode)
            if res_h == "EXIT":
                return
            continue

        # Permitir "-s <búsqueda>" directo en el prompt interactivo
        if search_term.startswith("-s ") or search_term.startswith("--sub "):
            query_force_sub = True
            search_term = search_term.split(" ", 1)[1].strip()
            if not search_term:
                continue

        # Activar modo secreto si se escribió -hh en la búsqueda interactiva
        if search_term.startswith("-hh"):
            secret_mode = True
            search_term = search_term[3:].strip()
            if not search_term:
                clear_screen()
                last = db.get_last_watched(include_secret=True)
                print_unified_card(last)
                try:
                    search_term = input(f"{PURPLE}▶{RESET} {BOLD}Buscar anime secreto:{RESET} ").strip()
                except (KeyboardInterrupt, EOFError):
                    continue
                if not search_term and last:
                    ensure_engines()
                    print_info(f"Reanudando {last.anime_title} (Capítulo {last.last_episode}, Posición {last.progress})...")
                    flow_res = play_flow(
                        anime_title=last.anime_title,
                        anime_url=last.url,
                        provider_id=last.provider,
                        episode_num=last.last_episode,
                        start_pos=last.progress,
                        db=db,
                        fzf=fzf,
                        player=player,
                        provider_reg=provider_reg,
                        extractor_reg=extractor_reg,
                        force_sub=query_force_sub,
                        secret_mode=True
                    )
                    if flow_res in ("SEARCH", "BACK"):
                        continue
                    return

        if not search_term:
            continue

        ensure_engines()
        if secret_mode:
            print_info(f"Consultando servidor secreto para '{search_term}'...")
        else:
            mode_label = "Subtitulado prioritario" if query_force_sub else "Audio Latino prioritario"
            print_info(f"Buscando '{search_term}' ({mode_label})...")

        t_search = time.perf_counter()
        results = provider_reg.search_all(search_term, force_sub=query_force_sub, secret_mode=secret_mode)
        dt_search = time.perf_counter() - t_search

        if not results:
            print_warn(f"No se encontraron animes para '{search_term}' ({dt_search:.2f}s).")
            try:
                input(f"{GRAY}Presiona ENTER para buscar de nuevo...{RESET}")
            except Exception:
                pass
            continue

        summary = _format_results_summary(results, dt_search)

        # Nivel 1: Selección de anime desde resultados
        back_to_search_prompt = False
        while True:
            options = [r.format_menu_line() for r in results]
            selected_line = fzf.select(
                options,
                prompt="  ❯ ",
                header=f"'{search_term}' • {summary} • ENTER: Elegir • ESC: Buscar otro",
                border_label="Anime-CMD › Resultados"
            )
            if not selected_line:
                back_to_search_prompt = True
                break

            parts = selected_line.split("\t")
            if len(parts) < 3:
                print_error("Error al procesar la selección.")
                continue

            anime_title = parts[3] if len(parts) > 3 else re.sub(r"^(?:[^\w\s]*\s*\[[^\]]+\]\s*)+", "", parts[0]).strip(" │\t")
            anime_url = parts[1]
            provider_id = parts[2]

            prov = provider_reg.get(provider_id)
            if not prov:
                print_error(f"Proveedor '{provider_id}' no reconocido.")
                continue

            print_info(f"Cargando capítulos de '{anime_title}'...")
            episodes = prov.get_episodes(anime_url)
            if not episodes:
                print_warn(f"No se pudieron cargar los capítulos de '{anime_title}'. Probá otro resultado.")
                time.sleep(0.9)
                continue

            # Nivel 2: Selección de capítulo
            short_title = (anime_title[:28] + "...") if len(anime_title) > 31 else anime_title
            real_count = sum(1 for e in episodes if not e.is_season_header)
            back_to_anime_list = False

            while True:
                anime_history = db.get_anime(anime_title, url=anime_url)
                episode_options = _build_episode_options(episodes, anime_history)

                selected_ep = fzf.select(
                    episode_options,
                    prompt="  ❯ ",
                    header=f"{short_title} ({real_count} caps) • Escribí nº para filtrar • PgUp/PgDn: Saltar • ESC: Volver",
                    border_label="Anime-CMD › Capítulos"
                )
                if not selected_ep:
                    back_to_anime_list = True
                    break

                ep_parts = selected_ep.split("\t")
                if len(ep_parts) > 1 and ep_parts[1] == "HEADER":
                    continue

                ep_url = ep_parts[1] if len(ep_parts) > 1 else anime_url
                ep_num = ep_parts[2] if len(ep_parts) > 2 else "1"

                # Retomar timestamp guardado si se eligió el capítulo último visto
                start_pos = "00:00:00"
                if (
                    anime_history
                    and str(anime_history.last_episode) == str(ep_num)
                    and anime_history.progress
                    and anime_history.progress != "00:00:00"
                ):
                    start_pos = anime_history.progress

                # Nivel 3: Reproducción y menú posterior
                flow_res = play_flow(
                    anime_title=anime_title,
                    anime_url=anime_url,
                    provider_id=provider_id,
                    episode_num=ep_num,
                    start_pos=start_pos,
                    db=db,
                    fzf=fzf,
                    player=player,
                    provider_reg=provider_reg,
                    extractor_reg=extractor_reg,
                    force_sub=query_force_sub,
                    episodes=episodes,
                    initial_ep_url=ep_url,
                    secret_mode=secret_mode
                )

                if flow_res == "EXIT":
                    return
                elif flow_res == "SEARCH":
                    back_to_search_prompt = True
                    break
                elif flow_res == "BACK":
                    continue
                else:
                    continue

            if back_to_search_prompt:
                break
            if back_to_anime_list:
                continue

        if back_to_search_prompt:
            continue


def _select_episode_from_list(
    fzf: FZFSelector,
    db: DatabaseManager,
    anime_title: str,
    anime_url: str,
    short_title: str,
    episodes: List[EpisodeItem],
    current_ep: int
):
    """Helper reutilizable para seleccionar un episodio desde la lista."""
    anime_history = db.get_anime(anime_title, url=anime_url)
    episode_options = _build_episode_options(episodes, anime_history)
    while True:
        sel = fzf.select(
            episode_options,
            prompt="  ❯ ",
            header=f"{short_title} • Escribí nº para filtrar • ENTER: Ver • ESC: Volver",
            border_label="Anime-CMD › Cambiar capítulo"
        )
        if not sel:
            return None
        p = sel.split("\t")
        if len(p) > 1 and p[1] == "HEADER":
            continue
        if len(p) > 2 and p[2].isdigit():
            picked_ep = int(p[2])
            picked_pos = "00:00:00"
            if (
                anime_history
                and str(anime_history.last_episode) == str(picked_ep)
                and anime_history.progress
                and anime_history.progress != "00:00:00"
            ):
                picked_pos = anime_history.progress
            return picked_ep, p[1], picked_pos
        return None


def play_flow(
    anime_title: str,
    anime_url: str,
    provider_id: str,
    episode_num: str,
    start_pos: str,
    db: DatabaseManager,
    fzf: FZFSelector,
    player: MPVPlayer,
    provider_reg,
    extractor_reg,
    force_sub: bool,
    episodes: Optional[List[EpisodeItem]] = None,
    initial_ep_url: Optional[str] = None,
    secret_mode: bool = False
):
    # Detectar URLs de servidores antiguos que ya cerraron definitivamente y limpiar esa fila rota
    if "animeonline.ninja" in (anime_url or "").lower():
        print_warn("Esta entrada del historial apuntaba al servidor cerrado 'animeonline.ninja'. La elimino del historial para que puedas buscarla en Latanime o Anime Ninja.")
        try:
            db.delete_anime(anime_title, url=anime_url)
        except Exception:
            pass
        try:
            input(f"{GRAY}Presiona ENTER para buscar...{RESET}")
        except Exception:
            pass
        return "SEARCH"

    prov = provider_reg.get(provider_id)
    if not prov:
        print_error(f"Proveedor '{provider_id}' no disponible.")
        return "SEARCH"

    # Si venimos de reanudar (-r, historial o quick-resume), cargar episodios si no fueron provistos
    if not episodes:
        print_info(f"Cargando capítulos de '{anime_title}'...")
        episodes = prov.get_episodes(anime_url)

    # Construir mapa de capítulos: número -> EpisodeItem
    ep_map = {}
    if episodes:
        for ep in episodes:
            if not ep.is_season_header and ep.number.isdigit():
                ep_map[int(ep.number)] = ep

    current_ep = int(episode_num) if str(episode_num).isdigit() else 1
    current_pos = start_pos or "00:00:00"
    current_ep_url = initial_ep_url

    while True:
        if current_ep_url:
            target_url = current_ep_url
            current_ep_url = None
        elif current_ep in ep_map:
            target_url = ep_map[current_ep].url
        else:
            target_url = anime_url

        pref_audio = "sub" if force_sub else "latino"
        pos_note = f" desde {current_pos}" if (current_pos and current_pos != "00:00:00") else ""
        print_info(f"Obteniendo transmisión para {anime_title} - Capítulo {current_ep}{pos_note}...")

        embeds = prov.get_embed_urls(target_url, pref_audio=pref_audio, episode_num=current_ep)
        short_title = (anime_title[:28] + "...") if len(anime_title) > 31 else anime_title

        media_title = f"{anime_title} - Capítulo {current_ep}"
        playback_success = False
        attempted_any = False
        final_pos = current_pos or "00:00:00"
        final_exit_code = 0

        # Resolución progresiva: abre MPV en cuanto el primer servidor responde
        stream_iter = extractor_reg.iter_resolved_candidates(embeds)
        try:
            for stream_source in stream_iter:
                attempted_any = True
                print_info(f"Iniciando reproducción con MPV ({stream_source.server_name})...")

                exit_code, last_pos, elapsed = player.play(
                    stream_url=stream_source.stream_url,
                    media_title=media_title,
                    start_pos=current_pos,
                    referer=stream_source.referer
                )
                final_pos = last_pos
                final_exit_code = exit_code

                # Si MPV falló en menos de 4 segundos con exit code != 0, probar siguiente servidor sin ensuciar historial
                if exit_code != 0 and elapsed < 4:
                    print_warn(
                        f"El servidor '{stream_source.server_name}' falló al reproducir. Probando servidor alternativo..."
                    )
                    continue
                else:
                    playback_success = True
                    break
        finally:
            if hasattr(stream_iter, "close"):
                try:
                    stream_iter.close()
                except Exception:
                    pass

        if not playback_success:
            if not attempted_any:
                print_error(f"No se encontró una fuente de reproducción activa para el capítulo {current_ep}.")
            else:
                print_error(f"No se pudo reproducir el capítulo {current_ep} con ninguno de los servidores encontrados.")

            action = fzf.select(
                [
                    "🔄 Reintentar este capítulo",
                    "📋 Cambiar capítulo",
                    "🔍 Buscar otro anime",
                    "❌ Salir"
                ],
                prompt="  ❯ ",
                height="35%",
                header=f"{short_title} Error • ENTER: Aceptar • ESC: Volver",
                border_label="Anime-CMD › Error de reproducción"
            )
            if not action:
                return "BACK"
            elif "Salir" in action:
                print("¡Hasta la próxima!")
                return "EXIT"
            elif "Buscar otro anime" in action:
                return "SEARCH"
            elif "Reintentar" in action:
                continue
            elif "Cambiar capítulo" in action and episodes:
                picked = _select_episode_from_list(fzf, db, anime_title, anime_url, short_title, episodes, current_ep)
                if picked:
                    current_ep, current_ep_url, current_pos = picked
                continue
            return "SEARCH"

        # Guardar progreso SOLO tras reproducción exitosa; avanzar al siguiente capítulo si se terminó
        saved_ep = current_ep
        saved_pos = final_pos or "00:00:00"
        is_finished = False
        try:
            is_finished = (
                final_exit_code == 0
                and hasattr(player, "is_episode_finished")
                and bool(player.is_episode_finished(saved_pos))
            )
        except Exception:
            is_finished = False

        if is_finished:
            if not ep_map or (current_ep + 1) in ep_map:
                saved_ep = current_ep + 1
            saved_pos = "00:00:00"

        try:
            is_sec = bool(secret_mode or provider_id == "secret")
            db.save_progress(HistoryEntry(
                anime_title=anime_title,
                url=anime_url,
                provider=provider_id,
                last_episode=str(saved_ep),
                progress=saved_pos,
                is_secret=is_sec
            ), is_secret=is_sec)
        except Exception:
            pass

        # Opciones posteriores a la reproducción
        next_ep = current_ep + 1
        prev_ep = current_ep - 1
        actions = []
        if not ep_map or next_ep in ep_map:
            actions.append(f"▶ Siguiente (Capítulo {next_ep})")
        if not is_finished and saved_pos != "00:00:00":
            actions.append(f"⏯ Continuar Capítulo {current_ep} ({saved_pos})")
        if prev_ep >= 1:
            actions.append(f"◀ Anterior (Capítulo {prev_ep})")
        actions.extend([
            f"🔄 Repetir Capítulo {current_ep} desde el inicio",
            "📋 Cambiar capítulo",
            "🔍 Buscar otro anime",
            "❌ Salir"
        ])

        status_hint = "Capítulo completado" if is_finished else f"Pausado en {saved_pos}"
        action = fzf.select(
            actions,
            prompt="  ❯ ",
            height="45%",
            header=f"{short_title} Cap {current_ep} ({status_hint}) • ENTER: Elegir • ESC: Volver",
            border_label="Anime-CMD › Siguiente acción"
        )
        if not action:
            return "BACK"
        elif "Salir" in action:
            print("¡Hasta la próxima!")
            return "EXIT"
        elif "Buscar otro anime" in action:
            return "SEARCH"
        elif "Siguiente" in action:
            current_ep = next_ep
            current_pos = "00:00:00"
        elif "Continuar Capítulo" in action:
            current_pos = saved_pos
        elif "Anterior" in action:
            current_ep = prev_ep
            current_pos = "00:00:00"
        elif "Repetir" in action:
            current_pos = "00:00:00"
        elif "Cambiar capítulo" in action and episodes:
            picked = _select_episode_from_list(fzf, db, anime_title, anime_url, short_title, episodes, current_ep)
            if picked:
                current_ep, current_ep_url, current_pos = picked


if __name__ == "__main__":
    main()
