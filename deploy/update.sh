#!/usr/bin/env bash
# WoOpen 一键更新脚本：拉代码 -> 备份库 -> 重建镜像 -> 健康检查 -> 看日志
# 在项目根目录执行：bash deploy/update.sh
set -euo pipefail

cd "$(dirname "$0")/.."   # 切到项目根目录

# 兼容新旧 compose 命令（使用数组避免分词风险）
if docker compose version >/dev/null 2>&1; then
  DC=(docker compose)
elif command -v docker-compose >/dev/null 2>&1; then
  DC=(docker-compose)
else
  echo "未找到 docker compose，请先安装 Docker" >&2
  exit 1
fi

# 若环境变量未显式指定 WOOPEN_PORT，则安全读取 .env 中的端口（绝不 source 执行）
if [ -z "${WOOPEN_PORT:-}" ] && [ -f .env ]; then
  ENV_PORT="$(awk -F= '/^[[:space:]]*WOOPEN_PORT[[:space:]]*=/{sub(/^[[:space:]]*WOOPEN_PORT[[:space:]]*=/, ""); gsub(/^[[:space:]"'"'"']+|[[:space:]"'"'"'\r]+$/, ""); print; exit}' .env)"
  if [ -n "$ENV_PORT" ]; then
    WOOPEN_PORT="$ENV_PORT"
  fi
fi
WOOPEN_PORT="${WOOPEN_PORT:-10010}"

echo "[1/6] 拉取最新代码"
if ! git diff --quiet -- docker-compose.yml || ! git diff --cached --quiet -- docker-compose.yml; then
  echo "检测到本地修改过 docker-compose.yml，已中止更新以避免覆盖你的配置。" >&2
  echo "迁移指引：新版已改为从 .env 读取密钥与配置，请先执行：" >&2
  echo "  1) cp .env.example .env，把你原 docker-compose.yml 中的密码、JWT 密钥和站点 URL 填入 .env" >&2
  echo "  2) git checkout -- docker-compose.yml" >&2
  echo "  3) 重新执行 bash deploy/update.sh" >&2
  exit 1
fi
git pull --ff-only

# 校验 .env / Compose 必填环境变量，缺失时绝不触碰运行中的旧容器
if ! "${DC[@]}" config -q >/dev/null; then
  echo "docker-compose 配置校验失败（常见原因：尚未创建 .env 或缺少 WOOPEN_ADMIN_PASSWORD / WOOPEN_JWT_SECRET）。" >&2
  echo "请先执行 cp .env.example .env 并填写必填环境变量，再重新运行 bash deploy/update.sh。" >&2
  exit 1
fi

echo "[2/6] 备份数据库到 ./backups/（数据挂载在 ./data，重建不丢）"
mkdir -p backups
if [ -f data/woopen.db ]; then
  BACKUP_FILE="backups/woopen.db.$(date +%Y%m%d%H%M%S).bak"
  if command -v sqlite3 >/dev/null 2>&1 && sqlite3 data/woopen.db ".backup '$BACKUP_FILE'" 2>/dev/null; then
    echo "已使用 sqlite3 完成在线原子热备: $BACKUP_FILE"
  else
    echo "正在优雅停止容器以触发 WAL checkpoint 并执行冷备..."
    docker stop woopen >/dev/null 2>&1 || "${DC[@]}" stop woopen >/dev/null 2>&1 || true
    cp -f data/woopen.db "$BACKUP_FILE"
    echo "已停止容器并完成数据库备份: $BACKUP_FILE"
  fi

  # 自动仅保留最近 10 份备份，删除更旧的 .bak 文件
  REMOVED_COUNT=0
  while IFS= read -r old_file; do
    [ -n "$old_file" ] || continue
    rm -f -- "$old_file"
    REMOVED_COUNT=$((REMOVED_COUNT + 1))
  done < <(ls -1t backups/woopen.db.*.bak 2>/dev/null | tail -n +11 || true)
  if [ "$REMOVED_COUNT" -gt 0 ]; then
    echo "已清理 ${REMOVED_COUNT} 份历史备份（保留最近 10 份）"
  fi
else
  echo "未发现 data/woopen.db，跳过备份"
fi

echo "[3/6] 重建并重启容器"
"${DC[@]}" up -d --build

echo "[4/6] 等待服务健康检查就绪（最多 45 秒）"
HEALTHY=0
for _ in $(seq 1 45); do
  CONTAINER_ID="$("${DC[@]}" ps -aq woopen 2>/dev/null | head -n 1 || true)"
  RUN_STATE=""
  HEALTH_STATUS=""
  if [ -n "$CONTAINER_ID" ]; then
    RUN_STATE="$(docker inspect -f '{{.State.Status}}' "$CONTAINER_ID" 2>/dev/null || true)"
    HEALTH_STATUS="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{end}}' "$CONTAINER_ID" 2>/dev/null || true)"
  fi

  if [ "$RUN_STATE" = "exited" ] || [ "$RUN_STATE" = "dead" ]; then
    echo "容器异常退出（状态: ${RUN_STATE}）" >&2
    break
  fi

  if [ "$HEALTH_STATUS" = "healthy" ]; then
    HEALTHY=1
    break
  fi

  if [ "$HEALTH_STATUS" = "unhealthy" ]; then
    echo "容器健康检查报告 unhealthy" >&2
    break
  fi

  if [ "$RUN_STATE" = "running" ]; then
    if command -v curl >/dev/null 2>&1; then
      if curl -fsS --max-time 3 "http://127.0.0.1:${WOOPEN_PORT}/api/site-config" >/dev/null 2>&1; then
        HEALTHY=1
        break
      fi
    elif command -v wget >/dev/null 2>&1; then
      if wget -qO- -T 3 "http://127.0.0.1:${WOOPEN_PORT}/api/site-config" >/dev/null 2>&1; then
        HEALTHY=1
        break
      fi
    fi
  fi

  sleep 1
done

if [ "$HEALTHY" -ne 1 ]; then
  echo "服务健康检查失败（超过 45 秒未就绪），最近容器日志如下：" >&2
  "${DC[@]}" logs --tail=50 woopen >&2 || true
  exit 1
fi
echo "服务健康检查通过"

echo "[5/6] 清理悬空镜像"
docker image prune -f >/dev/null 2>&1 || true

echo "[6/6] 最近日志"
"${DC[@]}" logs --tail=30 woopen
echo "更新完成。迁移会在启动时自动执行（幂等），服务已就绪。"
