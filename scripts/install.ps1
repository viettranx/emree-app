# Installs the newest Emree - Local AI on Windows:  irm https://emree.app/install.ps1 | iex
# It fetches the installer from GitHub, checks it and starts it. No administrator is needed. Chats, settings and models are not touched.
& {
  $ErrorActionPreference = 'Stop'
  $ProgressPreference = 'SilentlyContinue' # the bar of old versions of PowerShell makes the download many times slower
  [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
  $vi = (Get-UICulture).Name -like 'vi*'
  function Say($a, $b) { if ($vi) { Write-Host $a } else { Write-Host $b } }
  $file = 'emree-local-ai-windows-x64-setup.exe'
  # On ARM the package is made for NVIDIA cards (RTX Spark). Other ARM computers run the x64 one.
  $arm = 'ARM64' -in $env:PROCESSOR_ARCHITECTURE, $env:PROCESSOR_ARCHITEW6432
  if ($arm -and (Test-Path "$env:SystemRoot\System32\nvml.dll")) { $file = 'emree-local-ai-windows-arm64-setup.exe' }
  $from = 'https://github.com/nextlevelbuilder/emree-app/releases/latest/download'
  if (-not [Environment]::Is64BitOperatingSystem) { Say 'Emree cần Windows 64-bit.' 'Emree needs 64-bit Windows.'; return }
  $work = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid())
  New-Item -ItemType Directory $work | Out-Null
  try {
    Say 'Đang tải Emree - Local AI…' 'Downloading Emree - Local AI…'
    Invoke-WebRequest -UseBasicParsing "$from/$file" -OutFile "$work\$file"
    Invoke-WebRequest -UseBasicParsing "$from/SHA256SUMS" -OutFile "$work\SHA256SUMS"
    $line = Get-Content "$work\SHA256SUMS" | Where-Object { $_ -match "\s\*?$([regex]::Escape($file))$" }
    if (-not $line -or ($line -split '\s+')[0] -ne (Get-FileHash "$work\$file" -Algorithm SHA256).Hash) { throw 'checksum' }
    Start-Process "$work\$file" -Wait
  } catch {
    Say 'Chưa cài được. Bạn kiểm tra mạng rồi thử lại nhé.' 'It could not be installed. Check the network and try again.'
  } finally {
    Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
  }
}
