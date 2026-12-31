// Package site renders the static pages of ssve.org with gomponents.
package site

import (
	"bytes"

	g "maragu.dev/gomponents"
	. "maragu.dev/gomponents/html"
)

const (
	title = "SSVE – Super Simple Video Editor"
	desc  = "A fast video editor that runs entirely in your browser. Cut, trim, add text and music, and export MP4 on your own device. Nothing is uploaded."
)

// shared styles; one small inline sheet per page keeps both pages to a single request.
const baseCSS = `:root{color-scheme:light dark;--bg:#fff;--fg:#14171c;--mut:#566070;--card:#f2f4f8;--line:#d5dae3;--acc:#2563eb;--accfg:#fff}
@media(prefers-color-scheme:dark){:root{--bg:#0f1218;--fg:#e8ebf0;--mut:#9aa4b2;--card:#181d27;--line:#2a3140;--acc:#4d8dff;--accfg:#0b0f16}}
:root[data-theme=light]{color-scheme:light;--bg:#fff;--fg:#14171c;--mut:#566070;--card:#f2f4f8;--line:#d5dae3;--acc:#2563eb;--accfg:#fff}
:root[data-theme=dark]{color-scheme:dark;--bg:#0f1218;--fg:#e8ebf0;--mut:#9aa4b2;--card:#181d27;--line:#2a3140;--acc:#4d8dff;--accfg:#0b0f16}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--fg);font:16px/1.55 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
a{color:var(--acc)}:focus-visible{outline:3px solid var(--acc);outline-offset:2px}
button,.btn{font:inherit;cursor:pointer;border:1px solid var(--line);background:var(--card);color:var(--fg);border-radius:8px;padding:.45rem .8rem}
button:hover,.btn:hover{border-color:var(--acc)}.primary{background:var(--acc);color:var(--accfg);border-color:var(--acc)}
.sr{position:absolute;left:-9999px}`

const landingCSS = baseCSS + `
main{max-width:52rem;margin:0 auto;padding:2rem 1.25rem 4rem}
h1{font-size:2.2rem;line-height:1.15;margin:.2rem 0}h2{margin-top:2.4rem}.lead{font-size:1.2rem;color:var(--mut)}
#drop{display:block;margin:1.6rem 0 .6rem;padding:2.4rem 1rem;border:2px dashed var(--line);border-radius:14px;text-align:center;background:var(--card);cursor:pointer}
#drop.over,#drop:focus-within{border-color:var(--acc)}#drop input{position:absolute;opacity:0;width:1px;height:1px}
#engine{font-size:.9rem;color:var(--mut)}#engine[data-state=ready]::before{content:"● ";color:#22a06b}
ul.f{padding-left:1.1rem}kbd{background:var(--card);border:1px solid var(--line);border-bottom-width:2px;border-radius:5px;padding:0 .35rem;font:.85em ui-monospace,monospace}
table{border-collapse:collapse}td,th{padding:.25rem .9rem .25rem 0;text-align:left;vertical-align:top}footer{margin-top:3rem;color:var(--mut);font-size:.9rem}`

const editorCSS = baseCSS + `
html,body{height:100%;overflow:hidden}body{display:flex;flex-direction:column}
#bar{display:flex;gap:.4rem;flex-wrap:wrap;align-items:center;padding:.4rem .6rem;border-bottom:1px solid var(--line);background:var(--card)}
#bar .sp{flex:1}#bar h1{font-size:1rem;margin:0 .6rem 0 0}
#mygo{flex:1;min-height:0;position:relative}#loading{position:absolute;inset:0;display:grid;place-items:center;color:var(--mut);pointer-events:none}
#preview{position:fixed;display:none;pointer-events:none;z-index:2;border-radius:2px}
#status{padding:.2rem .7rem;font-size:.85rem;color:var(--mut);border-top:1px solid var(--line);min-height:1.7rem}
dialog{background:var(--bg);color:var(--fg);border:1px solid var(--line);border-radius:12px;max-width:30rem}
kbd{background:var(--card);border:1px solid var(--line);border-radius:5px;padding:0 .35rem;font:.85em ui-monospace,monospace}td{padding:.15rem .8rem .15rem 0}`

var shortcuts = [][2]string{
	{"Space", "Play / pause"}, {"S", "Split the clip at the playhead"}, {"Delete", "Delete the selected clip"},
	{"← / →", "Nudge the playhead 0.1 s"}, {"Ctrl/⌘ Z", "Undo"}, {"Ctrl/⌘ Shift Z", "Redo"},
	{"Ctrl/⌘ + wheel", "Zoom the timeline"}, {"Drag a clip", "Move it (snaps to the playhead and other clips)"},
	{"Drag a clip edge", "Trim"}, {"Click the ruler", "Move the playhead"},
}

func render(n g.Node) ([]byte, error) {
	var b bytes.Buffer
	if err := n.Render(&b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func head(page, css string) g.Node {
	return Head(
		Meta(Charset("utf-8")),
		Meta(Name("viewport"), Content("width=device-width, initial-scale=1")),
		TitleEl(g.Text(page)),
		Meta(Name("description"), Content(desc)),
		Meta(Name("theme-color"), Content("#2563eb")),
		Link(Rel("icon"), Href("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E%3Crect width='32' height='32' rx='7' fill='%232563eb'/%3E%3Cpath d='M12 9l12 7-12 7z' fill='white'/%3E%3C/svg%3E")),
		StyleEl(g.Raw(css)),
	)
}

// Landing renders / : the launcher.
func Landing() ([]byte, error) {
	rows := make([]g.Node, 0, len(shortcuts))
	for _, s := range shortcuts {
		rows = append(rows, Tr(Th(Scope("row"), Kbd(g.Text(s[0]))), Td(g.Text(s[1]))))
	}
	page := HTML(Lang("en"),
		head(title, landingCSS),
		Body(
			A(Href("#main"), Class("sr"), g.Text("Skip to content")),
			Main(ID("main"),
				H1(g.Text("Super Simple Video Editor")),
				P(Class("lead"), g.Text("Cut, trim, add text and background music, then export an MP4. It all happens on your device.")),
				Label(ID("drop"), g.Attr("for", "files"),
					Strong(g.Text("Drop video, audio or image files here")),
					Br(), g.Text("or press to choose files"),
					Input(ID("files"), Type("file"), Multiple(), Accept("video/*,audio/*,image/*")),
				),
				P(A(Class("btn primary"), Href("/editor/"), g.Text("Open the editor")), g.Text(" "), Span(ID("engine"), g.Attr("role", "status"), g.Text("Loading the editor engine in the background…"))),
				H2(g.Text("Private by design")),
				P(g.Text("Your videos never leave this device. There is no upload, no account, no analytics and no third-party request: the editor and the video encoder run locally in your browser, and projects are saved as files you keep.")),
				H2(g.Text("What you can do")),
				Ul(Class("f"),
					Li(g.Text("Arrange clips and photos on a three-track timeline: video, audio and background music.")),
					Li(g.Text("Trim, split, move and delete clips with snapping, undo and redo.")),
					Li(g.Text("Add text overlays with fade-in and fade-out; set volume and mute per track.")),
					Li(g.Text("Export MP4 (H.264 + AAC) using your computer's hardware encoder through WebCodecs.")),
					Li(g.Text("Save and reopen projects as small JSON files.")),
				),
				H2(g.Text("Keyboard shortcuts")),
				Table(Caption(Class("sr"), g.Text("Keyboard shortcuts")), TBody(g.Group(rows))),
				Footer(P(g.Text("SSVE is open source. Exporting needs a browser with WebCodecs (recent Chrome, Edge or Safari); editing works everywhere WebAssembly and WebGL 2 do."))),
			),
			NoScript(P(g.Text("The editor needs JavaScript and WebAssembly."))),
			Script(Src("/landing.js"), Defer()),
		),
	)
	return render(g.Group([]g.Node{Doctype(page)}))
}

// Editor renders /editor/ : chrome around the MyGo canvas.
func Editor() ([]byte, error) {
	btn := func(id, label, aria string, primary bool) g.Node {
		return Button(ID(id), Type("button"), g.If(primary, Class("primary")), g.If(aria != "", g.Attr("aria-label", aria)), g.Text(label))
	}
	rows := make([]g.Node, 0, len(shortcuts))
	for _, s := range shortcuts {
		rows = append(rows, Tr(Td(Kbd(g.Text(s[0]))), Td(g.Text(s[1]))))
	}
	page := HTML(Lang("en"),
		head("Editor – "+title, editorCSS),
		Body(
			Div(ID("bar"), g.Attr("role", "toolbar"), g.Attr("aria-label", "Editor toolbar"),
				H1(g.Text("SSVE")),
				btn("btn-open", "Open clips", "Open video, audio or image files", true),
				btn("btn-save", "Save project", "", false),
				btn("btn-load", "Load project", "", false),
				btn("btn-export", "Export MP4", "Export the timeline as an MP4 video", true),
				Span(Class("sp")),
				btn("btn-shortcuts", "Shortcuts", "Show keyboard shortcuts", false),
				btn("btn-theme", "Theme: auto", "Change colour theme", false),
				A(Href("/"), g.Text("Home")),
			),
			Div(ID("mygo"), g.Attr("role", "application"), g.Attr("aria-label", "Video editor"),
				Div(ID("loading"), g.Text("Loading the editor engine…")),
			),
			Canvas(ID("preview"), g.Attr("aria-hidden", "true")),
			Div(ID("status"), g.Attr("role", "status"), g.Attr("aria-live", "polite")),
			Input(ID("file-input"), Type("file"), Multiple(), Accept("video/*,audio/*,image/*"), Class("sr"), TabIndex("-1"), g.Attr("aria-hidden", "true")),
			Input(ID("project-input"), Type("file"), Accept(".json,application/json"), Class("sr"), TabIndex("-1"), g.Attr("aria-hidden", "true")),
			g.El("dialog", ID("shortcuts"), g.Attr("aria-labelledby", "sc-title"),
				H2(ID("sc-title"), g.Text("Keyboard shortcuts")),
				Table(TBody(g.Group(rows))),
				Button(ID("btn-shortcuts-close"), Type("button"), g.Text("Close")),
			),
			NoScript(P(g.Text("The editor needs JavaScript and WebAssembly."))),
			Script(Src("wasm_exec.js")),
			Script(Src("bridge.js"), Defer()),
		),
	)
	return render(g.Group([]g.Node{Doctype(page)}))
}
