#!/usr/bin/env bash
set -euo pipefail

# Syncs the published static build of https://phatpham.work (gh-pages branch of
# Phat-pham99/Phat-pham99.github.io) into ./portfolio-dist for Single-VPS Caddy hosting.
DEST_DIR="${1:-./portfolio-dist}"
REPO_URL="${PORTFOLIO_REPO:-https://github.com/Phat-pham99/Phat-pham99.github.io.git}"
BRANCH="${PORTFOLIO_BRANCH:-gh-pages}"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

if git ls-remote --exit-code --heads "${REPO_URL}" "${BRANCH}" >/dev/null 2>&1; then
  git clone --depth 1 --branch "${BRANCH}" "${REPO_URL}" "${TMP_DIR}/site"
else
  git clone --depth 1 "${REPO_URL}" "${TMP_DIR}/site"
fi

mkdir -p "${DEST_DIR}"
find "${DEST_DIR}" -mindepth 1 ! -name '.gitkeep' -exec rm -rf {} +
cp -a "${TMP_DIR}/site/." "${DEST_DIR}/"
rm -rf "${DEST_DIR}/.git" "${DEST_DIR}/.github"

echo "Synced portfolio static files to ${DEST_DIR}"
