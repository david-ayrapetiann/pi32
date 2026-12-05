param([string]$RepoName = "pi32", [string]$Tag = "v0.5.0")
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

$t = $env:GH_TOKEN
if (-not $t) { throw "GH_TOKEN is empty" }

$H = @{
  Authorization = "Bearer $t"
  "User-Agent"  = "pi32-publisher"
  Accept        = "application/vnd.github+json"
}

$me = Invoke-RestMethod -Uri "https://api.github.com/user" -Headers $H
$owner = $me.login
Write-Host "github user: $owner"

$exists = $true
try { Invoke-RestMethod -Uri "https://api.github.com/repos/$owner/$RepoName" -Headers $H | Out-Null }
catch { $exists = $false }

if (-not $exists) {
  $body = @{
    name        = $RepoName
    description = "pi32 - a minimal pi-like coding agent for 32-bit Windows 7. One exe, no runtime."
    private     = $false
    has_issues  = $true
  } | ConvertTo-Json
  Invoke-RestMethod -Method Post -Uri "https://api.github.com/user/repos" -Headers $H -Body $body | Out-Null
  Write-Host "repo created: $owner/$RepoName"
  Start-Sleep -Seconds 2
}

if (-not (Test-Path (Join-Path $PSScriptRoot ".git"))) {
  git init -q -b main 2>$null
  if ($LASTEXITCODE -ne 0) { git init -q }
  git symbolic-ref HEAD refs/heads/main 2>$null
}

git config user.name $owner
git config user.email "$owner@users.noreply.github.com"
git add -A
git commit -q -m "pi32 ${Tag} - skills, compaction, session tooling, json mode" 2>$null

$b64 = [Convert]::ToBase64String([Text.Encoding]::ASCII.GetBytes("x-access-token:$t"))
git -c "http.extraheader=AUTHORIZATION: basic $b64" push -q "https://github.com/$owner/$RepoName.git" HEAD:refs/heads/main

$relBody = @{
  tag_name         = $Tag
  target_commitish = "main"
  name             = "pi32 $($Tag.TrimStart('v')) (Windows 7 x86)"
  body             = "32-bit build, Go 1.20.14, single file.`n`nService whitelist enforced in the binary: only SysMain, WSearch, Spooler, RemoteRegistry, HomeGroup, Fax, TabletInputService and WMPNetworkSvc can be stopped or disabled. Registry writes to Services keys go through the same check, sc delete is always refused. Tests included. See README."
  draft            = $false
  prerelease       = $false
} | ConvertTo-Json

$rel = $null
try {
  $rel = Invoke-RestMethod -Method Post -Uri "https://api.github.com/repos/$owner/$RepoName/releases" -Headers $H -Body $relBody
  Write-Host "release created: $($rel.tag_name)"
} catch {
  $rel = Invoke-RestMethod -Uri "https://api.github.com/repos/$owner/$RepoName/releases/tags/$Tag" -Headers $H
  Write-Host "release existed: $($rel.tag_name)"
}

$out = Join-Path $PSScriptRoot "pi32.exe"
if (-not (Test-Path $out)) { throw "pi32.exe not found next to publish.ps1" }

$assets = (Invoke-RestMethod -Uri "https://api.github.com/repos/$owner/$RepoName/releases/$($rel.id)/assets" -Headers $H)
$old = $assets | Where-Object { $_.name -eq "pi32.exe" }
if ($old) {
  Invoke-RestMethod -Method Delete -Uri "https://api.github.com/repos/$owner/$RepoName/releases/assets/$($old.id)" -Headers $H | Out-Null
  Write-Host "replaced old asset"
}

$upload = ($rel.upload_url -replace "\{.*\}$", "") + "?name=pi32.exe"
Invoke-RestMethod -Method Post -Uri $upload -Headers $H -InFile $out -ContentType "application/octet-stream" | Out-Null
Write-Host "asset uploaded"

Write-Host ""
Write-Host "REPO     https://github.com/$owner/$RepoName"
Write-Host "RELEASE  https://github.com/$owner/$RepoName/releases/tag/$Tag"
Write-Host "DIRECT   https://github.com/$owner/$RepoName/releases/latest/download/pi32.exe"



