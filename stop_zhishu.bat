@echo off
setlocal
cd /d "%~dp0" || exit /b 1
if not exist "docker-compose.override.yml" (
    echo [Error] Production docker-compose.override.yml is missing.
    exit /b 1
)
set "SERVICES=frontend app docreader redis postgres"
if /i "%~1"=="--check" (
    docker compose --dry-run -p zhishu -f docker-compose.yml -f docker-compose.override.yml stop %SERVICES%
    exit /b
)
echo Stopping the zhishu Compose project...
docker compose -p zhishu -f docker-compose.yml -f docker-compose.override.yml stop %SERVICES%
if errorlevel 1 exit /b 1
echo ZhiShu has been stopped.
