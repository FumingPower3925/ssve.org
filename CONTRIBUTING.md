# Contributing to SSVE

Thank you for wanting to help. SSVE is a small project with a narrow aim: a
video editor that runs entirely on the user's device and is simple enough to
be read in an afternoon. Changes that keep it that way are the easiest to
accept.

## What a change needs

1. **Go 1.27.5 or later**, and nothing else to build. The browser check also
   needs Node 22 (or Node 20 with `--experimental-websocket`) and a Chromium.
2. **All checks pass.** They are listed under "Checks" in `README.md`, and CI
   runs every one of them on a pull request:

   ```sh
   gofmt -l .                      # prints nothing
   go fix -diff ./...              # prints nothing
   go vet ./... && GOOS=js GOARCH=wasm go vet -tags mygo_noinspector ./...
   go mod tidy -diff               # prints nothing
   go -C magefiles mod tidy -diff  # prints nothing
   go test -race -count=1 ./...
   PATH="$PATH:$(go env GOROOT)/lib/wasm" GOOS=js GOARCH=wasm go test -count=1 ./internal/...
   golangci-lint run ./...         # v2.16.0; README.md lists all three runs
   go run ./cmd/build -native=false -out dist
   node scripts/smoke.mjs dist /path/to/chrome
   ```

   The same, with [Mage](https://magefile.org): `mage check`, `mage lint`
   and `CHROME=/path/to/chrome mage smoke`. Without `mage` installed,
   `go tool -modfile=magefiles/go.mod mage <target>` runs any target with
   the Mage that `magefiles/go.mod` pins; `mage -l` lists them.

3. **Tests for what changed.** The model, the project files and the muxer are
   pure Go and tested as such, with fuzz tests for everything that reads
   bytes it did not write. The interface is tested in a window without a
   browser (`internal/editor/ui`). What only a browser can show (preview,
   sound, export, the pages and their headers) is covered by
   `scripts/smoke.mjs`, which works the editor with the pointer and the keys.

## Ground rules

- **No uploads, no third parties.** The site makes no request to any other
  origin and its Content-Security-Policy forbids it. No analytics, no fonts
  or scripts from elsewhere, no telemetry.
- **Two direct Go dependencies** (`maragu.dev/gomponents` and
  `github.com/egoist/mygo`) and **no npm packages**. A change that needs a new
  dependency should say why the standard library is not enough.
- **Where code belongs** is described under "Layout" in `README.md`. In
  short: the model knows nothing of the interface, the interface nothing of
  the browser, and the JavaScript holds only what must be done with the
  browser's own media APIs. The Go program never holds media bytes.
- **Project files stay readable.** A member added to the format of
  `internal/project` is optional and left out of the file at its zero value,
  so that files written before it open as they did and are written as they
  were, with a test that says so. Any other change to the format needs a new
  version number and a test that files of the version before it are still
  opened, or refused with a message a user can act on.
- **Eleven languages.** A sentence a person can read is written in English
  where it is said and has its translation in every language of
  `internal/i18n` in the same change, as `README.md` describes under
  "Languages"; the tests fail otherwise. What the editor draws must fit in
  each of them: the tests of `internal/editor/ui` measure it.
- **One look.** The colours, corner radii and font size of the pages and of
  the editor come from `internal/palette`, in light and in dark; its test
  holds every pair of text and background to a contrast of at least 4.5:1.
- **Accessibility is part of done.** The pages must work with a keyboard and
  a screen reader; controls are real HTML elements with visible names.

## Reporting a problem

Open an issue at <https://github.com/FumingPower3925/ssve.org/issues> with
the browser and its version, what you did and what happened. A project file
that shows the problem helps a great deal; it holds the names of your media
files but none of their content.

For a security problem, please do not post the details in a public issue. Use
GitHub's private vulnerability reporting on the repository where it is
offered, or open an issue that only asks for a private way to send them.

## Licence

SSVE is under the GNU Affero General Public License, version 3. By
contributing you agree that your contribution is under the same licence.
