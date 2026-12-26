# Script de compilación nativa ultra-ligera en Go para Windows
$ErrorActionPreference = "Stop"
Write-Host "Compilando Anime-CMD (Go nativo ultra-ligero)..." -ForegroundColor Green

New-Item -ItemType Directory -Path "dist" -Force | Out-Null
go build -trimpath -ldflags="-s -w" -o dist/anime.exe ./cmd/anime

if (Test-Path "dist/anime.exe") {
    $sizeMb = [math]::Round((Get-Item "dist/anime.exe").Length / 1MB, 2)
    Write-Host "[OK] Compilacion completada en dist/anime.exe ($sizeMb MB)" -ForegroundColor Green
} else {
    Write-Host "[ERROR] No se encontro dist/anime.exe" -ForegroundColor Red
    exit 1
}
