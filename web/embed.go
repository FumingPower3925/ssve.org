// Package web embeds the hand-written browser assets that ship with the site.
package web

import _ "embed"

// Bridge is bridge.js, the glue between the MyGo editor and the browser.
//
//go:embed bridge.js
var Bridge []byte

// Landing is landing.js, the launcher page script.
//
//go:embed landing.js
var Landing []byte
