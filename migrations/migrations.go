// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

// Package migrations embeds the SQL migrations so the binary carries them.
package migrations

import "embed"

// FS holds every migration file.
//
//go:embed *.sql
var FS embed.FS
