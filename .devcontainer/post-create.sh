#!/usr/bin/env bash
set -euo pipefail
cd /workspaces/atmo-crm

echo 'Generating templates...'
templ generate

echo 'Applying migrations and creating fictional Preview records...'
go run ./cmd/preview-init

echo 'Building ATMO CRM...'
make compile

echo 'Codespaces environment is initialized.'
echo 'To create the first administrator, read FREEFSM_SETUP_TOKEN from the ignored .env file.'
