<div align="center">

# 🎬 Anime-CMD v2.0.0

**Buscá y mirá anime directamente en tu terminal: binario nativo en Go (`~7.5 MB`), arranque instantáneo (`< 0.03s`), sin anuncios y con Audio Latino prioritario.**

[![Release](https://img.shields.io/github/v/release/HugoAleOlguin/Anime-CMD?color=blue&label=Versi%C3%B3n)](https://github.com/HugoAleOlguin/Anime-CMD/releases/latest)
[![Platform](https://img.shields.io/badge/Plataforma-Windows%20%7C%20Linux%20%7C%20macOS-green.svg)]()
[![License: MIT](https://img.shields.io/badge/Licencia-MIT-orange.svg)](LICENSE)

<br/>

[**📥 Descargar anime.exe para Windows (v2.0.0 — 7.5 MB)**](https://github.com/HugoAleOlguin/Anime-CMD/releases/latest/download/anime.exe)  
*(Un solo ejecutable nativo: no requiere Python, ni `fzf.exe`, ni configuraciones)*

</div>

---

## 📸 Capturas

| Inicio & Continuar | Resultados en `<1s` |
| :---: | :---: |
| ![Inicio](assets/screenshots/1.png) | ![Resultados](assets/screenshots/2.png) |

| Selector de capítulos | Reproducción en MPV |
| :---: | :---: |
| ![Capítulos](assets/screenshots/3.png) | ![MPV](assets/screenshots/4.png) |

---

## ⚡ Instalación rápida en 1 solo comando

### 🪟 Windows

En **PowerShell**:
```powershell
irm is.gd/animecmd | iex
```

En **CMD (Símbolo del sistema)**:
```cmd
powershell "irm is.gd/animecmd | iex"
```
> Si tu PC ya tiene **MPV** o **VLC** instalado, el instalador descarga **solo `anime.exe` (~7.5 MB)** y termina en segundos. Si no tenés reproductor, descarga automáticamente la última versión portátil de MPV.

---

### 🐧 Linux / 🍎 macOS / 📱 Android (Termux)

En tu terminal:
```bash
curl -sL is.gd/animecmdsh | bash
```
*(Descarga el binario nativo correspondiente a tu arquitectura sin necesitar Python ni `pip`)*

---

## 🎮 Modo de uso

```bash
# Modo interactivo general (Audio Latino prioritario, búsqueda inteligente e historial)
anime

# Buscar un anime directamente (soporta alias como rezero, jjk, aot, hxh, demon slayer)
anime dragon ball
anime rezero
anime jujutsu kaisen

# Abrir el gestor de historial (ver, reanudar o borrar entradas)
anime -H

# Reanudar directamente el último anime donde lo dejaste
anime -r

# Priorizar subtitulado japonés [SUB] (también escribiendo "-s naruto" dentro del menú)
anime shingeki no kyojin -s

# Ver versión instalada y ayuda
anime --version
anime -c
```

---

## ⚡ ¿Por qué Anime-CMD v2.0.0?

- 🪶 **Ultra-Liviano y Nativo (Go):** Un único ejecutable de **~7.5 MB** con arranque en **~27 ms** (100x más rápido que v1.7), **sin Python** y **sin `fzf.exe`**.
- 🔊 **Audio Latino Prioritario (`[LAT]` / `[LAT+]`):** Muestra primero doblaje latino desde **Latanime** y **Anime Ninja**, con respaldo subtitulado (`[SUB]`) de **TioAnime**.
- 🚀 **Streaming Progresivo:** Búsquedas en **< 0.8s** y resolución concurrente que abre **MPV** o **VLC** apenas responde el primer servidor válido.
- 🧠 **Búsqueda Inteligente:** Reconoce abreviaturas y títulos sin puntuación (`rezero` → `Re:Zero`, `jjk`, `aot`, `hxh`, `dandadan`, `demon slayer`, etc.).
- 🕒 **Historial Confiable:** Retoma el minuto exacto, avanza al capítulo siguiente al terminar, no guarda fallos de servidores caídos y suma gestor interactivo (`h` / `-H`).
- 🧭 **Navegación TUI Integrada:** Selector interactivo Tokyo Night nativo con filtro en vivo, salto directo `⚡ Continuar Cap. XX`, `PgUp`/`PgDn`, breadcrumbs y retorno limpio con `ESC`.

---

## 🛠️ Controles de reproducción (MPV)

| Tecla | Acción |
| :---: | :--- |
| <kbd>Espacio</kbd> | Pausar / Reanudar |
| <kbd>→</kbd> / <kbd>←</kbd> | Adelantar / Retroceder 5 segundos |
| <kbd>↑</kbd> / <kbd>↓</kbd> | Adelantar / Retroceder 1 minuto |
| <kbd>f</kbd> | Pantalla completa |
| <kbd>9</kbd> / <kbd>0</kbd> | Bajar / Subir volumen |
| <kbd>q</kbd> | Salir del reproductor y volver al menú |

---

## 🗑️ Desinstalación limpia

- En **Windows (PowerShell)**:
  ```powershell
  Get-Process anime, mpv -EA SilentlyContinue | Stop-Process -Force; Remove-Item -Path "$HOME\.anime" -Recurse -Force -EA SilentlyContinue; $p=[Environment]::GetEnvironmentVariable("Path","User"); $np=($p -split ';' | ? { $_ -and $_ -ne "$HOME\.anime" -and $_ -ne "$env:USERPROFILE\.anime" }) -join ';'; [Environment]::SetEnvironmentVariable("Path",$np,"User")
  ```
- En **Linux / macOS**:
  ```bash
  rm -rf ~/.anime ~/.local/bin/anime /usr/local/bin/anime
  ```

---

## 📄 Licencia

Distribuido bajo la Licencia MIT. Consulta `LICENSE` para más información.
