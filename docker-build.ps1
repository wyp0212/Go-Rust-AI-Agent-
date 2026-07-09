# ============================================================
# Docker 构建脚本 (Windows PowerShell)
# 用法: .\docker-build.ps1
# ============================================================

$ErrorActionPreference = "Stop"
$IMAGE = "agent-service"

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  Go+Rust AI Agent 编排服务 — Docker 构建" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

# 检查 Docker 是否运行
Write-Host "[1/3] 检查 Docker 环境..." -ForegroundColor Yellow
try {
    docker info 2>&1 | Out-Null
    Write-Host "  ✓ Docker 运行中" -ForegroundColor Green
} catch {
    Write-Host "  ✗ Docker 未启动，请先启动 Docker Desktop" -ForegroundColor Red
    exit 1
}

# 构建镜像
Write-Host "`n[2/3] 构建 Docker 镜像 ($IMAGE)..." -ForegroundColor Yellow
# MSYS_NO_PATHCONV=1 防止 Git Bash 路径转换
$env:MSYS_NO_PATHCONV = "1"
docker build -t $IMAGE .

if ($LASTEXITCODE -ne 0) {
    Write-Host "`n  ✗ 构建失败" -ForegroundColor Red
    exit $LASTEXITCODE
}
Write-Host "  ✓ 镜像构建完成" -ForegroundColor Green

# 查看镜像信息
Write-Host "`n[3/3] 镜像信息:" -ForegroundColor Yellow
docker images $IMAGE --format "  {{.Repository}}:{{.Tag}} | {{.Size}} | {{.CreatedAt}}"

Write-Host "`n========================================" -ForegroundColor Cyan
Write-Host "  构建成功！运行方式:" -ForegroundColor Green
Write-Host "    .\docker-run.ps1" -ForegroundColor White
Write-Host "  或手动:" -ForegroundColor White
Write-Host "    docker run -p 8080:8080 -e DEEPSEEK_API_KEY=sk-xxx $IMAGE" -ForegroundColor White
Write-Host "========================================" -ForegroundColor Cyan
