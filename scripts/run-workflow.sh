#!/usr/bin/env bash
# Run THIS repo's GitHub Actions workflows locally with act.
#
# Usage:
#   scripts/run-workflow.sh [workflow] [job] [-- <act args...>]
#   scripts/run-workflow.sh --list
#
# Examples:
#   scripts/run-workflow.sh                  # all workflows in this repo
#   scripts/run-workflow.sh ci.yml lint      # one job
#   scripts/run-workflow.sh terraform.yml -- -n
#
# The repo is resolved from this script's own location (scripts/
# lives at the repo root), so the same file works in every repo.
# Secrets/vars come from ./.env (gitignored — auto-copied from
# .env.example on first run). Workflows that need real credentials
# (Docker Hub push, Terraform apply, Cloudflare) will fail locally
# by design; PR-style checks (lint/test/build) run fine with empty
# secrets.
#
# Requires: act (~/bin/act or PATH), Docker daemon running.
set -euo pipefail

ACT_BIN="${ACT_BIN:-$(command -v act || echo "${HOME}/bin/act")}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(dirname "$SCRIPT_DIR")"

die() { printf '\nERROR: %s\n' "$*" >&2; exit 1; }
info() { printf '  %s\n' "$*"; }

[ -x "$ACT_BIN" ] || die "act not found (looked in PATH and ~/bin/act). Install: https://github.com/nektos/act"
command -v docker >/dev/null 2>&1 || die "docker CLI not found."
docker info >/dev/null 2>&1 || die "Docker daemon not running — start it first (sudo systemctl start docker)."
[ -d "$REPO_DIR/.github/workflows" ] || die "no workflows in ${REPO_DIR} (expected ${REPO_DIR}/.github/workflows)"

# --- Parse args ------------------------------------------------------------
WORKFLOW=""
JOB=""
if [ $# -ge 1 ]; then
  case "$1" in
    *.yml|*.yaml) WORKFLOW="$1"; shift ;;
  esac
fi
if [ $# -ge 1 ] && [ "${1:-}" != "--" ]; then
  JOB="$1"; shift || true
fi
# Remaining args after `--` go straight to act.
ACT_EXTRA=()
if [ "${1:-}" = "--" ]; then
  shift
  ACT_EXTRA=("$@")
fi

# --- List mode --------------------------------------------------------------
if [ "${WORKFLOW:-}" = "--list" ] || [ "${JOB:-}" = "--list" ]; then
  (cd "$REPO_DIR" && "$ACT_BIN" --list 2>/dev/null) && exit 0
  echo "workflows in ${REPO_DIR}:"
  ls "${REPO_DIR}/.github/workflows"
  exit 0
fi

# --- Secrets file -----------------------------------------------------------
ENV_FILE="${REPO_DIR}/.env"
if [ ! -f "$ENV_FILE" ]; then
  if [ -f "${REPO_DIR}/.env.example" ]; then
    printf '\nWARNING: %s missing — copying %s/.env.example (fill in real values; empty = secret-less run)\n' "$ENV_FILE" "$REPO_DIR" >&2
    cp "${REPO_DIR}/.env.example" "$ENV_FILE"
    chmod 600 "$ENV_FILE"
  else
    printf '\nWARNING: no %s and no .env.example — running with empty secrets\n' "$ENV_FILE" >&2
    ENV_FILE=""
  fi
fi

# --- Build act command ------------------------------------------------------
# Event is a positional arg in act 0.2.x; pull_request matches PR CI.
ACT_ARGS=(
  pull_request
  --secret-file "${ENV_FILE:-/dev/null}"
  --var-file "${ENV_FILE:-/dev/null}"
  --container-architecture linux/amd64
)
[ -n "$WORKFLOW" ] && ACT_ARGS+=(--workflows ".github/workflows/$WORKFLOW")
[ -n "$JOB" ] && ACT_ARGS+=(-j "$JOB")
ACT_ARGS+=("${ACT_EXTRA[@]}")

info "repo:     ${REPO_DIR}"
info "workflow: ${WORKFLOW:-<all>}"
info "job:      ${JOB:-<all>}"
info "secrets:  ${ENV_FILE:-<none>}"
info "act:      ${ACT_BIN} ${ACT_ARGS[*]}"
printf '\n'

cd "$REPO_DIR"
exec "$ACT_BIN" "${ACT_ARGS[@]}"
