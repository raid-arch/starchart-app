@echo off
setlocal DisableDelayedExpansion
set "page=%~dp0index.html"
if not exist "%page%" (
  echo Extract the whole ZIP before starting Hoshizu.
  pause
  exit /b 1
)
rem Keep the file URL stable so Edge retains local projects. Never modify a Git checkout.
set "update=offline"
if exist "%~dp0.git" goto launch
echo Hoshizu - checking for updates...
powershell.exe -NoLogo -NoProfile -NonInteractive -Command ^
  "$ErrorActionPreference='Stop'; $file=$env:page; $tmp=$file+'.'+[guid]::NewGuid()+'.tmp';" ^
  "try { $ProgressPreference='SilentlyContinue'; [Net.ServicePointManager]::SecurityProtocol=[Net.SecurityProtocolType]::Tls12;" ^
  "try {Invoke-WebRequest -UseBasicParsing -TimeoutSec 6 -MaximumRedirection 0 -Uri 'https://raw.githubusercontent.com/raid-arch/starchart-app/main/index.html' -OutFile $tmp} catch {Invoke-WebRequest -UseBasicParsing -TimeoutSec 6 -MaximumRedirection 0 -Uri 'https://raid-arch.github.io/starchart-app/index.html' -OutFile $tmp};" ^
  "$html=[IO.File]::ReadAllText($tmp); if (!$html.StartsWith('<!DOCTYPE html>') -or !$html.TrimEnd().EndsWith('</html>') -or !$html.Contains('hoshizu-desktop-v1')) {exit 1};" ^
  "if ((Get-FileHash -LiteralPath $tmp).Hash -eq (Get-FileHash -LiteralPath $file).Hash) {exit 0};" ^
  "[IO.File]::Replace($tmp,$file,$file+'.previous'); exit 2" ^
  "} catch {exit 1} finally {if ([IO.File]::Exists($tmp)) {[IO.File]::Delete($tmp)}}"
if "%errorlevel%"=="2" (
  set "update=updated"
) else if "%errorlevel%"=="0" (
  set "update=current"
)
:launch
set "url=file:///%page:\\=/%#update=%update%"
for %%B in ("%ProgramFiles(x86)%\Microsoft\Edge\Application\msedge.exe" "%ProgramFiles%\Microsoft\Edge\Application\msedge.exe" "%LocalAppData%\Microsoft\Edge\Application\msedge.exe" "%ProgramFiles%\Google\Chrome\Application\chrome.exe") do (
  if exist "%%~B" (
    start "" "%%~B" "--app=%url%"
    exit /b
  )
)
start "" "%page%"
