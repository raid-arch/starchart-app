@echo off
setlocal DisableDelayedExpansion
set "page=%~dp0index.html"
if not exist "%page%" (
  echo Extract the whole ZIP before starting Hoshizu.
  pause
  exit /b 1
)
set "url=file:///%page:\=/%"
for %%B in ("%ProgramFiles(x86)%\Microsoft\Edge\Application\msedge.exe" "%ProgramFiles%\Microsoft\Edge\Application\msedge.exe" "%LocalAppData%\Microsoft\Edge\Application\msedge.exe" "%ProgramFiles%\Google\Chrome\Application\chrome.exe") do (
  if exist "%%~B" (
    start "" "%%~B" "--app=%url%"
    exit /b
  )
)
start "" "%page%"
