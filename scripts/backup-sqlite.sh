#!/usr/bin/env bash
set -euo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BACKUP_DIR="${1:-${PROJECT_DIR}/backups}"
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
DEST="${BACKUP_DIR}/phat-blog-${STAMP}"
DATA_DIR="${PROJECT_DIR}/data"

if [[ ! -f "${DATA_DIR}/db.sqlite" ]]; then
  echo "Database not found: ${DATA_DIR}/db.sqlite" >&2
  exit 1
fi
if ! command -v sqlite3 >/dev/null 2>&1; then
  echo "sqlite3 is required for an online, consistent backup; install the sqlite3 package first." >&2
  exit 1
fi

mkdir -p "${DEST}"
chmod 700 "${DEST}"

# SQLite's .backup API is safe while GoBlog is serving traffic because it captures
# a consistent snapshot including committed WAL data.
sqlite3 -cmd ".timeout 5000" "${DATA_DIR}/db.sqlite" ".backup '${DEST}/db.sqlite'"
if [[ "$(sqlite3 "${DEST}/db.sqlite" 'PRAGMA quick_check;')" != "ok" ]]; then
  echo "Backup database failed SQLite quick_check" >&2
  exit 1
fi

if [[ -f "${DATA_DIR}/db.sql" ]]; then
  cp "${DATA_DIR}/db.sql" "${DEST}/db.sql"
fi

if [[ -d "${DATA_DIR}/media" ]]; then
  tar -czf "${DEST}/media.tar.gz" -C "${DATA_DIR}" media
fi

if [[ -f "${DATA_DIR}/profileImage" ]]; then
  cp "${DATA_DIR}/profileImage" "${DEST}/profileImage"
fi

# A Markdown export is a portable fallback if GoBlog is changed or unavailable.
# The database + media backup remains the authoritative complete restore source.
EXPORT_DIR="${DATA_DIR}/export-${STAMP}"
if [[ "$(docker ps --filter 'name=^/phat-goblog$' --format '{{.Names}}' 2>/dev/null || true)" == "phat-goblog" ]]; then
  docker exec phat-goblog \
    GoBlog --config ./config/config.yml export "/app/data/export-${STAMP}"
  if [[ -d "${EXPORT_DIR}" ]]; then
    tar -czf "${DEST}/posts-markdown.tar.gz" -C "${DATA_DIR}" "export-${STAMP}"
    docker exec phat-goblog rm -rf "/app/data/export-${STAMP}"
  fi
fi

{
  printf 'created_utc=%s\n' "${STAMP}"
  printf 'hostname=%s\n' "$(hostname -f 2>/dev/null || hostname)"
  printf 'project=%s\n' "${PROJECT_DIR}"
  printf 'git_commit=%s\n' "$(git -C "${PROJECT_DIR}" rev-parse HEAD 2>/dev/null || echo uncommitted)"
  printf 'sqlite_check=ok\n'
} > "${DEST}/manifest.txt"

(
  cd "${DEST}"
  sha256sum ./* > SHA256SUMS 2>/dev/null || true
)

# Retain the 14 most recent backup snapshots.
find "${BACKUP_DIR}" -mindepth 1 -maxdepth 1 -type d -name 'phat-blog-*' -printf '%T@ %p\n' \
  | sort -nr \
  | tail -n +15 \
  | cut -d' ' -f2- \
  | xargs -r rm -rf

echo "Backup completed: ${DEST}"
