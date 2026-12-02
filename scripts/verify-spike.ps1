# Native Windows first. Compatible with Windows PowerShell 5.1 and PowerShell 7.
[CmdletBinding()]
param(
    [string]$Evidence = "output/native-spike",
    [switch]$SkipBrowser
)
$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false)
$OutputEncoding = [Console]::OutputEncoding
$repoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $repoRoot
$records = New-Object System.Collections.Generic.List[object]
$evidencePath = [System.IO.Path]::GetFullPath((Join-Path $repoRoot $Evidence))
New-Item -ItemType Directory -Force -Path $evidencePath | Out-Null
$windowsHost = $env:OS -eq "Windows_NT"
$binary = Join-Path $repoRoot $(if ($windowsHost) { "bin/git-intent.exe" } else { "bin/git-intent" })
function Invoke-Check {
    param([string]$Name, [string]$Executable, [string[]]$ArgumentList)
    Get-Command $Executable -ErrorAction Stop | Out-Null
    $started = (Get-Date).ToUniversalTime().ToString("o")
    $log = Join-Path $evidencePath ($Name + ".txt")
    $previousPreference = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    try {
        & $Executable @ArgumentList *> $log
        $code = $LASTEXITCODE
    } finally { $ErrorActionPreference = $previousPreference }
    $records.Add([pscustomobject]@{name=$Name; argv=@($Executable)+$ArgumentList; started_at=$started; finished_at=(Get-Date).ToUniversalTime().ToString("o"); exit_code=$code; log=[IO.Path]::GetFileName($log)})
    if ($code -ne 0) { throw "$Name failed with exit $code. See $log" }
}
try {
    Invoke-Check "go-version" "go" @("version")
    Invoke-Check "git-version" "git" @("--version")
    Invoke-Check "tests" "go" @("test", "-count=1", "-v", "./...")
    Invoke-Check "vet" "go" @("vet", "./...")
    Invoke-Check "build" "go" @("build", "-o", $binary, "./cmd/git-intent")
    Invoke-Check "help" $binary @("--help")
    if (-not $SkipBrowser) {
        $npmCommand = if ($windowsHost) { "npm.cmd" } else { "npm" }
        Invoke-Check "browser-dependencies" $npmCommand @("ci", "--prefix", "demo")
        Invoke-Check "browser-install" $npmCommand @("--prefix", "demo", "run", "install-browser")
        $modulePath = Join-Path $repoRoot "demo/node_modules/playwright/index.mjs"
        Invoke-Check "history-browser" "node" @("demo/history.mjs", "--cli", $binary, "--evidence", (Join-Path $evidencePath "history"), "--playwright-module", $modulePath)
        Invoke-Check "conflict-browser" "node" @("demo/mcp-visual.mjs", "--cli", $binary, "--evidence", (Join-Path $evidencePath "conflicts"), "--playwright-module", $modulePath)
    }
    $sources = Get-ChildItem "cmd/git-intent" -File | ForEach-Object { [pscustomobject]@{path=$_.Name; sha256=(Get-FileHash -Algorithm SHA256 $_.FullName).Hash.ToLowerInvariant()} }
    [pscustomobject]@{os=[Environment]::OSVersion.VersionString; architecture=$env:PROCESSOR_ARCHITECTURE; powershell=$PSVersionTable.PSVersion.ToString(); native_windows=$windowsHost; browser_run=(-not $SkipBrowser); binary_sha256=(Get-FileHash -Algorithm SHA256 $binary).Hash.ToLowerInvariant(); sources=@($sources)} | ConvertTo-Json -Depth 8 | Set-Content -Encoding UTF8 (Join-Path $evidencePath "environment.json")
    Write-Host "Native spike checks passed. Evidence: $evidencePath"
    Write-Host "Automatic browser opening still needs an interactive desktop smoke test; this check uses --no-open."
} finally {
    @($records.ToArray()) | ConvertTo-Json -Depth 8 | Set-Content -Encoding UTF8 (Join-Path $evidencePath "checks.json")
    Pop-Location
}
