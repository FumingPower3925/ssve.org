// Package public embeds the static files copied verbatim into dist.
package public

import _ "embed"

// Headers is the _headers file read by Netlify and Cloudflare Pages.
//
//go:embed _headers
var Headers []byte
