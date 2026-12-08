#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"

cd "$ROOT_DIR"

# Check the committed manual before the frontend build regenerates it.
npm --prefix frontend run --silent manual:check
npm --prefix frontend ci
npm --prefix frontend run --silent build

go vet ./...
go test ./...

npm --prefix frontend run --silent test

echo "All checks passed."
