# Script de compilación local ultra-ligera para Windows
$ErrorActionPreference = "Stop"
Write-Host "Compilando Anime-CMD a binario autonomo ligero anime.exe..." -ForegroundColor Green

$pyCmd = $null
if (Get-Command python -ErrorAction SilentlyContinue) {
    $pyCmd = @("python")
} elseif (Get-Command py -ErrorAction SilentlyContinue) {
    $pyCmd = @("py", "-3.13")
} else {
    Write-Host "[ERROR] No se encontro Python ni py.exe en el PATH." -ForegroundColor Red
    exit 1
}

if ($pyCmd.Length -eq 2) {
    & $pyCmd[0] $pyCmd[1] -m PyInstaller --clean --noconfirm build/anime.spec
} else {
    & $pyCmd[0] -m PyInstaller --clean --noconfirm build/anime.spec
}

if (Test-Path "dist/anime.exe") {
    $sizeMb = [math]::Round((Get-Item "dist/anime.exe").Length / 1MB, 2)
    Write-Host "[OK] Compilacion completada con exito en dist/anime.exe ($sizeMb MB)" -ForegroundColor Green
} else {
    Write-Host "[ERROR] No se encontro dist/anime.exe" -ForegroundColor Red
    exit 1
}
