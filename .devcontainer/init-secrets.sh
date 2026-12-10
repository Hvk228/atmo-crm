#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

if [[ ! -f .env ]]; then
  umask 077
  {
    printf 'FREEFSM_DB_PASSWORD=%s\n' "$(openssl rand -hex 32)"
    printf 'FREEFSM_SESSION_SECRET=%s\n' "$(openssl rand -hex 48)"
    printf 'FREEFSM_SETUP_TOKEN=%s\n' "$(openssl rand -hex 24)"
  } > .env
  echo 'Generated Codespaces-only credentials in ignored .env.'
fi
chmod 600 .env
