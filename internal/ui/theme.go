package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/HugoAleOlguin/Anime-CMD/internal/config"
	"github.com/HugoAleOlguin/Anime-CMD/internal/models"
)

const (
	Reset  = "\033[0m"
	Bold   = "\033[1m"
	Dim    = "\033[2m"
	Cyan   = "\033[38;2;125;207;255m"
	Purple = "\033[38;2;187;154;247m"
	Blue   = "\033[38;2;122;162;247m"
	Orange = "\033[38;2;255;158;100m"
	Green  = "\033[38;2;158;206;106m"
	Red    = "\033[38;2;247;118;142m"
	Gray   = "\033[38;2;86;95;137m"
	White  = "\033[38;2;192;202;245m"
	SelBG  = "\033[48;2;45;63;118m"
)

func ProviderColor(id string) string {
	switch id {
	case "latanime":
		return Green
	case "veranime", "animeonline":
		return Orange
	case "tioanime":
		return Purple
	case "secret":
		return Red
	default:
		return White
	}
}

func ProviderDisplayName(id string) string {
	switch id {
	case "latanime":
		return "Latanime"
	case "veranime":
		return "Anime Ninja"
	case "tioanime":
		return "TioAnime"
	case "animeonline":
		return "AnimeOnline*"
	case "secret":
		return "Secret"
	default:
		if id == "" {
			return "?"
		}
		return id
	}
}

func ClearScreen() {
	fmt.Print("\033[2J\033[H")
}

func PrintError(msg string) { fmt.Printf("%s[ERROR]%s %s\n", Red, Reset, msg) }
func PrintInfo(msg string)  { fmt.Printf("%s[+]%s %s\n", Cyan, Reset, msg) }
func PrintWarn(msg string)  { fmt.Printf("%s[!]%s %s\n", Orange, Reset, msg) }

func PrintVersion() {
	fmt.Printf("Anime-CMD %sv%s%s %s•%s Motor Nativo Ultra-Ligero\n", Purple, config.Version, Reset, Gray, Reset)
}

func padRight(visibleLen, width int) string {
	if visibleLen >= width {
		return ""
	}
	return strings.Repeat(" ", width-visibleLen)
}

func runeLen(s string) int {
	return utf8.RuneCountInString(s)
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 3 {
		return string(r[:max])
	}
	return string(r[:max-3]) + "..."
}

func PrintUnifiedCard(entry *models.HistoryEntry) {
	const width = 68
	headerTitle := fmt.Sprintf("── ▶ ANIME-CMD v%s ", config.Version)
	dashCount := width - runeLen(headerTitle)
	if dashCount < 0 {
		dashCount = 0
	}
	borderTop := fmt.Sprintf("%s╭%s%s╮%s", Purple, headerTitle, strings.Repeat("─", dashCount), Reset)
	borderBot := fmt.Sprintf("%s╰%s╯%s", Purple, strings.Repeat("─", width), Reset)
	emptyLine := fmt.Sprintf("%s│%s│%s", Purple, strings.Repeat(" ", width), Reset)

	fmt.Println(borderTop)
	fmt.Println(emptyLine)

	l1 := "  Reproductor de anime para la terminal, rápido y sin anuncios."
	fmt.Printf("%s│%s%s%s%s%s%s│%s\n", Purple, Reset, White, l1, Reset, padRight(runeLen(l1), width), Purple, Reset)

	l2 := "  Audio latino prioritario, castellano y subtitulado en japonés."
	fmt.Printf("%s│%s%s%s%s%s%s│%s\n", Purple, Reset, Gray, l2, Reset, padRight(runeLen(l2), width), Purple, Reset)
	fmt.Println(emptyLine)

	if entry != nil {
		title := truncateRunes(entry.AnimeTitle, 46)
		lCont := fmt.Sprintf("  %s▶%s %sContinuar:%s %s%s%s", Cyan, Reset, Bold, Reset, White, title, Reset)
		lContRaw := fmt.Sprintf("  ▶ Continuar: %s", title)
		fmt.Printf("%s│%s%s%s%s│%s\n", Purple, Reset, lCont, padRight(runeLen(lContRaw), width), Purple, Reset)

		epPos := fmt.Sprintf("    Capítulo %s  •  %s", entry.LastEpisode, entry.Progress)
		fmt.Printf("%s│%s%s%s%s%s%s│%s\n", Purple, Reset, Gray, epPos, Reset, padRight(runeLen(epPos), width), Purple, Reset)
		fmt.Println(emptyLine)
	}

	actionLabel := "[Escribe] Buscar"
	if entry != nil {
		actionLabel = "[ENTER] Reanudar"
	}
	styled := fmt.Sprintf(
		"  %s•%s %s%s%s %s•%s %s[h] Historial%s %s•%s %s[-c] Ayuda%s %s•%s %s[Ctrl+C] Salir%s",
		Gray, Reset, Cyan, actionLabel, Reset,
		Gray, Reset, Green, Reset,
		Gray, Reset, Blue, Reset,
		Gray, Reset, Gray, Reset,
	)
	raw := fmt.Sprintf("  • %s • [h] Historial • [-c] Ayuda • [Ctrl+C] Salir", actionLabel)
	fmt.Printf("%s│%s%s%s%s│%s\n", Purple, Reset, styled, padRight(runeLen(raw), width), Purple, Reset)
	fmt.Println(borderBot)
	fmt.Println()
}

func PrintHelp() {
	fmt.Printf("\n    %s%sUso:%s %sanime [opciones] [búsqueda]%s\n\n", Cyan, Bold, Reset, White, Reset)
	fmt.Printf("    %s%sOpciones y Comandos:%s\n", Purple, Bold, Reset)
	fmt.Printf("      %s-s, --sub%s             Priorizar subtitulado japonés [SUB] (o '-s naruto' en el prompt)\n", Cyan, Reset)
	fmt.Printf("      %s-H, --history%s         Abrir gestor de historial (o escribir 'h' en el prompt)\n", Cyan, Reset)
	fmt.Printf("      %s-r, --resume%s          Reanudar directamente el último anime visto\n", Cyan, Reset)
	fmt.Printf("      %s-c, -h, --help%s        Ver todos los comandos y ayuda\n", Cyan, Reset)
	fmt.Printf("      %s-v, --version%s         Mostrar versión instalada\n\n", Cyan, Reset)
	fmt.Printf("    %s%sNavegación en Menús:%s\n", Purple, Bold, Reset)
	fmt.Printf("      %s•%s %s↑ / ↓ / TAB / PgUp / PgDn%s  Moverse o saltar páginas en listas largas.\n", Gray, Reset, Cyan, Reset)
	fmt.Printf("      %s•%s %sEscribir texto o número%s    Filtrar resultados o capítulos en vivo.\n", Gray, Reset, Cyan, Reset)
	fmt.Printf("      %s•%s %sENTER / ESC%s                Elegir opción o volver un nivel atrás.\n\n", Gray, Reset, Cyan, Reset)
	fmt.Printf("    %s%sMotor Nativo v%s:%s\n", Purple, Bold, config.Version, Reset)
	fmt.Printf("      %s•%s %sAudio Latino Prioritario:%s Latanime + Anime Ninja ([LAT] primero, [SUB] respaldo).\n", Gray, Reset, Green, Reset)
	fmt.Printf("      %s•%s %sCero Dependencias:%s Binario nativo ligero (~3 MB), sin Python ni fzf.exe.\n", Gray, Reset, Green, Reset)
	fmt.Printf("      %s•%s %sReproductor Flexible:%s Compatible con MPV y VLC.\n\n", Gray, Reset, Green, Reset)
}

func FormatAnimeItem(r models.AnimeResult) SelectItem {
	var tag string
	switch r.AudioType {
	case models.AudioLatino:
		tag = Green + "[LAT] " + Reset
	case models.AudioMulti:
		tag = Cyan + "[LAT+]" + Reset
	case models.AudioCastellano:
		tag = Blue + "[CAST]" + Reset
	default:
		tag = Orange + "[SUB] " + Reset
	}
	pLabel := fmt.Sprintf("● %-12s", r.ProviderName)
	display := fmt.Sprintf("%s %s│%s %s%s%s %s│%s %s%s%s",
		tag, Gray, Reset,
		ProviderColor(r.ProviderID), pLabel, Reset,
		Gray, Reset,
		Bold+White, r.Title, Reset,
	)
	return SelectItem{
		Display:    display,
		SearchText: fmt.Sprintf("%s %s %s", r.AudioType, r.ProviderName, r.Title),
		Value:      r.URL,
	}
}

func FormatEpisodeItem(ep models.EpisodeItem, watchedEp, watchedPos string) SelectItem {
	if ep.IsSeasonHeader {
		sName := strings.ToUpper(ep.Title)
		dashes := 44 - runeLen(sName)
		if dashes < 8 {
			dashes = 8
		}
		return SelectItem{
			Display:    fmt.Sprintf("%s%s🌸 ═══ [ %s ] %s%s", Purple, Bold, sName, strings.Repeat("═", dashes), Reset),
			SearchText: ep.Title,
			IsHeader:   true,
		}
	}

	badge := ""
	if b := ep.SeasonBadgePlain(); b != "" {
		col := Purple
		if b == "[PELI]" {
			col = Blue
		} else if b == "[OVA]" {
			col = Orange
		} else if b == "[ESP]" {
			col = Cyan
		}
		badge = col + b + Reset + " "
	}

	watchedBadge := ""
	if watchedEp != "" && watchedEp == ep.Number {
		if watchedPos != "" && watchedPos != "00:00:00" {
			watchedBadge = fmt.Sprintf("  %s%s★ [Último Visto • %s]%s", Green, Bold, watchedPos, Reset)
		} else {
			watchedBadge = fmt.Sprintf("  %s%s★ [Último Visto]%s", Green, Bold, Reset)
		}
	}

	dispTitle := ep.CleanDisplayTitle()
	padded := ep.PaddedNumber()
	display := fmt.Sprintf("%s%s%sCap. %s%s %s│%s %s%s%s%s",
		badge, Bold, White, padded, Reset,
		Gray, Reset,
		White, dispTitle, Reset,
		watchedBadge,
	)
	return SelectItem{
		Display:    display,
		SearchText: fmt.Sprintf("cap %s %s %s %s", ep.Number, padded, dispTitle, ep.Season),
		Value:      ep.Number,
	}
}

func FormatHistoryItem(e models.HistoryEntry) SelectItem {
	title := truncateRunes(e.AnimeTitle, 36)
	padTitle := title + padRight(runeLen(title), 36)
	pos := e.Progress
	if pos == "" || pos == "00:00:00" {
		pos = "Inicio"
	}
	provName := ProviderDisplayName(e.Provider)
	display := fmt.Sprintf("%s%s%s %s│%s %sCap. %-3s%s %s│%s %s%-8s%s %s│%s %s%s%s",
		Bold+White, padTitle, Reset,
		Gray, Reset,
		Green, e.LastEpisode, Reset,
		Gray, Reset,
		Gray, pos, Reset,
		Gray, Reset,
		ProviderColor(e.Provider), provName, Reset,
	)
	return SelectItem{
		Display:    display,
		SearchText: fmt.Sprintf("%s cap %s %s", e.AnimeTitle, e.LastEpisode, provName),
		Value:      e.URL,
	}
}
