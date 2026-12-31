package site

import (
	"bytes"
	"fmt"
	"strings"

	g "maragu.dev/gomponents"
	. "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/ssve.org/internal/palette"
)

const (
	siteName = "SSVE – Super Simple Video Editor"

	landingDesc  = "A free video editor that runs entirely in your browser. Cut, trim, add text and music, and export MP4 on your own device. Nothing is uploaded."
	editorDesc   = "The SSVE editor: a four-track timeline with text overlays and MP4 export, running on your own device. Your media is never uploaded."
	notFoundDesc = "This page does not exist. SSVE is a free video editor that runs in your browser."
)

// shortcut is one line of the lists of shortcuts: what is pressed, or done
// with the mouse, and what that does.
type shortcut struct {
	// keys are the keys, apart by spaces, with "or" between two ways of
	// pressing; mouse is what the pointer does, alone or with the keys held.
	keys, mouse string
	does        string
}

// shortcuts are the keys of the editor and what the mouse does on its
// timeline, as both pages list them, in groups.
var shortcuts = []struct {
	name string
	list []shortcut
}{
	{"Playback", []shortcut{
		{keys: "Space", does: "Play or pause"},
		{keys: "← →", does: "Step one frame back or forward"},
		{keys: "Shift ← →", does: "Jump one second"},
		{keys: "Home End", does: "Go to the start or the end"},
	}},
	{"Editing", []shortcut{
		{keys: "S", does: "Split the clip at the playhead"},
		{keys: "Delete or Backspace", does: "Delete the selected clip"},
		{keys: "Ctrl/⌘ Z", does: "Undo"},
		{keys: "Ctrl/⌘ Shift Z or Ctrl Y", does: "Redo"},
		{keys: "Esc", does: "Cancel a drag, or deselect"},
	}},
	{"Timeline", []shortcut{
		{keys: "+ −", does: "Zoom in or out"},
		{keys: "F", does: "Fit the whole film"},
		{keys: "Ctrl/⌘", mouse: "wheel", does: "Zoom at the pointer"},
		{mouse: "Wheel", does: "Scroll"},
		{mouse: "Drag a clip", does: "Move it; it snaps to the playhead and to other clips"},
		{mouse: "Drag a clip up or down", does: "Move it to another track of its kind"},
		{mouse: "Drag an end of a clip", does: "Trim it"},
		{mouse: "Click the ruler", does: "Move the playhead"},
	}},
	{"Project", []shortcut{
		{keys: "Ctrl/⌘ S", does: "Save the project"},
		{keys: "?", does: "Show this list in the editor"},
		{keys: "F6", does: "Move between toolbar and editor"},
	}},
}

// tool is a button of the editor's bar that runs a command of the editor
// (internal/editor: Command). What a button shows is its name.
type tool struct {
	cmd, label string
	hint       string // what it does, with its key
	// idle is a command with nothing to do in an empty project. The editor
	// says when that changes (bridge.js: SSVE.toolbar).
	idle bool
}

// The buttons of the bar, in the groups a thin line parts. Play is a button
// too, for who cannot see the one under the preview: it shows when the
// keyboard reaches it.
var (
	toolsMedia   = []tool{{cmd: "open", label: "Open media", hint: "Add video, pictures or sound"}, {cmd: "text", label: "Add text", hint: "Add a text at the playhead"}}
	toolPlay     = tool{cmd: "play", label: "Play", hint: "Play or pause (Space)"}
	toolsHistory = []tool{{cmd: "undo", label: "Undo", hint: "Undo (Ctrl/⌘ Z)", idle: true}, {cmd: "redo", label: "Redo", hint: "Redo (Ctrl/⌘ Shift Z)", idle: true}}
	toolsClip    = []tool{{cmd: "split", label: "Split", hint: "Split the clip at the playhead (S)", idle: true}, {cmd: "delete", label: "Delete", hint: "Delete the selected clip (Delete)", idle: true}}
	toolsProject = []tool{{cmd: "save", label: "Save project", hint: "Save the project as a file (Ctrl/⌘ S)"}, {cmd: "load", label: "Load project", hint: "Open a project file"}}
	toolExport   = tool{cmd: "export", label: "Export MP4", hint: "Make the film"}
)

// formats are the sizes of film the export offers: those of
// internal/editor: Formats, with the shape each is drawn as.
var formats = []struct {
	name          string
	width, height int
	shape         string
}{
	{"1080p 16:9", 1920, 1080, "r169"},
	{"720p 16:9", 1280, 720, "r169"},
	{"Vertical 9:16", 1080, 1920, "r916"},
	{"Square 1:1", 1080, 1080, "r11"},
}

// qualities are how finely the film is encoded (bridge.js: QUALITY).
var qualities = []struct{ value, name, hint string }{
	{"standard", "Standard", "Smaller file"},
	{"high", "High", "Sharper picture"},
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
		// The browser's own bars take the colour of the page behind them.
		Meta(Name("theme-color"), Content(palette.Light.Background), g.Attr("media", "(prefers-color-scheme: light)")),
		Meta(Name("theme-color"), Content(palette.Dark.Background), g.Attr("media", "(prefers-color-scheme: dark)")),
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
	nodes = append(nodes,
		StyleEl(g.Raw(p.css)),
		// The look the visitor chose is set before the page is painted: this
		// script is small, and waited for.
		Script(Src(r.theme)),
	)
	return Head(nodes...)
}

// brand is the site's mark and name, as a link to the landing page.
func brand() g.Node {
	return A(Class("brand"), Href("/"), g.Raw(markArt), g.Text("SSVE"))
}

// themeButton changes the look of the site: as the system has it, light,
// or dark (theme.js). What it shows after its mark is the look chosen.
func themeButton() g.Node {
	return Button(ID("btn-theme"), Type("button"), Title("Change the look: as the system, light or dark"),
		g.Raw(themeArt), Span(Class("vh"), g.Text("Theme: ")), Span(ID("theme-name"), g.Text("Auto")))
}

// license is the notice the pages end with: the site is AGPL software, so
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

// pressed writes what a shortcut is pressed with: each key on a key cap.
func pressed(s shortcut) g.Node {
	var out g.Group
	for i, k := range strings.Fields(s.keys) {
		if i > 0 {
			out = append(out, g.Text(" "))
		}
		if k == "or" {
			out = append(out, g.Text("or"))
			continue
		}
		out = append(out, Kbd(g.Text(k)))
	}
	if s.keys != "" && s.mouse != "" {
		out = append(out, g.Text(" + "))
	}
	return append(out, g.Text(s.mouse))
}

// shortcutLists is every group of shortcuts as a table under its name. On
// the landing page each is a card.
func shortcutLists(card bool) g.Node {
	lists := make(g.Group, 0, len(shortcuts))
	for _, group := range shortcuts {
		rows := make(g.Group, 0, len(group.list))
		for _, s := range group.list {
			rows = append(rows, Tr(Th(Scope("row"), pressed(s)), Td(g.Text(s.does))))
		}
		lists = append(lists, Section(g.If(card, Class("card")), H3(g.Text(group.name)), Table(TBody(rows))))
	}
	return Div(Class("keys"), lists)
}

// feature is one card of what the editor does.
func feature(dot, title, text string) g.Node {
	return Li(Class("card"), H3(Span(Class("dot "+dot)), g.Text(title)), P(g.Text(text)))
}

// landingPage is / : what SSVE is, and the way into the editor.
func landingPage(r refs) ([]byte, error) {
	p := page{title: siteName, desc: landingDesc, path: "/", css: landingCSS, listed: true}
	checks := make(g.Group, 0, 4)
	for _, c := range []string{"No upload", "No account", "No analytics", "No third-party requests"} {
		checks = append(checks, Li(g.Raw(checkArt), g.Text(c)))
	}
	return render(Doctype(HTML(Lang("en"),
		head(p, r),
		Body(
			A(Href("#main"), Class("sr"), g.Text("Skip to content")),
			noScript(),
			Header(Class("wrap top"),
				brand(),
				Nav(Aria("label", "Site"),
					A(Class("link"), Href("#features"), g.Text("Features")),
					A(Class("link"), Href("#shortcuts"), g.Text("Shortcuts")),
					A(Class("link"), Href(Repo), g.Text("Source")),
					themeButton(),
					A(Class("btn"), Href("/editor/"), g.Text("Open editor")),
				),
			),
			Main(ID("main"), Class("wrap"),
				Div(Class("hero"),
					Div(
						P(Class("eyebrow"), g.Text("Free · private · no account")),
						H1(g.Text("Super Simple Video Editor")),
						P(Class("lead"), g.Text("Cut, trim, add text and background music, then export an MP4. It all happens on your device.")),
						P(Class("cta"),
							A(Class("btn primary big"), Href("/editor/"), g.Text("Open editor")),
							Span(ID("engine"), Role("status")),
						),
						Label(ID("drop"), For("files"),
							Span(Class("tile"), g.Raw(dropArt)),
							Span(
								Strong(g.Text("Drop video, audio or image files here")),
								Small(g.Text("or browse for them. They open in the editor and never leave this device.")),
							),
							Input(ID("files"), Type("file"), Multiple(), Accept("video/*,audio/*,image/*")),
						),
						P(ID("handoff"), Role("status")),
					),
					Figure(Class("art"), g.Raw(editorArt())),
				),
				Section(Class("card private"), Aria("labelledby", "private"),
					Div(
						H2(ID("private"), g.Text("Private by design")),
						P(g.Text("Your videos never leave this device. The editor and the video encoder run locally in your browser, and projects are saved as files you keep.")),
					),
					Ul(Class("checks"), checks),
				),
				Section(ID("features"), Aria("labelledby", "features-title"),
					H2(ID("features-title"), g.Text("What you can do")),
					P(Class("sub"), g.Text("Everything a short film needs, and nothing to learn first.")),
					Ul(Class("grid"),
						feature("d1", "A four-track timeline", "Video, Audio, Music and Text: a track for each part of a film, with photos beside the video clips."),
						feature("d2", "Trim, split and snap", "Drag a clip to move it, or one of its ends to trim it. A guide shows where it snaps, and undo takes back any step."),
						feature("d3", "Clean titles", "Titles in three sizes, three positions and five colors, with a readable backdrop and soft fades."),
						feature("d4", "Sound in balance", "Set the volume of the clips, the voice and the music one by one, or mute any of them."),
						feature("d5", "MP4 in four formats", "1080p, 720p, vertical or square, in two qualities. WebCodecs H.264 + AAC/Opus, encoded on your device."),
						feature("d6", "Projects are files", "Save a project as a small JSON file. Open it later, add the same media files, and they are linked again."),
					),
				),
				Section(ID("shortcuts"), Aria("labelledby", "shortcuts-title"),
					H2(ID("shortcuts-title"), g.Text("Keyboard shortcuts")),
					P(Class("sub"), g.Text("Each of them is also a button, a drag or a click.")),
					shortcutLists(true),
				),
			),
			Footer(Class("wrap"),
				Div(Class("foot"),
					P(g.Text("Exporting needs a browser with WebCodecs (a recent Chrome, Edge, Safari or Firefox). Editing works wherever WebAssembly and WebGL 2 do, on a screen at least 760 pixels wide.")),
					P(license()),
				),
			),
			Script(Src(r.landing), Data("wasm", r.wasm), Defer()),
		),
	)))
}

// barButton is a button of the editor's bar. Its command comes last in its
// tag, after what it is and how it looks.
func barButton(t tool, more ...g.Node) g.Node {
	nodes := []g.Node{Type("button")}
	nodes = append(nodes, more...)
	nodes = append(nodes, Title(t.hint), g.If(t.idle, Aria("disabled", "true")), Data("cmd", t.cmd), g.Text(t.label))
	return Button(nodes...)
}

// choice is one of a set of options of a dialog: a radio button drawn as a
// card, named by what the card says.
func choice(set, value, class string, checked bool, body ...g.Node) g.Node {
	return Label(Class(strings.TrimSpace("opt "+class)),
		Input(Type("radio"), Name(set), Value(value), g.If(checked, Checked())),
		Span(body...),
	)
}

// editorPage is /editor/ : the page around the editor's canvas. Its bar is
// made of real buttons, each named by what it shows; the editor itself
// draws everything below it, in the same colours and type.
func editorPage(r refs) ([]byte, error) {
	p := page{title: "Editor – SSVE", desc: editorDesc, path: "/editor/", css: editorCSS}
	sep := func() g.Node { return Span(Class("sep")) }
	buttons := func(tools []tool) g.Group {
		out := make(g.Group, 0, len(tools))
		for _, t := range tools {
			out = append(out, barButton(t))
		}
		return out
	}
	// The bar has two halves: what makes the film, at its start, and what
	// keeps and shows it, at its end. A window too narrow for both in one
	// row has them in two.
	making := Div(Class("grp"),
		H1(brand()), sep(),
		buttons(toolsMedia), barButton(toolPlay, ID("btn-play"), Class("sr")), sep(),
		buttons(toolsHistory), sep(),
		buttons(toolsClip),
	)
	keeping := Div(Class("grp grp-end"),
		buttons(toolsProject), sep(),
		Button(ID("btn-shortcuts"), Type("button"), Title("Keyboard shortcuts (?)"), g.Text("Shortcuts")),
		themeButton(), sep(),
		barButton(toolExport, Class("primary")),
	)

	sizes := make(g.Group, 0, len(formats))
	for _, f := range formats {
		sizes = append(sizes, choice("export-format", fmt.Sprintf("%dx%d", f.width, f.height), "", false,
			I(Class("ar "+f.shape)), B(g.Text(f.name)), Small(g.Text(fmt.Sprintf("%d × %d", f.width, f.height)))))
	}
	grades := make(g.Group, 0, len(qualities))
	for i, q := range qualities {
		grades = append(grades, choice("export-quality", q.value, "plain", i == 0, B(g.Text(q.name)), Small(g.Text(q.hint))))
	}

	return render(Doctype(HTML(Lang("en"),
		head(p, r),
		Body(
			noScript(),
			Header(ID("bar"), making, keeping),
			P(ID("narrow"), Class("notice"), g.Text("The editor is made for a screen at least 760 pixels wide. On this one its panels overlap: turn the device sideways, or use a larger screen.")),
			Div(ID("mygo"), Role("application"), Aria("label", "Video editor"),
				Div(ID("loading"), g.Text("Loading the editor…")),
			),
			Canvas(ID("preview"), Aria("hidden", "true")),
			Footer(ID("foot"),
				Div(ID("status"), Role("status"), Aria("live", "polite")),
				Nav(Aria("label", "About"),
					A(Href(Repo+"/blob/main/LICENSE"), g.Text("AGPL-3.0")),
					g.Text(" · "),
					A(Href(Repo), g.Text("Source code")),
					g.Text(" · "),
					A(Href("/licenses.txt"), g.Text("Third-party licenses")),
				),
			),
			Input(ID("file-input"), Type("file"), Multiple(), Accept("video/*,audio/*,image/*"), g.Attr("hidden"), Aria("label", "Media files")),
			Input(ID("project-input"), Type("file"), Accept(".json,.ssve,application/json"), g.Attr("hidden"), Aria("label", "Project file")),
			Dialog(ID("shortcuts"), Aria("labelledby", "shortcuts-title"),
				H2(ID("shortcuts-title"), g.Text("Keyboard shortcuts")),
				shortcutLists(false),
				P(Class("end"),
					Span(Class("muted"), g.Text("Press "), Kbd(g.Text("?")), g.Text(" in the editor to see these again.")),
					Button(ID("btn-shortcuts-close"), Type("button"), g.Text("Close")),
				),
			),
			// The export is one dialog in two steps: what film to make, then
			// the making of it.
			Dialog(ID("export-dialog"), Aria("labelledby", "export-title"),
				H2(ID("export-title"), g.Text("Export MP4")),
				Div(ID("export-options"),
					FieldSet(Class("opts"), Legend(g.Text("Format")), sizes),
					FieldSet(Class("opts"), Legend(g.Text("Quality")), grades),
					P(ID("export-summary"), Class("muted num")),
					P(ID("export-plan"), Class("muted")),
					P(Class("end"),
						Button(ID("export-close"), Type("button"), g.Text("Close")),
						Button(ID("export-start"), Type("button"), Class("primary"), AutoFocus(), g.Text("Export MP4")),
					),
				),
				Div(ID("export-run"), TabIndex("-1"), g.Attr("hidden"),
					P(Class("line"), Span(ID("export-step"), g.Text("Getting ready…")), Span(ID("export-percent"), Class("num"))),
					Progress(ID("export-progress"), Max("1"), Aria("labelledby", "export-title")),
					Dl(Class("facts"),
						Dt(g.Text("Elapsed")), Dd(ID("export-elapsed"), g.Text("0:00")),
						Dt(g.Text("Remaining")), Dd(ID("export-eta"), g.Text("–")),
						Dt(g.Text("Codec")), Dd(ID("export-codec"), g.Text("–")),
					),
					P(Class("muted"), g.Text("Keep this tab in front: a browser slows down the work of a tab in the background.")),
					P(Class("end"), Button(ID("export-cancel"), Type("button"), g.Text("Cancel"))),
				),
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
				Div(Class("lost"),
					brand(),
					g.Raw(lostArt()),
					P(Class("code"), g.Text("Error 404")),
					H1(g.Text("Page not found")),
					P(g.Text("There is nothing at this address. The editor is one step away.")),
					P(Class("cta"),
						A(Class("btn primary"), Href("/editor/"), g.Text("Open editor")),
						A(Class("btn"), Href("/"), g.Text("Go to the start page")),
					),
				),
			),
		),
	)))
}
