package site

import (
	"bytes"

	g "maragu.dev/gomponents"
	. "maragu.dev/gomponents/html"
)

const (
	siteName = "SSVE – Super Simple Video Editor"

	landingDesc  = "A free video editor that runs entirely in your browser. Cut, trim, add text and music, and export MP4 on your own device. Nothing is uploaded."
	editorDesc   = "The SSVE editor: a four-track timeline with text overlays and MP4 export, running on your own device. Your media is never uploaded."
	notFoundDesc = "This page does not exist. SSVE is a free video editor that runs in your browser."
)

// One small sheet inside each page: no request for a stylesheet. The
// colors are checked against WCAG AA (4.5:1 for text) in both themes.
const baseCSS = `:root{color-scheme:light dark;--bg:#fff;--fg:#14171c;--mut:#566070;--card:#f2f4f8;--line:#d5dae3;--acc:#2563eb;--accfg:#fff}
@media(prefers-color-scheme:dark){:root{--bg:#0f1218;--fg:#e8ebf0;--mut:#9aa4b2;--card:#181d27;--line:#2a3140;--acc:#4d8dff;--accfg:#0b0f16}}
:root[data-theme=light]{color-scheme:light;--bg:#fff;--fg:#14171c;--mut:#566070;--card:#f2f4f8;--line:#d5dae3;--acc:#2563eb;--accfg:#fff}
:root[data-theme=dark]{color-scheme:dark;--bg:#0f1218;--fg:#e8ebf0;--mut:#9aa4b2;--card:#181d27;--line:#2a3140;--acc:#4d8dff;--accfg:#0b0f16}
*{box-sizing:border-box}[hidden]{display:none!important}
body{margin:0;background:var(--bg);color:var(--fg);font:16px/1.55 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
a{color:var(--acc)}:focus-visible{outline:3px solid var(--acc);outline-offset:2px}
button,.btn{font:inherit;cursor:pointer;border:1px solid var(--line);background:var(--card);color:var(--fg);border-radius:8px;padding:.45rem .8rem}
.btn{display:inline-block;text-decoration:none}button:hover,.btn:hover{border-color:var(--acc)}button:disabled{opacity:.55;cursor:default}
.primary{background:var(--acc);color:var(--accfg);border-color:var(--acc)}
.sr{position:absolute;left:-9999px}.sr:focus-visible{left:.5rem;top:.5rem;z-index:30;padding:.45rem .8rem;background:var(--bg);border-radius:8px}
kbd{background:var(--card);border:1px solid var(--line);border-bottom-width:2px;border-radius:5px;padding:0 .35rem;font:.85em ui-monospace,monospace}
.notice{margin:0;padding:.6rem .9rem;background:var(--card);border-bottom:1px solid var(--line)}`

const landingCSS = baseCSS + `
main{max-width:52rem;margin:0 auto;padding:2rem 1.25rem 4rem}
h1{font-size:2.2rem;line-height:1.15;margin:.2rem 0}h2{margin-top:2.4rem}.lead{font-size:1.2rem;color:var(--mut)}
#drop{display:block;margin:1.6rem 0 .6rem;padding:2.4rem 1rem;border:2px dashed var(--line);border-radius:14px;text-align:center;background:var(--card);cursor:pointer}
#drop.over,#drop:focus-within{border-color:var(--acc)}#drop input{position:absolute;opacity:0;width:1px;height:1px}
#engine,#handoff{font-size:.9rem;color:var(--mut)}#engine[data-state=ready]::before{content:"● ";color:#15803d}#handoff:empty{display:none}
ul.f{padding-left:1.1rem}table{border-collapse:collapse}td,th{padding:.25rem .9rem .25rem 0;text-align:left;vertical-align:top;font-weight:400}
footer{margin-top:3rem;color:var(--mut);font-size:.9rem}`

const editorCSS = baseCSS + `
html,body{height:100%;overflow:hidden}body{display:flex;flex-direction:column}
#bar{display:flex;gap:.4rem;flex-wrap:wrap;align-items:center;padding:.4rem .6rem;border-bottom:1px solid var(--line);background:var(--card)}
#bar .sp{flex:1}#bar .gap{width:.5rem}#bar h1{font-size:1rem;margin:0 .6rem 0 0}#bar button{padding:.3rem .65rem}
#narrow{display:none;font-size:.9rem}@media(max-width:759px){#narrow{display:block}}
#mygo{flex:1;min-height:0;position:relative}#loading{position:absolute;inset:0;display:grid;place-items:center;color:var(--mut);pointer-events:none}
#preview{position:fixed;display:none;pointer-events:none;z-index:2;border-radius:2px}
#foot{display:flex;gap:1rem;align-items:baseline;padding:.2rem .7rem;font-size:.85rem;color:var(--mut);border-top:1px solid var(--line);min-height:1.7rem}
#status{flex:1;min-width:0}#foot nav{white-space:nowrap}
dialog{background:var(--bg);color:var(--fg);border:1px solid var(--line);border-radius:12px;max-width:32rem;padding:1.2rem}dialog::backdrop{background:rgba(0,0,0,.5)}
dialog h2{margin:0 0 .6rem;font-size:1.15rem}dialog .muted{color:var(--mut);font-size:.85rem;margin:.4rem 0}progress{display:block;width:22rem;max-width:100%;height:1rem;margin:.8rem 0;accent-color:var(--acc)}
th,td{padding:.15rem .8rem .15rem 0;text-align:left;vertical-align:top;font-weight:400}
#fatal{position:fixed;inset:0;z-index:20;display:grid;place-items:center;background:rgba(0,0,0,.6)}
#fatal div{background:var(--bg);border:1px solid var(--line);border-radius:12px;max-width:30rem;padding:1.2rem;margin:1rem}`

const notFoundCSS = baseCSS + `
main{max-width:40rem;margin:0 auto;padding:4rem 1.25rem}h1{font-size:2rem;margin:0 0 .5rem}`

// shortcuts are the keys of the editor, as both pages list them.
var shortcuts = [][2]string{
	{"Space", "Play or pause"},
	{"S", "Split the clip at the playhead"},
	{"Delete or Backspace", "Delete the selected clip"},
	{"← / →", "Move the playhead by 0.1 s"},
	{"Ctrl/⌘ Z", "Undo"},
	{"Ctrl/⌘ Shift Z, or Ctrl Y", "Redo"},
	{"Ctrl/⌘ + wheel", "Zoom the timeline"},
	{"Wheel", "Scroll the timeline"},
	{"Drag a clip", "Move it, also to another track of its kind; it snaps to the playhead and to other clips"},
	{"Drag the edge of a clip", "Trim it"},
	{"Click the ruler", "Move the playhead"},
}

// tools are the buttons of the editor's bar that run a command of the
// editor (internal/editor: Command). What a button shows is its name.
var tools = []struct {
	cmd, label string
	primary    bool
	gapBefore  bool
}{
	{cmd: "open", label: "Open media", primary: true},
	{cmd: "text", label: "Add text"},
	{cmd: "play", label: "Play", gapBefore: true},
	{cmd: "split", label: "Split"},
	{cmd: "delete", label: "Delete"},
	{cmd: "undo", label: "Undo"},
	{cmd: "redo", label: "Redo"},
	{cmd: "save", label: "Save project", gapBefore: true},
	{cmd: "load", label: "Load project"},
	{cmd: "export", label: "Export MP4", primary: true},
}

// page is what the head of a page says about it.
type page struct {
	title, desc string
	path        string // from the origin; "" for a page with no address of its own
	css         string
	listed      bool // whether search engines may list it
}

func render(n g.Node) ([]byte, error) {
	var b bytes.Buffer
	if err := n.Render(&b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func property(name, content string) g.Node {
	return Meta(g.Attr("property", name), Content(content))
}

func head(p page, r refs) g.Node {
	nodes := []g.Node{
		Meta(Charset("utf-8")),
		Meta(Name("viewport"), Content("width=device-width, initial-scale=1")),
		TitleEl(g.Text(p.title)),
		Meta(Name("description"), Content(p.desc)),
		g.If(!p.listed, Meta(Name("robots"), Content("noindex"))),
		Meta(Name("theme-color"), Content("#2563eb")),
		Link(Rel("icon"), Href(r.favicon), g.Attr("sizes", "48x48")),
		Link(Rel("icon"), Href(r.icon), Type("image/svg+xml")),
		Link(Rel("apple-touch-icon"), Href(r.touch)),
		Link(Rel("manifest"), Href(r.manifest)),
	}
	if p.path != "" {
		url := Origin + p.path
		nodes = append(nodes,
			Link(Rel("canonical"), Href(url)),
			property("og:type", "website"),
			property("og:site_name", "SSVE"),
			property("og:title", p.title),
			property("og:description", p.desc),
			property("og:url", url),
			property("og:image", Origin+r.og),
			property("og:image:type", "image/png"),
			property("og:image:width", "1200"),
			property("og:image:height", "630"),
			property("og:image:alt", "SSVE, the Super Simple Video Editor: a timeline with video, audio, music and text tracks"),
			Meta(Name("twitter:card"), Content("summary_large_image")),
			Meta(Name("twitter:title"), Content(p.title)),
			Meta(Name("twitter:description"), Content(p.desc)),
			Meta(Name("twitter:image"), Content(Origin+r.og)),
		)
	}
	nodes = append(nodes, StyleEl(g.Raw(p.css)))
	return Head(nodes...)
}

// license is the notice both pages end with: the site is AGPL software, so
// whoever uses it is told where its source is.
func license() g.Node {
	return g.Group{
		g.Text("SSVE is free software under the "),
		A(Href(Repo+"/blob/main/LICENSE"), g.Text("AGPL-3.0")),
		g.Text(" license: "),
		A(Href(Repo), g.Text("source code")),
		g.Text(" · "),
		A(Href("/licenses.txt"), g.Text("third-party licenses")),
	}
}

func noScript() g.Node {
	return NoScript(P(Class("notice"), g.Text("SSVE needs JavaScript and WebAssembly: the editor is a program that runs in this page, on your device. Turn JavaScript on for this site to use it.")))
}

func shortcutRows() g.Node {
	rows := make(g.Group, 0, len(shortcuts))
	for _, s := range shortcuts {
		rows = append(rows, Tr(Th(Scope("row"), Kbd(g.Text(s[0]))), Td(g.Text(s[1]))))
	}
	return rows
}

// landingPage is / : what SSVE is, and the way into the editor.
func landingPage(r refs) ([]byte, error) {
	p := page{title: siteName, desc: landingDesc, path: "/", css: landingCSS, listed: true}
	return render(Doctype(HTML(Lang("en"),
		head(p, r),
		Body(
			A(Href("#main"), Class("sr"), g.Text("Skip to content")),
			noScript(),
			Main(ID("main"),
				H1(g.Text("Super Simple Video Editor")),
				P(Class("lead"), g.Text("Cut, trim, add text and background music, then export an MP4. It all happens on your device.")),
				Label(ID("drop"), For("files"),
					Strong(g.Text("Drop video, audio or image files here")),
					Br(), g.Text("or press to choose files"),
					Input(ID("files"), Type("file"), Multiple(), Accept("video/*,audio/*,image/*")),
				),
				P(ID("handoff"), Role("status")),
				P(
					A(Class("btn primary"), Href("/editor/"), g.Text("Open the editor")),
					g.Text(" "),
					Span(ID("engine"), Role("status")),
				),
				H2(g.Text("Private by design")),
				P(g.Text("Your videos never leave this device. There is no upload, no account, no analytics and no third-party request: the editor and the video encoder run locally in your browser, and projects are saved as files you keep.")),
				H2(g.Text("What you can do")),
				Ul(Class("f"),
					Li(g.Text("Arrange clips and photos on a four-track timeline: Video, Audio, Music and Text.")),
					Li(g.Text("Trim, split, move and delete clips with snapping, undo and redo.")),
					Li(g.Text("Add text overlays with fade-in and fade-out; set the volume of each track, or mute it.")),
					Li(g.Text("Export MP4 with WebCodecs H.264 + AAC/Opus, encoded by your own computer.")),
					Li(g.Text("Save a project as a small JSON file. Open it later, add the same media files, and they are linked again.")),
				),
				H2(g.Text("Keyboard shortcuts")),
				Table(Caption(Class("sr"), g.Text("Keyboard shortcuts of the editor")), TBody(shortcutRows())),
				Footer(
					P(g.Text("Exporting needs a browser with WebCodecs (a recent Chrome, Edge, Safari or Firefox). Editing works wherever WebAssembly and WebGL 2 do, on a screen at least 760 pixels wide.")),
					P(license()),
				),
			),
			Script(Src(r.landing), Data("wasm", r.wasm), Defer()),
		),
	)))
}

// editorPage is /editor/ : the page around the editor's canvas. Its bar is
// made of real buttons, each named by what it shows; the editor itself
// draws everything below it.
func editorPage(r refs) ([]byte, error) {
	p := page{title: "Editor – SSVE", desc: editorDesc, path: "/editor/", css: editorCSS}
	bar := g.Group{H1(g.Text("SSVE"))}
	for _, t := range tools {
		bar = append(bar,
			g.If(t.gapBefore, Span(Class("gap"))),
			Button(Type("button"), g.If(t.cmd == "play", ID("btn-play")), g.If(t.primary, Class("primary")), Data("cmd", t.cmd), g.Text(t.label)),
		)
	}
	bar = append(bar,
		Span(Class("sp")),
		Button(ID("btn-shortcuts"), Type("button"), g.Text("Shortcuts")),
		Button(ID("btn-theme"), Type("button"), g.Text("Theme: auto")),
		A(Href("/"), g.Text("Home")),
	)
	return render(Doctype(HTML(Lang("en"),
		head(p, r),
		Body(
			noScript(),
			Header(ID("bar"), bar),
			P(ID("narrow"), Class("notice"), g.Text("The editor is made for a screen at least 760 pixels wide. On this one its panels overlap: turn the device sideways, or use a larger screen.")),
			Div(ID("mygo"), Role("application"), Aria("label", "Video editor"),
				Div(ID("loading"), g.Text("Loading the editor…")),
			),
			Canvas(ID("preview"), Aria("hidden", "true")),
			Footer(ID("foot"),
				Div(ID("status"), Role("status"), Aria("live", "polite")),
				Nav(Aria("label", "About"), license()),
			),
			Input(ID("file-input"), Type("file"), Multiple(), Accept("video/*,audio/*,image/*"), g.Attr("hidden"), Aria("label", "Media files")),
			Input(ID("project-input"), Type("file"), Accept(".json,.ssve,application/json"), g.Attr("hidden"), Aria("label", "Project file")),
			Dialog(ID("shortcuts"), Aria("labelledby", "shortcuts-title"),
				H2(ID("shortcuts-title"), g.Text("Keyboard shortcuts")),
				Table(TBody(shortcutRows())),
				P(Button(ID("btn-shortcuts-close"), Type("button"), g.Text("Close"))),
			),
			Dialog(ID("export-dialog"), Aria("labelledby", "export-title"),
				H2(ID("export-title"), g.Text("Exporting")),
				P(ID("export-step"), g.Text("Getting ready…")),
				Progress(ID("export-progress"), Max("1"), Aria("labelledby", "export-title")),
				P(Class("muted"), g.Text("Keep this tab in front: a browser slows down the work of a tab in the background.")),
				P(Button(ID("export-cancel"), Type("button"), g.Text("Cancel"))),
			),
			Div(ID("fatal"), Role("alert"), g.Attr("hidden"),
				Div(
					P(ID("fatal-text")),
					P(Button(ID("fatal-reload"), Type("button"), Class("primary"), g.Text("Reload the page"))),
				),
			),
			Script(Src(r.wasmExec), Defer()),
			Script(Src(r.bridge), Data("wasm", r.wasm), Defer()),
		),
	)))
}

// notFoundPage is /404.html, which the host serves for every address that
// is no file.
func notFoundPage(r refs) ([]byte, error) {
	p := page{title: "Page not found – SSVE", desc: notFoundDesc, css: notFoundCSS}
	return render(Doctype(HTML(Lang("en"),
		head(p, r),
		Body(
			Main(
				H1(g.Text("Page not found")),
				P(g.Text("There is nothing at this address.")),
				P(
					A(Class("btn primary"), Href("/editor/"), g.Text("Open the editor")),
					g.Text(" "),
					A(Class("btn"), Href("/"), g.Text("Go to the start page")),
				),
			),
		),
	)))
}
