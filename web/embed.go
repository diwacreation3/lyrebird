// SPDX-License-Identifier: AGPL-3.0-or-later

// Package web embeds the SvelteKit production build so the Go binary can
// serve the SPA. The build is generated out-of-band via `npm run build` in
// this directory; see docs/DEVELOPMENT.md.
package web

import "embed"

// BuildFS embeds the SvelteKit production build.
//
// The "all:" prefix is required: without it, //go:embed skips files and
// directories whose names begin with "_" or ".", which would exclude the
// _app/ directory holding the compiled JS/CSS.
//
//go:embed all:build
var BuildFS embed.FS
