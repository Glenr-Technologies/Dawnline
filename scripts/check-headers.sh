#!/bin/sh
# Copyright 2026 The Dawnline Authors
# SPDX-License-Identifier: Apache-2.0
#
# Fails if a source file lacks the Apache-2.0 licence header.
set -eu
missing=$(git ls-files '*.go' '*.sql' '*.sh' '*.html' '*.css' \
  | grep -v '^internal/web/static/htmx' \
  | xargs grep -L 'SPDX-License-Identifier: Apache-2.0' || true)
if [ -n "$missing" ]; then
  echo "Missing licence header:"
  echo "$missing"
  exit 1
fi
