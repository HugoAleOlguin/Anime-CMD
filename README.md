<div align="center">

# 🎬 Anime-CMD v1.8.0

**Buscá y mirá anime directamente en tu terminal, ultra-rápido, sin anuncios y con prioridad en Audio Latino.**

[![Release](https://img.shields.io/github/v/release/HugoAleOlguin/Anime-CMD?color=blue&label=Versi%C3%B3n)](https://github.com/HugoAleOlguin/Anime-CMD/releases/latest)
[![Platform](https://img.shields.io/badge/Plataforma-Windows%20%7C%20Linux%20%7C%20macOS-green.svg)]()
[![License: MIT](https://img.shields.io/badge/Licencia-MIT-orange.svg)](LICENSE)

<br/>

[**📥 Descargar anime.exe para Windows (v1.8.0 — 10.4 MB)**](https://github.com/HugoAleOlguin/Anime-CMD/releases/latest/download/anime.exe)  
*(Ejecutable independiente liviano listo para usar, no requiere Python ni configuraciones)*

</div>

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

---

### 🐧 Linux / 🍎 macOS / 📱 Android (Termux)

En tu terminal:
```bash
curl -sL is.gd/animecmdsh | bash
```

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

# Priorizar versiones subtituladas en japonés [SUB] (también funciona escribiendo "-s naruto" dentro del menú)
anime shingeki no kyojin -s

# Ver versión instalada y ayuda
anime --version
anime -c
```

---

## ⚡ ¿Por qué Anime-CMD v1.8.0?

- 🔊 **Audio Latino Prioritario (`[LAT]` / `[LAT+]`):** Muestra primero doblaje latino desde **Latanime** y **Anime Ninja**, con respaldo subtitulado (`[SUB]`) de **TioAnime**.
- 🚀 **Ultra-Rápido y Liviano:** Búsquedas en **< 0.8s**, resolución progresiva de streams (abre MPV apenas responde el primer servidor válido) y binario ligero de **~10.4 MB** sin dependencias pesadas.
- 🧠 **Búsqueda Inteligente:** Reconoce abreviaturas y títulos sin puntuación (`rezero` → `Re:Zero`, `jjk`, `aot`, `hxh`, `dandadan`, `demon slayer`, etc.).
- 🕒 **Historial Confiable:** Retoma el minuto exacto, avanza automáticamente al capítulo siguiente cuando terminás uno, no ensucia el historial si un servidor falla y tiene gestor interactivo (`h` / `-H`).
- 🧭 **Navegación Fluida:** Atajo directo `⚡ Continuar Cap. XX`, `PgUp`/`PgDn` para listas largas, breadcrumbs y retorno limpio con `ESC` en todos los menús.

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

Si en algún momento querés borrarlo por completo sin dejar ningún rastro en tu sistema:

- En **Windows (PowerShell)**:
  ```powershell
  Get-Process anime, mpv -EA SilentlyContinue | Stop-Process -Force; Remove-Item -Path "$HOME\.anime" -Recurse -Force -EA SilentlyContinue; $p=[Environment]::GetEnvironmentVariable("Path","User"); $np=($p -split ';' | ? { $_ -and $_ -ne "$HOME\.anime" -and $_ -ne "$env:USERPROFILE\.anime" }) -join ';'; [Environment]::SetEnvironmentVariable("Path",$np,"User")
  ```
  *(O si tenés el archivo del proyecto, simplemente hacé doble clic en `uninstall.bat`)*

- En **Linux / macOS**:
  ```bash
  rm -rf ~/.anime ~/.local/bin/anime /usr/local/bin/anime
  ```

---

## 📄 Licencia

Distribuido bajo la Licencia MIT. Consulta `LICENSE` para más información.
