#!/bin/sh
# Copyright (c) 2026, Glenr Technologies (Pvt) Ltd. (https://glenr.io).
#
# Glenr Technologies (Pvt) Ltd. licenses this file to you under the Apache License,
# Version 2.0 (the "License"); you may not use this file except
# in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing,
# software distributed under the License is distributed on an
# "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
# KIND, either express or implied. See the License for the
# specific language governing permissions and limitations
# under the License.

# Runs once, on an empty data directory. The portal gets its own role that
# owns its database but is not a superuser, so row-level security applies.
set -eu
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" -v pw="$DAWNLINE_DB_PASSWORD" <<'SQL'
CREATE ROLE dawnline LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD :'pw';
CREATE DATABASE dawnline OWNER dawnline;
SQL
