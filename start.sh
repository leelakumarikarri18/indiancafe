#!/bin/sh
# Local single-container setup. Existing credentials and data are never replaced.
set -eu
cd "$(dirname "$0")"
if ! docker compose version >/dev/null 2>&1; then
  echo 'Install Docker with the Compose plugin first.' >&2; exit 1
fi
if [ ! -e .env ]; then
  umask 077
  password=$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')
  [ "${#password}" -eq 48 ] || exit 1
  sed "s/^ADMIN_PASSWORD=$/ADMIN_PASSWORD=$password/" .env.example > .env
  echo 'Created private .env with a generated owner password.'
fi
docker compose up --build -d --wait
printf '\nWebsite and admin: http://localhost:3000/ and http://localhost:3000/admin (default port).\nUse ADMIN_PASSWORD in .env to sign in.\n'
