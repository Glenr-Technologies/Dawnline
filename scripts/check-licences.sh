#!/bin/sh
# Copyright 2026 The Dawnline Authors
# SPDX-License-Identifier: Apache-2.0
#
# Fails if any Go dependency uses a licence outside the allowed list.
set -eu
go run github.com/google/go-licenses/v2@latest check ./... \
  --allowed_licenses=Apache-2.0,MIT,BSD-2-Clause,BSD-3-Clause,ISC,PostgreSQL
