// SPDX-License-Identifier: GPL-3.0-or-later

// Package notices carries Orbit's licence (LICENSE, GPL-3.0-or-later) and the third-party notices
// (THIRD_PARTY_NOTICES.md) inside every agent binary, for Settings → About → Open-source licences
// (GET /api/app/licences). go:embed can't reach the repo root, so both files are copies kept here; notices_test.go
// fails when they differ from the root files. Refresh them with: cp THIRD_PARTY_NOTICES.md LICENSE agent/internal/notices/
package notices

import _ "embed"

// ThirdParty is THIRD_PARTY_NOTICES.md: the third-party components in the agent and their licences.
//
//go:embed THIRD_PARTY_NOTICES.md
var ThirdParty string

// Licence is LICENSE: the GNU General Public License, version 3.
//
//go:embed LICENSE
var Licence string
