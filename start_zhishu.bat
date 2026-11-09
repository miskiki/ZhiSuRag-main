@echo off
setlocal
cd /d "%~dp0" || exit /b 1
if not exist "docker-compose.override.yml" (
    echo [Error] Production docker-compose.override.yml is missing.
    exit /b 1
)
set "SERVICES=postgres redis docreader app frontend"
if /i "%~1"=="--check" (
    docker compose --dry-run -p zhishu -f docker-compose.yml -f docker-compose.override.yml up -d --no-build --pull never %SERVICES%
    exit /b
)
echo Starting the zhishu Compose project...
docker compose -p zhishu -f docker-compose.yml -f docker-compose.override.yml up -d --no-build --pull never --wait --wait-timeout 120 %SERVICES%
if errorlevel 1 exit /b 1
echo ZhiShu is available at http://localhost
if /i "%~1"=="--logs" docker compose -p zhishu -f docker-compose.yml -f docker-compose.override.yml logs -f %SERVICES%
