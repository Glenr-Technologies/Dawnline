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

package store

import "strings"

// Ticket prefixes show up in every email subject and link, so vulgar or
// hateful ones are refused, whether an admin types them or they come from
// an org name.

// badParts may not appear anywhere in a prefix.
var badParts = []string{
	"FUCK", "FUK", "FCK", "FUC", "SHIT", "SHT", "CUNT", "KUNT", "NIGG", "NIGA", "NIGR", "NEGR",
	"FAG", "DICK", "COCK", "PUSSY", "PUSY", "TWAT", "WANK", "PISS", "SLUT", "WHORE",
	"BITCH", "BICH", "SUCK", "PORN", "PENIS", "VAGIN", "BOOB", "NAZI", "HITLER", "KKK",
	"RETARD", "SPERM", "DILDO", "JIZZ", "KIKE", "CHINK", "TRANNY", "BASTARD",
}

// badWords may not be the whole prefix. They are short or common inside
// harmless words, such as ASS in CLASS.
var badWords = []string{
	"ASS", "ARSE", "ANUS", "ANAL", "SEX", "SEXY", "CUM", "TIT", "TITS", "POO", "POOP", "FU",
	"STFU", "WTF", "XXX", "RAPE", "GAY", "PEE", "BUTT", "HOMO", "DAMN", "HELL", "CRAP", "BUM", "HOE", "SPIC",
}

// leet undoes digits used as letters, so N1GA is caught like NIGA.
var leet = strings.NewReplacer("0", "O", "1", "I", "3", "E", "4", "A", "5", "S", "7", "T", "8", "B", "9", "G")

// OffensivePrefix reports whether a prefix is on the blocklist.
func OffensivePrefix(prefix string) bool {
	p := strings.ToUpper(prefix)
	// Suffix digits are ours (ACME2); check the prefix with and without them.
	for _, s := range []string{p, strings.TrimRight(p, "0123456789"), leet.Replace(p)} {
		for _, w := range badWords {
			if s == w {
				return true
			}
		}
		for _, part := range badParts {
			if strings.Contains(s, part) {
				return true
			}
		}
	}
	return false
}
