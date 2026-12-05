@echo off
rem Build pi32.exe for 32-bit Windows 7.
rem Needs Go 1.20.x: 1.21+ dropped Windows 7 support.
setlocal
if not defined GO120 set "GO120=%TEMP%\go120\go\bin\go.exe"
if not exist "%GO120%" (
  echo Go 1.20 not found. Download go1.20.14.windows-amd64.zip, unpack, and set GO120=...\go\bin\go.exe
  exit /b 1
)
set GOOS=windows
set GOARCH=386
set CGO_ENABLED=0
"%GO120%" build -trimpath -ldflags "-s -w" -o pi32.exe .
if errorlevel 1 exit /b 1
rem Same source, GUI subsystem: double-clicking gives a window and no console at all.
"%GO120%" build -trimpath -ldflags "-s -w -H windowsgui" -o pi32gui.exe .
if errorlevel 1 exit /b 1
echo built pi32.exe and pi32gui.exe
