# PortEx Windows Uninstaller
# Removes portex.exe and removes from User PATH

$ErrorActionPreference = "Stop"

$installDir = "$env:LOCALAPPDATA\portex"

# Remove directory
if (Test-Path $installDir) {
    Remove-Item -Path $installDir -Recurse -Force -ErrorAction SilentlyContinue
    Write-Host "[OK] Removed directory: $installDir"
} else {
    Write-Host "[INFO] Directory '$installDir' not found."
}

# Clean User PATH
$userPath = [Environment]::GetEnvironmentVariable("PATH", [EnvironmentVariableTarget]::User)
if ($userPath) {
    $paths = $userPath -split ';' | Where-Object { $_ -ne "" -and $_ -ne $installDir }
    $newPath = $paths -join ';'
    [Environment]::SetEnvironmentVariable("PATH", $newPath, [EnvironmentVariableTarget]::User)
    Write-Host "[OK] Removed '$installDir' from User PATH."
}

Write-Host "`n[SUCCESS] PortEx uninstalled successfully."
