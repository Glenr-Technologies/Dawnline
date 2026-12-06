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

# Fails if a tracked file lacks the licence header in its first 20 lines.
# Files that can't hold a comment, and third-party files, are skipped.
set -eu
skip='^(LICENSE|NOTICE|go\.(mod|sum)|.*\.json|internal/web/static/htmx\..*|\.github/pull_request_template\.md)$'
missing=""
for f in $(git ls-files | grep -Ev "$skip"); do
  head -n 20 "$f" | grep -Eq 'Copyright \(c\) [0-9]{4}(-[0-9]{4})?, Glenr Technologies \(Pvt\) Ltd\.' &&
    head -n 20 "$f" | grep -q 'licenses this file to you under the Apache License' ||
    missing="$missing $f"
done
if [ -n "$missing" ]; then
  echo "Missing licence header (copy it from any other file):"
  printf '  %s\n' $missing
  exit 1
fi
