@echo off
setlocal
cd /d "%~dp0"
where node >nul 2>nul || (echo Install Node.js 22 and retry.& pause & exit /b 1)
node scripts\upgrade-repository.mjs %*
if errorlevel 1 (echo Update failed. Review the message above.& pause & exit /b 1)
echo Review the staged changes and commit and push using Git or GitHub Desktop.
pause
