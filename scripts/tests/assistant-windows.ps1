param($Source,$TestRoot,$Site)
$ErrorActionPreference='Stop'
$env:USERPROFILE=$TestRoot
$env:LOCALAPPDATA=$TestRoot
$env:ProgramFiles=$TestRoot
$env:PROCESSOR_ARCHITEW6432=''
$env:PROCESSOR_ARCHITECTURE='AMD64'
function Get-Item($LiteralPath,$ErrorAction) {
    if ($global:broken) { $exe = 'other' }
    elseif ($global:cc -and $LiteralPath -match 'ROOT\\ccswitch') { $exe = 'cc-switch' }
    elseif ($global:mag -and $LiteralPath -match 'ROOT\\magpie') { $exe = 'magpie' }
    else { return }
    $item = [pscustomobject]@{Path = '"C:\Files\' + $exe + '.exe" "%1"'}
    $item | Add-Member -MemberType ScriptMethod -Name GetValue -Value { $this.Path }
    return $item
}
function Test-Path($LiteralPath,$PathType) {
    if ($LiteralPath -like '*.exe' -and $LiteralPath -like 'C:*') {return $true}
    return (($global:cc -and $LiteralPath -match 'ROOT\\ccswitch') -or ($global:mag -and $LiteralPath -match 'ROOT\\magpie'))
}
function Invoke-WebRequest($Uri,$OutFile,[switch]$UseBasicParsing,$TimeoutSec) {
    $global:downloads += $Uri
    [IO.File]::WriteAllText($OutFile,'fixture')
}
function Get-FileHash($Algorithm,$LiteralPath) { return @{Hash=$global:digest} }
function Start-Process($FilePath,[switch]$Wait) {
    $global:opened += $FilePath
    if ($Wait) { $global:cc=$true }
}
$global:opened=@()
$global:downloads=@()
$global:cc=$false
$global:mag=$false
if ((& $Source -Action check) -ne 'client=missing') {throw 'empty'}
$global:mag=$true
& $Source -Action start
if ($global:opened[-1] -ne "$Site/setup-assistant?from=skill&client=magpie") {throw 'magpie'}
$global:cc=$true
& $Source -Action start
if ($global:opened[-1] -notmatch 'client=ccswitch$' -or $global:downloads.Count -ne 0) {throw 'priority'}
$global:mag=$false
$global:cc=$false
$global:digest='bad'
try { & $Source -Action start; throw 'accepted bad digest' } catch { if ($_.Exception.Message -notlike '*github.com*') {throw} }
if ($global:opened.Count -ne 2) {throw 'unverified package executed'}
$global:digest='e02dcbd7bdc820192f054edbd049ef1facf28a4549e18eda3cd0623d4680b193'
& $Source -Action start
if ($global:downloads[-1] -notmatch 'Windows.msi$' -or $global:opened.Count -ne 4) {throw 'AMD64'}
$global:cc=$false
$env:PROCESSOR_ARCHITECTURE='ARM64'
$global:digest='6cccd9d550c606a131c43685ff2af0a1b2600ae0e77e8609780c4c1eab01439c'
& $Source -Action start
if ($global:downloads[-1] -notmatch 'Windows-arm64.msi$' -or $global:opened.Count -ne 6) {throw 'ARM64'}
$global:broken=$true
try { & $Source -Action start; throw 'accepted wrong handler' } catch { if ($_.Exception.Message -notlike '*协议*') {throw} }
Write-Output 'Windows simulations passed'
