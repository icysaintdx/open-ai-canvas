@echo off
setlocal
cd /d D:\open-ai-canvas
if not exist "D:\open-ai-canvas\.local\yingce-server-cgo.exe" (
    echo Backend binary not found: .local\yingce-server-cgo.exe
    pause
    exit /b 1
)
start "yingce-backend" /min cmd /c D:\open-ai-canvas\.local\run-backend.cmd
start "yingce-web" /min cmd /c D:\open-ai-canvas\.local\run-web.cmd
timeout /t 8 /nobreak >nul
start "" http://127.0.0.1:3000/
endlocal
