package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/HugoAleOlguin/Anime-CMD/internal/extractors"
	"github.com/HugoAleOlguin/Anime-CMD/internal/history"
	"github.com/HugoAleOlguin/Anime-CMD/internal/models"
	"github.com/HugoAleOlguin/Anime-CMD/internal/player"
	"github.com/HugoAleOlguin/Anime-CMD/internal/providers"
	"github.com/HugoAleOlguin/Anime-CMD/internal/ui"
)

func main() {
	ui.EnableVirtualTerminal()

	var (
		forceSub      bool
		showHistory   bool
		continueWatch bool
		showHelp      bool
		showVersion   bool
		secretMode    bool
		queryParts    []string
	)

	for _, arg := range os.Args[1:] {
		switch arg {
		case "-s", "--sub":
			forceSub = true
		case "-H", "--history", "--historial":
			showHistory = true
		case "-r", "--resume", "--continue", "--continue-watch":
			continueWatch = true
		case "-c", "-h", "--help", "--comandos":
			showHelp = true
		case "-v", "--version":
			showVersion = true
		case "-hh":
			secretMode = true
		case "-u", "--update":
			ui.PrintInfo("Para actualizar Anime-CMD a la última versión en Windows ejecutá: irm is.gd/animecmd | iex")
			return
		default:
			if !strings.HasPrefix(arg, "-") {
				queryParts = append(queryParts, arg)
			}
		}
	}

	if showHelp {
		ui.PrintHelp()
		return
	}
	if showVersion {
		ui.PrintVersion()
		return
	}

	store := history.NewStore()
	pl := player.New()
	reg := providers.NewRegistry()
	reader := bufio.NewReader(os.Stdin)

	readLine := func(prompt string) (string, bool) {
		fmt.Print(prompt)
		line, err := reader.ReadString('\n')
		if err != nil && len(line) == 0 {
			return "", false
		}
		return strings.TrimSpace(line), true
	}

	waitEnter := func(msg string) {
		fmt.Printf("%s%s%s", ui.Gray, msg, ui.Reset)
		_, _ = reader.ReadString('\n')
	}

	if showHistory {
		if res := historyMenu(store, pl, reg, forceSub, secretMode, waitEnter); res == "EXIT" {
			return
		}
	}

	if continueWatch {
		last := store.GetLastWatched(secretMode)
		if last == nil {
			ui.PrintWarn("No hay ningún anime en el historial para reanudar.")
			return
		}
		ui.PrintInfo(fmt.Sprintf("Reanudando %s (Capítulo %s, Posición %s)...", last.AnimeTitle, last.LastEpisode, last.Progress))
		res := playFlow(last.AnimeTitle, last.URL, last.Provider, last.LastEpisode, last.Progress,
			store, pl, reg, forceSub, nil, "", secretMode || last.IsSecret || last.Provider == "secret", waitEnter)
		if res != "SEARCH" && res != "BACK" {
			return
		}
	}

	initialSearch := strings.TrimSpace(strings.Join(queryParts, " "))

	for {
		queryForceSub := forceSub
		var searchTerm string

		if initialSearch != "" {
			searchTerm = initialSearch
			initialSearch = ""
		} else {
			ui.ClearScreen()
			last := store.GetLastWatched(secretMode)
			ui.PrintUnifiedCard(last)

			sym := ui.Cyan + "▶" + ui.Reset
			secLabel := ""
			if secretMode {
				sym = ui.Purple + "▶" + ui.Reset
				secLabel = " secreto"
			}
			line, ok := readLine(fmt.Sprintf("%s %sBuscar anime%s:%s ", sym, ui.Bold, secLabel, ui.Reset))
			if !ok {
				fmt.Println("\n¡Hasta la próxima!")
				return
			}
			searchTerm = line

			if searchTerm == "" {
				if last != nil {
					ui.PrintInfo(fmt.Sprintf("Reanudando %s (Capítulo %s, Posición %s)...", last.AnimeTitle, last.LastEpisode, last.Progress))
					res := playFlow(last.AnimeTitle, last.URL, last.Provider, last.LastEpisode, last.Progress,
						store, pl, reg, forceSub, nil, "", secretMode || last.IsSecret || last.Provider == "secret", waitEnter)
					if res == "SEARCH" || res == "BACK" {
						continue
					}
					return
				}
				return
			}
		}

		low := strings.ToLower(searchTerm)
		if low == "salir" || low == "exit" || low == "quit" || low == ":q" {
			fmt.Println("¡Hasta la próxima!")
			return
		}
		if searchTerm == "-H" || low == "h" || low == "--history" || low == "--historial" || low == "historial" || low == "history" {
			if res := historyMenu(store, pl, reg, forceSub, secretMode, waitEnter); res == "EXIT" {
				return
			}
			continue
		}
		if low == "-c" || low == "-h" || low == "--help" || low == "--comandos" || low == "comandos" || low == "ayuda" || low == "help" {
			ui.PrintHelp()
			waitEnter("Presiona ENTER para volver...")
			continue
		}

		if strings.HasPrefix(searchTerm, "-s ") || strings.HasPrefix(searchTerm, "--sub ") {
			queryForceSub = true
			if sp := strings.IndexByte(searchTerm, ' '); sp >= 0 {
				searchTerm = strings.TrimSpace(searchTerm[sp+1:])
			}
			if searchTerm == "" {
				continue
			}
		}

		if strings.HasPrefix(searchTerm, "-hh") {
			secretMode = true
			searchTerm = strings.TrimSpace(searchTerm[3:])
			if searchTerm == "" {
				continue
			}
		}

		if secretMode {
			ui.PrintInfo(fmt.Sprintf("Consultando servidor secreto para '%s'...", searchTerm))
		} else {
			modeLbl := "Audio Latino prioritario"
			if queryForceSub {
				modeLbl = "Subtitulado prioritario"
			}
			ui.PrintInfo(fmt.Sprintf("Buscando '%s' (%s)...", searchTerm, modeLbl))
		}

		t0 := time.Now()
		results := reg.SearchAll(context.Background(), searchTerm, queryForceSub, secretMode, 4*time.Second)
		dt := time.Since(t0).Seconds()

		if len(results) == 0 {
			ui.PrintWarn(fmt.Sprintf("No se encontraron animes para '%s' (%.2fs).", searchTerm, dt))
			waitEnter("Presiona ENTER para buscar de nuevo...")
			continue
		}

		summary := formatResultsSummary(results, dt)
		animeItems := make([]ui.SelectItem, len(results))
		for i, r := range results {
			animeItems[i] = ui.FormatAnimeItem(r)
		}

		backToSearch := false
		for {
			idx := ui.Select(
				animeItems,
				"Anime-CMD › Resultados",
				fmt.Sprintf("'%s' • %s • ENTER: Elegir • ESC: Buscar otro", searchTerm, summary),
			)
			if idx < 0 {
				backToSearch = true
				break
			}

			picked := results[idx]
			prov := reg.Get(picked.ProviderID)
			if prov == nil {
				ui.PrintError(fmt.Sprintf("Proveedor '%s' no reconocido.", picked.ProviderID))
				time.Sleep(800 * time.Millisecond)
				continue
			}

			ui.ClearScreen()
			ui.PrintInfo(fmt.Sprintf("Cargando capítulos de '%s'...", picked.Title))
			episodes := prov.GetEpisodes(context.Background(), picked.URL)
			if len(episodes) == 0 {
				ui.PrintWarn(fmt.Sprintf("No se pudieron cargar los capítulos de '%s'. Probá otro resultado.", picked.Title))
				time.Sleep(900 * time.Millisecond)
				continue
			}

			shortTitle := picked.Title
			if len([]rune(shortTitle)) > 31 {
				shortTitle = string([]rune(shortTitle)[:28]) + "..."
			}
			realCount := 0
			for _, e := range episodes {
				if !e.IsSeasonHeader {
					realCount++
				}
			}

			backToAnimes := false
			for {
				hist := store.GetAnime(picked.Title, picked.URL)
				epItems, epTargets := buildEpisodeItems(episodes, hist)

				epIdx := ui.Select(
					epItems,
					"Anime-CMD › Capítulos",
					fmt.Sprintf("%s (%d caps) • Escribí nº para filtrar • PgUp/PgDn: Saltar • ESC: Volver", shortTitle, realCount),
				)
				if epIdx < 0 {
					backToAnimes = true
					break
				}

				target := epTargets[epIdx]
				startPos := "00:00:00"
				if hist != nil && hist.LastEpisode == target.Number && hist.Progress != "" && hist.Progress != "00:00:00" {
					startPos = hist.Progress
				}

				flowRes := playFlow(
					picked.Title, picked.URL, picked.ProviderID, target.Number, startPos,
					store, pl, reg, queryForceSub, episodes, target.URL, secretMode, waitEnter,
				)
				if flowRes == "EXIT" {
					return
				}
				if flowRes == "SEARCH" {
					backToSearch = true
					break
				}
			}

			if backToSearch {
				break
			}
			if backToAnimes {
				continue
			}
		}

		if backToSearch {
			continue
		}
	}
}

func formatResultsSummary(results []models.AnimeResult, elapsed float64) string {
	var nLat, nMulti, nCast, nSub int
	for _, r := range results {
		switch r.AudioType {
		case models.AudioLatino:
			nLat++
		case models.AudioMulti:
			nMulti++
		case models.AudioCastellano:
			nCast++
		default:
			nSub++
		}
	}
	var parts []string
	if nLat > 0 {
		parts = append(parts, fmt.Sprintf("%d LAT", nLat))
	}
	if nMulti > 0 {
		parts = append(parts, fmt.Sprintf("%d LAT+", nMulti))
	}
	if nCast > 0 {
		parts = append(parts, fmt.Sprintf("%d CAST", nCast))
	}
	if nSub > 0 {
		parts = append(parts, fmt.Sprintf("%d SUB", nSub))
	}
	return fmt.Sprintf("%d resultados (%s) en %.2fs", len(results), strings.Join(parts, " · "), elapsed)
}

func buildEpisodeItems(episodes []models.EpisodeItem, hist *models.HistoryEntry) ([]ui.SelectItem, []models.EpisodeItem) {
	var items []ui.SelectItem
	var targets []models.EpisodeItem

	watchedEp, watchedPos := "", ""
	if hist != nil {
		watchedEp = hist.LastEpisode
		watchedPos = hist.Progress
		for _, ep := range episodes {
			if !ep.IsSeasonHeader && ep.Number == watchedEp {
				posTxt := ""
				if watchedPos != "" && watchedPos != "00:00:00" {
					posTxt = " • " + watchedPos
				}
				items = append(items, ui.SelectItem{
					Display: fmt.Sprintf("%s%s⚡ Continuar Cap. %s%s%s  %s│  Salto directo al último visto%s",
						ui.Green, ui.Bold, watchedEp, posTxt, ui.Reset, ui.Gray, ui.Reset),
					SearchText: "continuar " + watchedEp,
					Value:      ep.Number,
				})
				targets = append(targets, ep)
				break
			}
		}
	}

	for _, ep := range episodes {
		items = append(items, ui.FormatEpisodeItem(ep, watchedEp, watchedPos))
		targets = append(targets, ep)
	}
	return items, targets
}

func historyMenu(
	store *history.Store,
	pl *player.Player,
	reg *providers.Registry,
	forceSub, secretMode bool,
	waitEnter func(string),
) string {
	for {
		entries := store.GetAllHistory(50, secretMode)
		if len(entries) == 0 {
			ui.ClearScreen()
			ui.PrintWarn("Tu historial está vacío.")
			waitEnter("Presiona ENTER para volver...")
			return "SEARCH"
		}

		items := make([]ui.SelectItem, 0, len(entries)+2)
		for _, e := range entries {
			items = append(items, ui.FormatHistoryItem(e))
		}
		items = append(items,
			ui.SelectItem{Display: ui.Orange + "🗑  Borrar un anime del historial" + ui.Reset, SearchText: "borrar eliminar"},
			ui.SelectItem{Display: ui.Red + "🧹 Limpiar historial completo" + ui.Reset, SearchText: "limpiar vaciar"},
		)

		idx := ui.Select(items, "Anime-CMD › Historial",
			fmt.Sprintf("%d anime(s) en historial • ENTER: Reanudar • ESC: Volver", len(entries)))
		if idx < 0 {
			return "SEARCH"
		}

		if idx == len(entries) {
			delItems := make([]ui.SelectItem, len(entries))
			for i, e := range entries {
				delItems[i] = ui.FormatHistoryItem(e)
			}
			delIdx := ui.Select(delItems, "Historial › Borrar entrada", "Elegí el anime a eliminar • ENTER: Borrar • ESC: Cancelar")
			if delIdx >= 0 && delIdx < len(entries) {
				store.DeleteAnime(entries[delIdx].AnimeTitle, entries[delIdx].URL)
			}
			continue
		}

		if idx == len(entries)+1 {
			confirm := ui.Select([]ui.SelectItem{
				{Display: ui.Green + "✅ Sí, limpiar todo el historial" + ui.Reset, SearchText: "si limpiar"},
				{Display: ui.White + "↩ Cancelar" + ui.Reset, SearchText: "cancelar no"},
			}, "Confirmar limpieza", "¿Confirmás vaciar el historial?")
			if confirm == 0 {
				store.ClearHistory(secretMode)
				return "SEARCH"
			}
			continue
		}

		e := entries[idx]
		ui.ClearScreen()
		ui.PrintInfo(fmt.Sprintf("Reanudando %s (Capítulo %s, Posición %s)...", e.AnimeTitle, e.LastEpisode, e.Progress))
		res := playFlow(e.AnimeTitle, e.URL, e.Provider, e.LastEpisode, e.Progress,
			store, pl, reg, forceSub, nil, "", secretMode || e.IsSecret || e.Provider == "secret", waitEnter)
		if res == "EXIT" || res == "SEARCH" {
			return res
		}
	}
}

func playFlow(
	animeTitle, animeURL, providerID, episodeNum, startPos string,
	store *history.Store,
	pl *player.Player,
	reg *providers.Registry,
	forceSub bool,
	episodes []models.EpisodeItem,
	initialEpURL string,
	secretMode bool,
	waitEnter func(string),
) string {
	if strings.Contains(strings.ToLower(animeURL), "animeonline.ninja") {
		ui.PrintWarn("Esta entrada apuntaba al servidor cerrado 'animeonline.ninja'. La elimino del historial para que puedas buscarla en Latanime o Anime Ninja.")
		store.DeleteAnime(animeTitle, animeURL)
		waitEnter("Presiona ENTER para buscar...")
		return "SEARCH"
	}

	prov := reg.Get(providerID)
	if prov == nil {
		ui.PrintError(fmt.Sprintf("Proveedor '%s' no disponible.", providerID))
		return "SEARCH"
	}

	if len(episodes) == 0 {
		ui.PrintInfo(fmt.Sprintf("Cargando capítulos de '%s'...", animeTitle))
		episodes = prov.GetEpisodes(context.Background(), animeURL)
	}

	epMap := make(map[int]models.EpisodeItem)
	for _, ep := range episodes {
		if !ep.IsSeasonHeader {
			if n, err := strconv.Atoi(ep.Number); err == nil {
				epMap[n] = ep
			}
		}
	}

	currentEp := 1
	if n, err := strconv.Atoi(episodeNum); err == nil && n > 0 {
		currentEp = n
	}
	currentPos := startPos
	if currentPos == "" {
		currentPos = "00:00:00"
	}
	currentEpURL := initialEpURL

	shortTitle := animeTitle
	if len([]rune(shortTitle)) > 31 {
		shortTitle = string([]rune(shortTitle)[:28]) + "..."
	}

	pickEpisode := func() bool {
		if len(episodes) == 0 {
			return false
		}
		hist := store.GetAnime(animeTitle, animeURL)
		epItems, epTargets := buildEpisodeItems(episodes, hist)
		idx := ui.Select(epItems, "Anime-CMD › Cambiar capítulo",
			fmt.Sprintf("%s • Escribí nº para filtrar • ENTER: Ver • ESC: Volver", shortTitle))
		if idx < 0 {
			return false
		}
		chosen := epTargets[idx]
		if n, err := strconv.Atoi(chosen.Number); err == nil {
			currentEp = n
		}
		currentEpURL = chosen.URL
		currentPos = "00:00:00"
		if hist != nil && hist.LastEpisode == chosen.Number && hist.Progress != "" && hist.Progress != "00:00:00" {
			currentPos = hist.Progress
		}
		return true
	}

	for {
		targetURL := animeURL
		if currentEpURL != "" {
			targetURL = currentEpURL
			currentEpURL = ""
		} else if ep, ok := epMap[currentEp]; ok {
			targetURL = ep.URL
		}

		prefAudio := "latino"
		if forceSub {
			prefAudio = "sub"
		}

		ui.ClearScreen()
		posNote := ""
		if currentPos != "" && currentPos != "00:00:00" {
			posNote = " desde " + currentPos
		}
		ui.PrintInfo(fmt.Sprintf("Obteniendo transmisión para %s - Capítulo %d%s...", animeTitle, currentEp, posNote))

		embeds := prov.GetEmbedURLs(context.Background(), targetURL, prefAudio, currentEp)
		mediaTitle := fmt.Sprintf("%s - Capítulo %d", animeTitle, currentEp)

		resolveCtx, cancelResolve := context.WithCancel(context.Background())
		streamCh := extractors.ResolveStreamChannel(resolveCtx, embeds, 6)

		playbackOK := false
		attemptedAny := false
		finalPos := currentPos
		finalExit := 0

		for src := range streamCh {
			attemptedAny = true
			backendName := strings.ToUpper(string(pl.Backend))
			if backendName == "" {
				backendName = "MPV"
			}
			ui.PrintInfo(fmt.Sprintf("Iniciando reproducción con %s (%s)...", backendName, src.ServerName))

			res, err := pl.Play(src.StreamURL, mediaTitle, currentPos, src.Referer)
			if err != nil {
				ui.PrintError(err.Error())
				break
			}
			finalPos = res.LastPos
			finalExit = res.ExitCode

			if res.ExitCode != 0 && res.Elapsed < 4 {
				ui.PrintWarn(fmt.Sprintf("El servidor '%s' falló al reproducir. Probando servidor alternativo...", src.ServerName))
				continue
			}
			playbackOK = true
			break
		}
		cancelResolve()

		if !playbackOK {
			if !attemptedAny {
				ui.PrintError(fmt.Sprintf("No se encontró una fuente activa para el capítulo %d.", currentEp))
			} else {
				ui.PrintError(fmt.Sprintf("No se pudo reproducir el capítulo %d con ninguno de los servidores.", currentEp))
			}

			actIdx := ui.Select([]ui.SelectItem{
				{Display: "🔄 Reintentar este capítulo", SearchText: "reintentar"},
				{Display: "📋 Cambiar capítulo", SearchText: "cambiar capitulo"},
				{Display: "🔍 Buscar otro anime", SearchText: "buscar otro"},
				{Display: "❌ Salir", SearchText: "salir"},
			}, "Anime-CMD › Error de reproducción", fmt.Sprintf("%s • ENTER: Aceptar • ESC: Volver", shortTitle))

			switch actIdx {
			case -1:
				return "BACK"
			case 0:
				continue
			case 1:
				pickEpisode()
				continue
			case 2:
				return "SEARCH"
			default:
				fmt.Println("¡Hasta la próxima!")
				return "EXIT"
			}
		}

		// Guardar progreso solo tras reproducción exitosa; avanzar si se terminó
		savedEp := currentEp
		savedPos := finalPos
		if savedPos == "" {
			savedPos = "00:00:00"
		}
		isFinished := finalExit == 0 && pl.IsEpisodeFinished(savedPos)
		if isFinished {
			if len(epMap) == 0 || epMap[currentEp+1].URL != "" {
				savedEp = currentEp + 1
			}
			savedPos = "00:00:00"
		}

		_ = store.SaveProgress(models.HistoryEntry{
			AnimeTitle:  animeTitle,
			URL:         animeURL,
			Provider:    providerID,
			LastEpisode: strconv.Itoa(savedEp),
			Progress:    savedPos,
			IsSecret:    secretMode || providerID == "secret",
		}, secretMode || providerID == "secret")

		// Menú posterior a la reproducción
		nextEp := currentEp + 1
		prevEp := currentEp - 1

		type postAction struct {
			item ui.SelectItem
			kind string
		}
		var actions []postAction
		if len(epMap) == 0 || epMap[nextEp].URL != "" {
			actions = append(actions, postAction{
				item: ui.SelectItem{Display: fmt.Sprintf("▶ Siguiente (Capítulo %d)", nextEp), SearchText: "siguiente"},
				kind: "NEXT",
			})
		}
		if !isFinished && savedPos != "00:00:00" {
			actions = append(actions, postAction{
				item: ui.SelectItem{Display: fmt.Sprintf("⏯ Continuar Capítulo %d (%s)", currentEp, savedPos), SearchText: "continuar"},
				kind: "CONT",
			})
		}
		if prevEp >= 1 {
			actions = append(actions, postAction{
				item: ui.SelectItem{Display: fmt.Sprintf("◀ Anterior (Capítulo %d)", prevEp), SearchText: "anterior"},
				kind: "PREV",
			})
		}
		actions = append(actions,
			postAction{item: ui.SelectItem{Display: fmt.Sprintf("🔄 Repetir Capítulo %d desde el inicio", currentEp), SearchText: "repetir"}, kind: "REPEAT"},
			postAction{item: ui.SelectItem{Display: "📋 Cambiar capítulo", SearchText: "cambiar"}, kind: "CHANGE"},
			postAction{item: ui.SelectItem{Display: "🔍 Buscar otro anime", SearchText: "buscar"}, kind: "SEARCH"},
			postAction{item: ui.SelectItem{Display: "❌ Salir", SearchText: "salir"}, kind: "EXIT"},
		)

		selItems := make([]ui.SelectItem, len(actions))
		for i, a := range actions {
			selItems[i] = a.item
		}

		statusHint := "Pausado en " + savedPos
		if isFinished {
			statusHint = "Capítulo completado"
		}
		actIdx := ui.Select(selItems, "Anime-CMD › Siguiente acción",
			fmt.Sprintf("%s Cap %d (%s) • ENTER: Elegir • ESC: Volver", shortTitle, currentEp, statusHint))
		if actIdx < 0 {
			return "BACK"
		}

		switch actions[actIdx].kind {
		case "NEXT":
			currentEp = nextEp
			currentPos = "00:00:00"
		case "CONT":
			currentPos = savedPos
		case "PREV":
			currentEp = prevEp
			currentPos = "00:00:00"
		case "REPEAT":
			currentPos = "00:00:00"
		case "CHANGE":
			pickEpisode()
		case "SEARCH":
			return "SEARCH"
		case "EXIT":
			fmt.Println("¡Hasta la próxima!")
			return "EXIT"
		}
	}
}
