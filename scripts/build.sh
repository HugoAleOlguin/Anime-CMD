#!/usr/bin/env bash
set -e
echo "Compilando Anime-CMD (Go nativo ultra-ligero)..."
mkdir -p dist
go build -trimpath -ldflags="-s -w" -o dist/anime ./cmd/anime
chmod +x dist/anime
echo "[OK] Compilación completada en dist/anime ($(du -h dist/anime | cut -f1))"
