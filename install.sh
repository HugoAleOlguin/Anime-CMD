#!/usr/bin/env bash
# ==============================================================================
# 🎬 Anime-CMD v2.0.0 - Instalador Ultra-Ligero para Linux / macOS / Termux
# Repositorio: https://github.com/HugoAleOlguin/Anime-CMD
# ==============================================================================

set -e

echo ""
echo -e "\033[0;36m==========================================================\033[0m"
echo -e "\033[0;32m      🎬 Instalador Ultra-Ligero de Anime-CMD v2.0.0      \033[0m"
echo -e "\033[0;36m==========================================================\033[0m"
echo ""

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

case "$ARCH" in
    x86_64|amd64) ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
    *) ARCH="amd64" ;;
esac

ASSET="anime-${OS}-${ARCH}"
URL="https://github.com/HugoAleOlguin/Anime-CMD/releases/latest/download/${ASSET}"

INSTALL_DIR="/usr/local/bin"
if [ ! -w "$INSTALL_DIR" ]; then
    INSTALL_DIR="$HOME/.local/bin"
    mkdir -p "$INSTALL_DIR"
fi

echo -e "\033[0;36m[1/2] 📥 Descargando binario nativo (${ASSET})...\033[0m"
curl -fsSL "$URL" -o "$INSTALL_DIR/anime"
chmod +x "$INSTALL_DIR/anime"
echo -e "  \033[0;32m[✔] Instalado en $INSTALL_DIR/anime (sin Python ni fzf)\033[0m"

echo -e "\033[0;36m[2/2] 🎥 Verificando reproductor (mpv / vlc)...\033[0m"
if command -v mpv &>/dev/null; then
    echo -e "  \033[0;32m[✔] mpv detectado.\033[0m"
elif command -v vlc &>/dev/null; then
    echo -e "  \033[0;32m[✔] vlc detectado.\033[0m"
else
    echo -e "  \033[0;33m[*] Instalando mpv...\033[0m"
    if [ -n "$PREFIX" ] && [[ "$PREFIX" == *com.termux* ]]; then
        pkg install -y mpv || true
    elif command -v apt-get &>/dev/null; then
        sudo apt-get update -y && sudo apt-get install -y mpv || true
    elif command -v pacman &>/dev/null; then
        sudo pacman -Sy --noconfirm mpv || true
    elif command -v dnf &>/dev/null; then
        sudo dnf install -y mpv || true
    elif command -v brew &>/dev/null; then
        brew install mpv || true
    fi
fi

if [ "$INSTALL_DIR" = "$HOME/.local/bin" ] && [[ ":$PATH:" != *":$INSTALL_DIR:"* ]]; then
    echo 'export PATH="$HOME/.local/bin:$PATH"' >> "$HOME/.bashrc"
    [ -f "$HOME/.zshrc" ] && echo 'export PATH="$HOME/.local/bin:$PATH"' >> "$HOME/.zshrc" 2>/dev/null || true
fi

echo ""
echo -e "\033[0;32m✨ ¡Anime-CMD v2.0.0 listo! Ejecutá: anime\033[0m"
echo ""
