param(
    [string]$Version = "0.1.1"
)

# Port Dock build script: test -> build single exe -> zip with README/LICENSE.
# Usage: powershell -ExecutionPolicy Bypass -File scripts\build.ps1 -Version 0.1.0
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
$Version = $Version.TrimStart('v', 'V')

Write-Host "==> go test ./..."
& go test ./...
if ($LASTEXITCODE -ne 0) { throw "go test failed" }

Write-Host "==> go build (windows/amd64, version $Version)"
$stage = Join-Path $root "dist\stage"
New-Item -ItemType Directory -Force -Path $stage | Out-Null

# Use .NET Process with an explicit command line to avoid Windows PowerShell 5.1
# native-argument quoting quirks (ldflags contains spaces).
$psi = New-Object System.Diagnostics.ProcessStartInfo
$psi.FileName = "go"
$psi.Arguments = 'build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=' + $Version + '" -o "dist\port-dock.exe" .'
$psi.WorkingDirectory = $root
$psi.UseShellExecute = $false
$psi.RedirectStandardOutput = $true
$psi.RedirectStandardError = $true
$p = [System.Diagnostics.Process]::Start($psi)
$stdout = $p.StandardOutput.ReadToEnd()
$stderr = $p.StandardError.ReadToEnd()
$p.WaitForExit()
if ($stdout) { Write-Host $stdout.TrimEnd() }
if ($stderr) { Write-Host $stderr.TrimEnd() }
if ($p.ExitCode -ne 0) { throw "go build failed" }

Copy-Item "dist\port-dock.exe" (Join-Path $stage "port-dock.exe") -Force
Copy-Item "README.md" (Join-Path $stage "README.md") -Force
Copy-Item "LICENSE" (Join-Path $stage "LICENSE") -Force
# user manual (Chinese filename resolved from disk to keep this script ASCII-safe)
$manual = Get-ChildItem "docs" -Filter "*.md" | Select-Object -First 1
if ($manual) { Copy-Item $manual.FullName (Join-Path $stage $manual.Name) -Force }
if (Test-Path "docs\assets") { Copy-Item "docs\assets" (Join-Path $stage "assets") -Recurse -Force }

$zip = Join-Path $root "dist\port-dock-$Version-windows-amd64.zip"
if (Test-Path $zip) { Remove-Item $zip -Force }
Compress-Archive -Path (Join-Path $stage "*") -DestinationPath $zip -CompressionLevel Optimal
Remove-Item $stage -Recurse -Force

$exe = Get-Item "dist\port-dock.exe"
$zipItem = Get-Item $zip
Write-Host ("exe: {0} bytes ({1:N2} MB)" -f $exe.Length, ($exe.Length / 1MB))
Write-Host ("zip: {0} bytes ({1:N2} MB) -> {2}" -f $zipItem.Length, ($zipItem.Length / 1MB), $zipItem.FullName)
