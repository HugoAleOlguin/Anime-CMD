package ui

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"
)

type SelectItem struct {
	Display    string
	SearchText string
	Value      string
	IsHeader   bool
}

var reANSI = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripANSI(s string) string {
	return reANSI.ReplaceAllString(s, "")
}

// truncateANSI cuts a string with ANSI codes to at most maxCols visible runes and resets formatting.
func truncateANSI(s string, maxCols int) string {
	if maxCols <= 0 {
		return ""
	}
	var out strings.Builder
	vis := 0
	inEsc := false
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			inEsc = true
			out.WriteByte(s[i])
			i++
			continue
		}
		if inEsc {
			out.WriteByte(s[i])
			if (s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= 'a' && s[i] <= 'z') {
				inEsc = false
			}
			i++
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		if vis+1 > maxCols {
			if maxCols >= 1 {
				out.WriteString("…")
			}
			out.WriteString(Reset)
			return out.String()
		}
		out.WriteRune(r)
		vis++
		i += sz
	}
	return out.String()
}

func fuzzyMatch(text, query string) bool {
	if query == "" {
		return true
	}
	tl := strings.ToLower(text)
	for _, token := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(tl, token) {
			return false
		}
	}
	return true
}

// Select opens a built-in native Tokyo Night interactive fuzzy selector (zero fzf.exe dependency).
// Returns the original index in items, or -1 if cancelled with ESC/Ctrl+C.
func Select(items []SelectItem, title, header string) int {
	if len(items) == 0 {
		return -1
	}

	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return fallbackSelect(items, title, header)
	}

	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return fallbackSelect(items, title, header)
	}
	defer func() {
		_ = term.Restore(fd, oldState)
		fmt.Print("\033[?25h") // Restaurar cursor
	}()

	filter := ""
	cursor := 0
	offset := 0

	buildFiltered := func(q string) []int {
		var idxs []int
		for i, it := range items {
			if it.IsHeader {
				if q == "" {
					idxs = append(idxs, i)
				}
				continue
			}
			searchBase := it.SearchText
			if searchBase == "" {
				searchBase = stripANSI(it.Display)
			}
			if fuzzyMatch(searchBase, q) {
				idxs = append(idxs, i)
			}
		}
		return idxs
	}

	filtered := buildFiltered("")
	moveToValid := func(dir int) {
		if len(filtered) == 0 {
			cursor = 0
			return
		}
		if cursor < 0 {
			cursor = len(filtered) - 1
		}
		if cursor >= len(filtered) {
			cursor = 0
		}
		for tries := 0; tries < len(filtered); tries++ {
			if !items[filtered[cursor]].IsHeader {
				return
			}
			cursor += dir
			if cursor < 0 {
				cursor = len(filtered) - 1
			} else if cursor >= len(filtered) {
				cursor = 0
			}
		}
	}
	moveToValid(1)

	selectableCount := func(idxs []int) int {
		n := 0
		for _, idx := range idxs {
			if !items[idx].IsHeader {
				n++
			}
		}
		return n
	}

	totalSelectable := selectableCount(filtered)

	render := func() {
		w, h, err := term.GetSize(int(os.Stdout.Fd()))
		if err != nil || w < 40 {
			w = 90
		}
		if err != nil || h < 14 {
			h = 24
		}
		boxW := w - 2
		if boxW > 116 {
			boxW = 116
		}
		innerW := boxW - 2
		listRows := h - 8
		if listRows < 6 {
			listRows = 6
		}
		if listRows > 22 {
			listRows = 22
		}

		if cursor < offset {
			offset = cursor
		}
		if cursor >= offset+listRows {
			offset = cursor - listRows + 1
		}
		if offset < 0 {
			offset = 0
		}

		var b strings.Builder
		b.WriteString("\033[?25l\033[2J\033[H")

		// Borde superior con breadcrumb
		label := " " + title + " "
		if title == "" {
			label = " Anime-CMD "
		}
		dashes := innerW - runeLen(label) - 1
		if dashes < 1 {
			dashes = 1
		}
		b.WriteString(fmt.Sprintf(" %s╭─%s%s%s%s%s╮%s\r\n",
			Gray, Purple+Bold, label, Reset+Gray, strings.Repeat("─", dashes), Gray, Reset))

		// Línea de header (ayuda rápida)
		hdrTxt := truncateRunes(header, innerW-2)
		b.WriteString(fmt.Sprintf(" %s│%s %s%s%s%s %s│%s\r\n",
			Gray, Reset, Green, hdrTxt, Reset, padRight(runeLen(hdrTxt), innerW-2), Gray, Reset))

		// Barra de filtro interactivo + contador
		curSel := selectableCount(filtered)
		countTxt := fmt.Sprintf("%d/%d", curSel, totalSelectable)
		promptPrefix := "❯ "
		maxFilter := innerW - 2 - runeLen(promptPrefix) - runeLen(countTxt) - 3
		dispFilter := filter
		if runeLen(dispFilter) > maxFilter && maxFilter > 3 {
			r := []rune(dispFilter)
			dispFilter = "…" + string(r[len(r)-(maxFilter-1):])
		}
		used := runeLen(promptPrefix) + runeLen(dispFilter) + 1 + runeLen(countTxt)
		gap := innerW - 2 - used
		if gap < 1 {
			gap = 1
		}
		b.WriteString(fmt.Sprintf(" %s│%s %s%s%s%s%s%s█%s%s%s%s%s %s│%s\r\n",
			Gray, Reset,
			Purple+Bold, promptPrefix, Reset,
			White, dispFilter, Cyan, Reset,
			strings.Repeat(" ", gap),
			Blue, countTxt, Reset,
			Gray, Reset))

		// Separador
		b.WriteString(fmt.Sprintf(" %s├%s┤%s\r\n", Gray, strings.Repeat("─", innerW), Reset))

		// Filas visibles
		for row := 0; row < listRows; row++ {
			idxPos := offset + row
			if idxPos >= len(filtered) {
				if row == 0 && len(filtered) == 0 {
					msg := "  Sin coincidencias para '" + filter + "' (Backspace para borrar)"
					msg = truncateRunes(msg, innerW-2)
					b.WriteString(fmt.Sprintf(" %s│%s %s%s%s%s %s│%s\r\n",
						Gray, Reset, Orange, msg, Reset, padRight(runeLen(msg), innerW-2), Gray, Reset))
				} else {
					b.WriteString(fmt.Sprintf(" %s│%s%s%s│%s\r\n", Gray, Reset, strings.Repeat(" ", innerW), Gray, Reset))
				}
				continue
			}

			it := items[filtered[idxPos]]
			isSel := idxPos == cursor && !it.IsHeader
			prefix := "   "
			if isSel {
				prefix = Cyan + " ▶ " + Reset
			} else if it.IsHeader {
				prefix = " "
			}

			prefixVis := 3
			if it.IsHeader {
				prefixVis = 1
			}
			maxDisp := innerW - prefixVis - 1
			disp := truncateANSI(it.Display, maxDisp)
			visLen := runeLen(stripANSI(disp))
			pad := padRight(prefixVis+visLen, innerW)

			if isSel {
				// Re-aplicar fondo de selección tras cada Reset interno
				styledDisp := strings.ReplaceAll(disp, Reset, Reset+SelBG)
				b.WriteString(fmt.Sprintf(" %s│%s%s%s%s%s%s%s%s│%s\r\n",
					Gray, Reset, SelBG, Cyan+" ▶ "+SelBG, styledDisp, SelBG, pad, Reset, Gray, Reset))
			} else {
				b.WriteString(fmt.Sprintf(" %s│%s%s%s%s%s│%s\r\n",
					Gray, Reset, prefix, disp, pad, Gray, Reset))
			}
		}

		// Borde inferior
		b.WriteString(fmt.Sprintf(" %s╰%s╯%s\r\n", Gray, strings.Repeat("─", innerW), Reset))
		fmt.Print(b.String())
	}

	buf := make([]byte, 32)
	for {
		render()
		n, err := os.Stdin.Read(buf)
		if err != nil || n == 0 {
			return -1
		}

		// Secuencias de escape (flechas, PgUp, PgDn, Shift+Tab, ESC solo)
		if buf[0] == 0x1b {
			if n == 1 {
				return -1 // ESC presionado
			}
			seq := string(buf[:n])
			switch {
			case strings.HasPrefix(seq, "\x1b[A"), strings.HasPrefix(seq, "\x1bOA"): // Arriba
				cursor--
				moveToValid(-1)
			case strings.HasPrefix(seq, "\x1b[B"), strings.HasPrefix(seq, "\x1bOB"): // Abajo
				cursor++
				moveToValid(1)
			case strings.HasPrefix(seq, "\x1b[Z"): // Shift+TAB
				cursor--
				moveToValid(-1)
			case strings.HasPrefix(seq, "\x1b[5~"): // PgUp
				if len(filtered) > 0 {
					cursor -= 10
					if cursor < 0 {
						cursor = 0
					}
					moveToValid(1)
				}
			case strings.HasPrefix(seq, "\x1b[6~"): // PgDn
				if len(filtered) > 0 {
					cursor += 10
					if cursor >= len(filtered) {
						cursor = len(filtered) - 1
					}
					moveToValid(-1)
				}
			case strings.HasPrefix(seq, "\x1b[H"), strings.HasPrefix(seq, "\x1b[1~"): // Home
				cursor = 0
				moveToValid(1)
			case strings.HasPrefix(seq, "\x1b[F"), strings.HasPrefix(seq, "\x1b[4~"): // End
				if len(filtered) > 0 {
					cursor = len(filtered) - 1
					moveToValid(-1)
				}
			}
			continue
		}

		b0 := buf[0]
		switch b0 {
		case 0x03: // Ctrl+C
			return -1
		case 0x0d, 0x0a: // ENTER
			if len(filtered) > 0 && cursor >= 0 && cursor < len(filtered) {
				chosen := filtered[cursor]
				if !items[chosen].IsHeader {
					return chosen
				}
			}
		case 0x09, 0x0e: // TAB / Ctrl+N
			cursor++
			moveToValid(1)
		case 0x0b, 0x10: // Ctrl+K / Ctrl+P
			cursor--
			moveToValid(-1)
		case 0x15: // Ctrl+U: limpiar filtro
			filter = ""
			filtered = buildFiltered("")
			cursor, offset = 0, 0
			moveToValid(1)
		case 0x08, 0x7f: // Backspace
			if len(filter) > 0 {
				r := []rune(filter)
				filter = string(r[:len(r)-1])
				filtered = buildFiltered(filter)
				cursor, offset = 0, 0
				moveToValid(1)
			}
		default:
			// Texto imprimible UTF-8 para filtrar en vivo
			chunk := string(buf[:n])
			added := false
			for _, r := range chunk {
				if r >= 0x20 && r != 0x7f {
					filter += string(r)
					added = true
				}
			}
			if added {
				filtered = buildFiltered(filter)
				cursor, offset = 0, 0
				moveToValid(1)
			}
		}
	}
}

func fallbackSelect(items []SelectItem, title, header string) int {
	if title != "" {
		fmt.Printf("\n--- %s ---\n", title)
	}
	if header != "" {
		fmt.Println(header)
	}
	var valid []int
	for i, it := range items {
		if it.IsHeader {
			fmt.Printf("\n  %s\n", it.Display)
			continue
		}
		valid = append(valid, i)
		fmt.Printf("  [%d] %s\n", len(valid), it.Display)
	}
	fmt.Println("  [0] Cancelar / Volver")
	fmt.Print("Elige una opción: ")
	sc := bufio.NewScanner(os.Stdin)
	if !sc.Scan() {
		return -1
	}
	choice := strings.TrimSpace(sc.Text())
	n, err := strconv.Atoi(choice)
	if err != nil || n <= 0 || n > len(valid) {
		return -1
	}
	return valid[n-1]
}
