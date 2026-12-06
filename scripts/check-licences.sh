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

# Fails if any Go dependency uses a licence outside the allowed list.
set -eu
go run github.com/google/go-licenses/v2@latest check ./... \
  --allowed_licenses=Apache-2.0,MIT,BSD-2-Clause,BSD-3-Clause,ISC,PostgreSQL
