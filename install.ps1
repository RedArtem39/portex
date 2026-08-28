# PortEx Windows Installer
# Installs portex.exe into %LOCALAPPDATA%\portex and registers in User PATH

$ErrorActionPreference = "Stop"

$installDir = "$env:LOCALAPPDATA\portex"
$targetExe = Join-Path $installDir "portex.exe"
$sourceExe = Join-Path $PSScriptRoot "portex.exe"

# If running locally from repository or release folder
if (Test-Path $sourceExe) {
    if (-not (Test-Path $installDir)) {
        New-Item -ItemType Directory -Path $installDir -Force | Out-Null
    }
    Copy-Item -Path $sourceExe -Destination $targetExe -Force
} else {
    # Download latest release binary from GitHub if installed via one-liner
    Write-Host "Downloading latest portex.exe from GitHub..."
    if (-not (Test-Path $installDir)) {
        New-Item -ItemType Directory -Path $installDir -Force | Out-Null
    }
    $downloadUrl = "https://github.com/RedArtem39/portex/releases/latest/download/portex.exe"
    Invoke-WebRequest -Uri $downloadUrl -OutFile $targetExe -UseBasicParsing
}

# Update User PATH
$userPath = [Environment]::GetEnvironmentVariable("PATH", [EnvironmentVariableTarget]::User)
$paths = $userPath -split ';' | Where-Object { $_ -ne "" }

if ($paths -notcontains $installDir) {
    $newPath = ($paths + $installDir) -join ';'
    [Environment]::SetEnvironmentVariable("PATH", $newPath, [EnvironmentVariableTarget]::User)
    $env:PATH = "$env:PATH;$installDir"
    Write-Host "[OK] Added '$installDir' to User PATH."
} else {
    Write-Host "[OK] '$installDir' is already in User PATH."
}

Write-Host "`n[SUCCESS] PortEx installed successfully to: $targetExe"
Write-Host "Restart your terminal and type: portex"
