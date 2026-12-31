#!/usr/bin/env bash
# List what a disposable installation could leave behind on this runner.
set -euo pipefail
echo "containers"; docker ps -aq --no-trunc | sort
echo "volumes"; docker volume ls -q | sort
echo "networks"; docker network ls -q --no-trunc | sort
echo "directories"; find /tmp -mindepth 1 -maxdepth 1 \( -name 'fg-*' -o -name 'latinum*' -o -name 'tmp.*' \) | sort
