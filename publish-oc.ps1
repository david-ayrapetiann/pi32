$ErrorActionPreference = "Stop"
$p = Join-Path $env:USERPROFILE ".config\openchamber\github-auth.json"
$j = Get-Content $p -Raw | ConvertFrom-Json
$cred = $j.credentials | Where-Object { $_.status -eq "valid" } | Select-Object -First 1
if (-not $cred) { throw "no valid github credential in openchamber" }
Write-Host ("scope: " + $cred.scope)
Write-Host ("account: " + $cred.providerUserId)
$env:GH_TOKEN = $cred.accessToken
& (Join-Path $PSScriptRoot "publish.ps1")
