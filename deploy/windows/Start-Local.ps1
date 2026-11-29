param(
    [string]$LanAddress = '127.0.0.1',
    [ValidateRange(1024, 65535)][int]$HttpsPort = 8443,
    [string]$Caddy = (Join-Path $PSScriptRoot 'caddy.exe')
)

$ErrorActionPreference = 'Stop'
$ip = $null
if (![Net.IPAddress]::TryParse($LanAddress, [ref]$ip) -or
    $ip.AddressFamily -ne [Net.Sockets.AddressFamily]::InterNetwork -or
    $LanAddress -eq '0.0.0.0' -or $LanAddress -eq '255.255.255.255' -or $HttpsPort -eq 8080) {
    throw 'Specify a concrete local IPv4 address and an HTTPS port other than 8080.'
}
if (!$env:DISCORD_CLIENT_ID -or !$env:DISCORD_CLIENT_SECRET) {
    throw 'Set DISCORD_CLIENT_ID and DISCORD_CLIENT_SECRET in this PowerShell session.'
}
$server = Join-Path $PSScriptRoot 'mute-sync-server.exe'
$config = Join-Path $PSScriptRoot 'Caddyfile.local'
foreach ($file in @($Caddy, $server, $config)) {
    if (!(Test-Path -LiteralPath $file -PathType Leaf)) { throw "Missing file: $file" }
}
$env:MUTE_ORIGIN = "https://${LanAddress}:$HttpsPort"
$env:MUTE_TLS_BIND = $LanAddress
$env:MUTE_LISTEN = '127.0.0.1:8080'
$env:MUTE_DB = Join-Path $PSScriptRoot 'mute.sqlite'
Write-Host "Dashboard: $env:MUTE_ORIGIN"
Write-Host "Register this callback in Discord: $env:MUTE_ORIGIN/oauth/callback"
Write-Host 'Use the trusted Caddy local CA on each test device. Press Ctrl+C to stop.'

& $Caddy validate --config $config --adapter caddyfile
if ($LASTEXITCODE -ne 0) { throw 'Caddy configuration failed validation.' }
$backend = Start-Process -FilePath $server -WorkingDirectory $PSScriptRoot -PassThru -NoNewWindow
try {
    Start-Sleep -Milliseconds 400
    if ($backend.HasExited) { throw "Backend stopped with exit code $($backend.ExitCode)." }
    & $Caddy run --config $config --adapter caddyfile
    if ($LASTEXITCODE -ne 0) { throw 'Caddy failed to start.' }
} finally {
    if (!$backend.HasExited) { Stop-Process -Id $backend.Id }
}
