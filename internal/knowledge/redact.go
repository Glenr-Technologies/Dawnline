// Copyright (c) 2026, Glenr Technologies (Pvt) Ltd. (https://glenr.io).
//
// Glenr Technologies (Pvt) Ltd. licenses this file to you under the Apache License,
// Version 2.0 (the "License"); you may not use this file except
// in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied. See the License for the
// specific language governing permissions and limitations
// under the License.

package knowledge

import (
	"regexp"
	"strings"
)

// Patterns for things that identify a customer. Order matters: URLs go
// before hostnames, and emails before both.
var redactions = []struct {
	re   *regexp.Regexp
	with string
}{
	// Keys and tokens: long runs of letters and digits, with a known
	// prefix or after a word like "token" or "password".
	{regexp.MustCompile(`(?i)\b(sk|pk|ghp|gho|xox[abp]|dl[apoc]|whsec|AKIA)[-_][A-Za-z0-9_\-]{8,}`), "[secret]"},
	{regexp.MustCompile(`(?i)\b(password|passwd|secret|token|api[_-]?key)\b(\s*[:=]\s*)\S+`), "$1$2[secret]"},
	{regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`), "[email]"},
	{regexp.MustCompile(`\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`), "[id]"},
	{regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}(?:/\d{1,2})?\b`), "[ip]"},
	{regexp.MustCompile(`\b(?:[0-9a-fA-F]{1,4}:){4,7}[0-9a-fA-F]{1,4}\b`), "[ip]"},
	{regexp.MustCompile(`(?i)\bhttps?://[^\s)>\]]+`), "[url]"},
	{regexp.MustCompile(`(?i)\b(?:[a-z0-9](?:[a-z0-9\-]{0,61}[a-z0-9])?\.)+(?:com|net|org|io|dev|cloud|internal|local|lan|co|app|ai|[a-z]{2})\b`), "[host]"},
	// Long hex strings and long numbers: hashes, account and order IDs.
	{regexp.MustCompile(`\b[0-9a-fA-F]{16,}\b`), "[id]"},
	{regexp.MustCompile(`\b\d{6,}\b`), "[id]"},
}

// Redact removes emails, IPs, hostnames, URLs, IDs and secrets from text,
// plus any extra terms such as the org's name or the requester's name.
// It is a first pass only: a human still reviews the result.
func Redact(text string, terms ...string) string {
	for _, r := range redactions {
		text = r.re.ReplaceAllString(text, r.with)
	}
	for _, term := range terms {
		term = strings.TrimSpace(term)
		if len(term) < 3 {
			continue
		}
		re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(term) + `\b`)
		text = re.ReplaceAllString(text, "[redacted]")
	}
	return text
}
