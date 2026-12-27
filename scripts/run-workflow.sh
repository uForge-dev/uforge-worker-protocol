#!/usr/bin/env bash
# Run a GitHub Actions workflow locally with act.
#
# Usage:
#   scripts/run-workflow.sh [repo] [workflow] [job] [-- <act args...>]
#   scripts/run-workflow.sh --list
#   scripts/run-workflow.sh <repo> --list
#
# Examples:
#   scripts/run-workflow.sh                 # this repo, all workflows
#   scripts/run-workflow.sh ci.yml lint     # this repo, one job
#   scripts/run-workflow.sh uforge ci.yml lint
#   scripts/run-workflow.sh uforge-tf-github terraform.yml -- -n
#
# With no <repo> (or a workflow filename as first arg) the script
# runs against its OWN repo. <repo> is a directory name under
# ~/repo (or an absolute path).
# Secrets/vars come from <repo>/.env (gitignored — copy
# .env.example). Workflows that need real credentials (Docker Hub
# push, Terraform apply, Cloudflare) will fail locally by design;
# PR-style checks (lint/test/build) run fine with empty secrets.
#
# Requires: act (~/bin/act or PATH), Docker daemon running.
set -euo pipefail

REPO_ROOT="${HOME}/repo"
ACT_BIN="${ACT_BIN:-$(command -v act || echo "${HOME}/bin/act")}"

die() { printf '\nERROR: %s\n' "$*" >&2; exit 1; }
info() { printf '  %s\n' "$*"; }

[ -x "$ACT_BIN" ] || die "act not found (looked in PATH and ~/bin/act). Install: https://github.com/nektos/act"
command -v docker >/dev/null 2>&1 || die "docker CLI not found."
docker info >/dev/null 2>&1 || die "Docker daemon not running — start it first (sudo systemctl start docker)."

# --- Parse args ------------------------------------------------------------
if [ "${1:-}" = "--list" ]; then
  echo "Repos under ${REPO_ROOT}:"
  for d in "${REPO_ROOT}"/*/; do
    [ -d "${d}.github/workflows" ] || continue
    printf '  %s\n' "$(basename "$d")"
    for w in "${d}".github/workflows/*.yml "${d}".github/workflows/*.yaml; do
      [ -f "$w" ] || continue
      printf '    - %s\n' "$(basename "$w")"
    done
  done
  exit 0
fi

# Own repo = parent of this script's directory (scripts/ lives at
# the repo root in every copy of this script).
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
OWN_REPO="$(dirname "$SCRIPT_DIR")"

# First arg may be: a repo name/path, a workflow filename (own
# repo), --list (handled above), or absent (own repo, all workflows).
REPO_DIR="$OWN_REPO"
WORKFLOW=""
JOB=""
if [ $# -ge 1 ]; then
  case "$1" in
    *.yml|*.yaml)
      WORKFLOW="$1"; shift
      ;;
    *)
      REPO_ARG="$1"; shift
      case "$REPO_ARG" in
        /*) REPO_DIR="$REPO_ARG" ;;
        *)  REPO_DIR="${REPO_ROOT}/${REPO_ARG}" ;;
      esac
      ;;
  esac
fi
[ -d "$REPO_DIR/.github/workflows" ] || die "no workflows in ${REPO_DIR} (expected ${REPO_DIR}/.github/workflows)"

if [ -z "$WORKFLOW" ] && [ $# -ge 1 ]; then
  WORKFLOW="${1:-}"; shift || true
fi
JOB="${1:-}";       [ $# -ge 1 ] && shift || true
# Remaining args after `--` go straight to act.
ACT_EXTRA=()
if [ "${1:-}" = "--" ]; then
  shift
  ACT_EXTRA=("$@")
fi

# --- List mode for one repo -------------------------------------------------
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
    warn="WARNING: ${ENV_FILE} missing — copying ${REPO_DIR}/.env.example (fill in real values; empty = secret-less run)"
    printf '\n%s\n' "$warn" >&2
    cp "${REPO_DIR}/.env.example" "$ENV_FILE"
    chmod 600 "$ENV_FILE"
  else
    printf '\nWARNING: no %s and no .env.example — running with empty secrets\n' "$ENV_FILE" >&2
    ENV_FILE=""
  fi
fi

# --- Build act command ------------------------------------------------------
# Default event: pull_request (matches PR CI; push-only workflows
# still run via act's event simulation). Override with --event-name
# in ACT_EXTRA.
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
