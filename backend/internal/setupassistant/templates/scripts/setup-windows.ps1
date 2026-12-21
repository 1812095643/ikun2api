param([ValidateSet('start','check')][string]$Action = 'start')
$ErrorActionPreference = 'Stop'
function Test-SetupDesktopClient([string]$Scheme, [string[]]$Paths) {
    $handler = Get-Item -LiteralPath "Registry::HKEY_CLASSES_ROOT\$Scheme\shell\open\command" -ErrorAction SilentlyContinue
    if ($handler) {
        $command = [Environment]::ExpandEnvironmentVariables([string]$handler.GetValue(''))
        $exe = if ($command -match '^\s*"([^"]+\.exe)"') { $Matches[1] }
               elseif ($command -match '^\s*(\S+\.exe)\s') { $Matches[1] }
        if ($exe -and $exe -match '^[a-z]:\\' -and (Test-Path -LiteralPath $exe -PathType Leaf)) {
            $expected = if ($Scheme -eq 'ccswitch') { '^cc[ -]?switch\.exe$' } else { '^magpie\.exe$' }
            if (($exe -split '\\')[-1] -notmatch $expected) { throw '协议关联到其他应用，请先修复。' }
            return $true
        }
        throw '客户端协议注册已失效，请从官方渠道修复安装。'
    }
    foreach ($root in @($env:ProgramFiles, ${env:ProgramFiles(x86)}, $env:LOCALAPPDATA, "$env:LOCALAPPDATA\Programs")) {
        if (!$root) { continue }
        foreach ($path in $Paths) {
            if (Test-Path -LiteralPath (Join-Path $root $path) -PathType Leaf) { return $true }
        }
    }
    return $false
}
$client = 'missing'
if (Test-SetupDesktopClient 'ccswitch' @('CC Switch\cc-switch.exe','CC Switch\CC Switch.exe','CC-Switch\cc-switch.exe')) {
    $client = 'ccswitch'
} elseif (Test-SetupDesktopClient 'magpie' @('magpie\magpie.exe')) {
    $client = 'magpie'
}
Write-Output "client=$client"
if ($Action -eq 'check') { return }
if ($client -eq 'missing') {
    $arch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    switch ($arch) {
        'ARM64' { $suffix = '-arm64'; $digest = '6cccd9d550c606a131c43685ff2af0a1b2600ae0e77e8609780c4c1eab01439c' }
        'AMD64' { $suffix = ''; $digest = 'e02dcbd7bdc820192f054edbd049ef1facf28a4549e18eda3cd0623d4680b193' }
        default { throw '无法识别 Windows 架构，请使用 CC Switch 官方下载页面。' }
    }
    $url = "https://github.com/farion1231/cc-switch/releases/download/v4.0.59/CC-Switch-v4.0.59-Windows$suffix.msi"
    $folder = Join-Path $env:USERPROFILE ('Downloads\CC-Switch-' + [guid]::NewGuid().ToString('N'))
    [void][IO.Directory]::CreateDirectory($folder)
    $file = Join-Path $folder 'CC-Switch.msi'
    try {
        [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
        Invoke-WebRequest -Uri $url -OutFile $file -UseBasicParsing -TimeoutSec 300
        if ((Get-FileHash -Algorithm SHA256 -LiteralPath $file).Hash -ne $digest) { throw 'SHA256' }
    } catch {
        Remove-Item -LiteralPath $file -ErrorAction SilentlyContinue
        throw '下载或校验失败，请从 https://github.com/farion1231/cc-switch/releases/latest 安装后再运行。'
    }
    Start-Process -FilePath $file -Wait
    if (!(Test-SetupDesktopClient 'ccswitch' @('CC Switch\cc-switch.exe','CC Switch\CC Switch.exe','CC-Switch\cc-switch.exe'))) {
        throw '尚未检测到 CC Switch，请确认安装后再继续。'
    }
    $client = 'ccswitch'
}
Start-Process -FilePath "@@START@@&client=$client"
