# ============================================================
# Docker 运行脚本 (Windows PowerShell)
# 用法: .\docker-run.ps1 [-Key sk-xxx] [-Port 8080]
# ============================================================

param(
    [string]$Key = "",
    [int]$Port = 8080
)

$IMAGE = "agent-service"

# 检查 API Key
if ($Key -eq "") {
    $Key = $env:DEEPSEEK_API_KEY
}
if ($Key -eq "") {
    Write-Host "请设置 DEEPSEEK_API_KEY：" -ForegroundColor Yellow
    Write-Host "  .\docker-run.ps1 -Key sk-你的key" -ForegroundColor White
    Write-Host "  或 set `$env:DEEPSEEK_API_KEY=sk-xxx 后再运行" -ForegroundColor White
    exit 1
}

# 检查是否已有容器在运行
$running = docker ps -q -f "ancestor=$IMAGE" 2>$null
if ($running) {
    Write-Host "停止旧容器..." -ForegroundColor Yellow
    docker stop $running 2>&1 | Out-Null
}

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  启动: $IMAGE" -ForegroundColor Cyan
Write-Host "  端口: $Port → 8080" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

docker run --rm -p ${Port}:8080 -e DEEPSEEK_API_KEY=$Key $IMAGE
