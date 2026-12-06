#!/bin/sh
# Copyright 2026 The Dawnline Authors
# SPDX-License-Identifier: Apache-2.0
#
# Runs once, on an empty data directory. The portal gets its own role that
# owns its database but is not a superuser, so row-level security applies.
set -eu
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" -v pw="$DAWNLINE_DB_PASSWORD" <<'SQL'
CREATE ROLE dawnline LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD :'pw';
CREATE DATABASE dawnline OWNER dawnline;
SQL
