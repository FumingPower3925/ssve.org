package site

import (
	"bytes"
	"fmt"
	"strings"

	g "maragu.dev/gomponents"
	. "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/ssve.org/internal/export"
	"github.com/FumingPower3925/ssve.org/internal/i18n"
	"github.com/FumingPower3925/ssve.org/internal/palette"
)

const (
	siteName = "SSVE – Super Simple Video Editor"

	landingDesc  = "A free video editor that runs entirely in your browser. Cut, trim, layer and mix on a multi-track timeline, and export MP4 on your own device. Nothing is uploaded."
	editorDesc   = "The SSVE editor: a multi-track timeline with waveforms, fades, text overlays and MP4 export, running on your own device. Your media is never uploaded."
	notFoundDesc = "This page does not exist. SSVE is a free video editor that runs in your browser."
)

// The pages are written in English, and say what they say in the language
// of the visitor: lang.js finds every element marked data-t and takes its
// English words as the name of what to say in their place (internal/i18n:
// Page). said marks an element, whose only child is then its words; saidIn
// marks attributes of one, by their names.
func said() g.Node { return g.Attr("data-t") }

func saidIn(attrs ...string) g.Node { return Data("ta", strings.Join(attrs, " ")) }

// words are an element's words, marked to be said in the visitor's language.
func words(s string) g.Node { return g.Group{said(), g.Text(s)} }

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
		{keys: "V", does: "Take the selection tool"},
		{keys: "C", does: "Take the blade: a click cuts a clip right there"},
		{keys: "Shift C", does: "Add a caption at the playhead"},
		{keys: "S", does: "Split the clip at the playhead"},
		{keys: "N", does: "Turn snapping on or off"},
		{keys: "Delete or Backspace", does: "Delete the selected clip"},
		{keys: "Ctrl/⌘ Z", does: "Undo"},
		{keys: "Ctrl/⌘ Shift Z or Ctrl Y", does: "Redo"},
		{keys: "Esc", does: "Cancel a drag, put the blade down, or deselect"},
	}},
	{"Timeline", []shortcut{
		{keys: "+ −", does: "Zoom in or out"},
		{keys: "F", does: "Fit the whole timeline"},
		{keys: "Ctrl/⌘", mouse: "wheel", does: "Zoom at the pointer"},
		{mouse: "Wheel", does: "Scroll"},
		{mouse: "Drag a clip", does: "Move it; it snaps to the playhead and to other clips"},
		{mouse: "Drag a clip up or down", does: "Move it to another track of its kind"},
		{mouse: "Drag an end of a clip", does: "Trim it"},
		{mouse: "Drag a top corner of a clip", does: "Fade it in or out"},
		{mouse: "Right-click a clip or a track", does: "Open its menu: split, detach audio, mute, duplicate, add or delete tracks"},
		{mouse: "Click or drag the ruler", does: "Move the playhead"},
	}},
	{"Project", []shortcut{
		{keys: "Ctrl/⌘ S", does: "Save the project"},
		{keys: "?", does: "Show this list in the editor"},
		{keys: "F6", does: "Move between toolbar and editor"},
	}},
}

// namedKeys are the keys that have a name, which a keyboard writes in its
// own language: their caps are said in the visitor's.
var namedKeys = map[string]bool{"Space": true, "Shift": true, "Home": true, "End": true, "Delete": true, "Backspace": true, "Esc": true, "Ctrl": true, "Ctrl/⌘": true}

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
// keyboard reaches it. Opening media, adding a text or a caption, cutting and
// deleting are not here: they are done in the editor, where its bin and its
// timeline have their buttons.
var (
	toolPlay     = tool{cmd: "play", label: "Play", hint: "Play or pause (Space)"}
	toolsHistory = []tool{{cmd: "undo", label: "Undo", hint: "Undo (Ctrl/⌘ Z)", idle: true}, {cmd: "redo", label: "Redo", hint: "Redo (Ctrl/⌘ Shift Z)", idle: true}}
	toolsProject = []tool{{cmd: "save", label: "Save project", hint: "Save the project as a file (Ctrl/⌘ S)"}, {cmd: "load", label: "Load project", hint: "Open a project file"}}
	toolExport   = tool{cmd: "export", label: "Export…", hint: "Export as MP4, audio only or an animated GIF"}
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
	{"Portrait 4:5", 1080, 1350, "r45"},
}

// shapes are the four shapes of film one click away in the middle of the
// bar (bridge.js: the buttons of #ratios), each with the size it gives the
// film; the others are in the list of formats of the export and of the
// inspector.
var shapes = []struct{ name, size string }{
	{"16:9", "1920x1080"},
	{"9:16", "1080x1920"},
	{"4:5", "1080x1350"},
	{"1:1", "1080x1080"},
}

// qualities are how finely an MP4 is encoded (bridge.js: QUALITY, and
// internal/export: Preset, which holds the numbers). Each says its bitrate
// under its name, written by the script for the size of film chosen.
var qualities = []struct{ value, name string }{
	{string(export.Compact), "Compact"},
	{string(export.Web), "Web"},
	{string(export.High), "High"},
}

// kinds are what the dialog makes: the film, the sound of it alone, or a
// short animated picture of it. The second line is the file it writes.
var kinds = []struct{ value, name, file string }{
	{"mp4", "Video", "MP4 · H.264"},
	{"wav", "Audio only", "WAV · 16-bit"},
	{"gif", "Animated GIF", "GIF · 10 fps"},
}

// page is what the head of a page says about it.
type page struct {
	title, desc string
	path        string // from the origin; "" for a page with no address of its own
	css         string
	listed      bool // whether search engines may list it
	// named is a page whose title is the name of the site, which is the
	// same in every language. Any other title is said in the visitor's.
	named bool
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
		TitleEl(g.If(!p.named, said()), g.Text(p.title)),
		Meta(Name("description"), Content(p.desc), saidIn("content")),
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
			property("og:image:alt", "SSVE, the Super Simple Video Editor: a timeline with text, video, audio and music tracks"),
			Meta(Name("twitter:card"), Content("summary_large_image")),
			Meta(Name("twitter:title"), Content(p.title)),
			Meta(Name("twitter:description"), Content(p.desc)),
			Meta(Name("twitter:image"), Content(Origin+r.og)),
		)
	}
	nodes = append(nodes,
		StyleEl(g.Raw(p.css)),
		// The language and the look the visitor chose are set before the
		// page is painted: these scripts are small, and waited for. The
		// look asks the language for the name it shows, so it comes second.
		Script(Src(r.lang)),
		Script(Src(r.theme)),
	)
	return Head(nodes...)
}

// brand is the site's mark and name, as a link to the landing page.
func brand() g.Node {
	return A(Class("brand"), Href("/"), g.Raw(markArt), g.Text("SSVE"))
}

// themeButton toggles the look of the site between dark and light (theme.js):
// icon-only monochrome Sun (shown in dark mode) and Moon (shown in light mode),
// with localized aria-label and title updated by theme.js.
func themeButton() g.Node {
	return Button(ID("btn-theme"), Type("button"),
		Aria("label", "Switch to dark theme"), Title("Switch to dark theme"),
		g.Raw(sunArt), g.Raw(moonArt))
}

// speechLanguages are the choices of the language of the speech in
// Auto-caption: to have it detected, and the languages of the site, each by
// its own name.
func speechLanguages() g.Node {
	options := make(g.Group, 1, len(i18n.Langs())+1)
	options[0] = Option(Value("auto"), Selected(), words("Auto-detect"))
	for _, l := range i18n.Langs() {
		options = append(options, Option(Value(string(l)), Lang(string(l)), g.Text(l.Name())))
	}
	return options
}

// languagePicker chooses the language of the site (lang.js): each is
// offered by its own name, which reads the same whatever language the page
// is in.
func languagePicker() g.Node {
	options := make(g.Group, 0, len(i18n.Langs()))
	for _, l := range i18n.Langs() {
		options = append(options, Option(Value(string(l)), Lang(string(l)), g.If(l == i18n.EN, Selected()), g.Text(l.Name())))
	}
	return Label(Class("pick"), Span(Class("vh"), words("Language")), Select(ID("lang"), AutoComplete("off"), options))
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
			out = append(out, Span(words("or")))
			continue
		}
		out = append(out, Kbd(g.If(namedKeys[k], said()), g.Text(k)))
	}
	if s.keys != "" && s.mouse != "" {
		out = append(out, g.Text(" + "))
	}
	if s.mouse != "" {
		if s.keys == "" {
			return words(s.mouse) // the row's head is these words and nothing else
		}
		out = append(out, Span(words(s.mouse)))
	}
	return out
}

// shortcutLists is every group of shortcuts as a table under its name.
func shortcutLists() g.Node {
	lists := make(g.Group, 0, len(shortcuts))
	for _, group := range shortcuts {
		rows := make(g.Group, 0, len(group.list))
		for _, s := range group.list {
			rows = append(rows, Tr(Th(Scope("row"), pressed(s)), Td(words(s.does))))
		}
		lists = append(lists, Section(H3(words(group.name)), Table(TBody(rows))))
	}
	return Div(Class("keys"), lists)
}

// showcaseRow is one alternating editorial feature block: sharp copy paired
// with a real recorded editor GIF inside a cutting-room frame.
func showcaseRow(over, title, text, imgSrc, imgAlt string, flip bool) g.Node {
	cls := "split"
	if flip {
		cls = "split flip"
	}
	return Div(Class(cls),
		Div(Class("copy"),
			P(Class("over"), words(over)),
			H2(words(title)),
			P(words(text)),
		),
		Div(Class("frame"),
			Img(Src(imgSrc), Width("960"), Height("600"), Alt(imgAlt), saidIn("alt"), Loading("lazy"), g.Attr("decoding", "async")),
		),
	)
}

// pillar is one item of the compact 3-column privacy and capability strip.
func pillar(title, text string) g.Node {
	return Li(H3(words(title)), P(words(text)))
}

// landingPage is / : what SSVE is, shown with real editor recordings and
// one clear path into the editor.
func landingPage(r refs) ([]byte, error) {
	p := page{title: siteName, desc: landingDesc, path: "/", css: landingCSS, listed: true, named: true}
	return render(Doctype(HTML(Lang("en"),
		head(p, r),
		Body(
			A(Href("#main"), Class("sr"), words("Skip to content")),
			noScript(),
			Header(Class("head"),
				Div(Class("wrap top"),
					brand(),
					Nav(Aria("label", "Site"), saidIn("aria-label"),
						languagePicker(),
						themeButton(),
						A(Class("btn"), Href("/editor/"), words("Open editor")),
					),
				),
			),
			Main(ID("main"), Class("wrap"),
				Section(Class("hero"), Aria("labelledby", "hero-title"),
					P(Class("kicker"), g.Text("Super Simple Video Editor")),
					H1(ID("hero-title"), words("Simple video editing, right in your browser.")),
					P(Class("lead"), words("Cut, layer, caption and export MP4, GIF or WAV on a multi-track timeline. Every frame stays on your device.")),
					P(Class("cta"),
						A(Class("btn primary big"), Href("/editor/"), words("Open editor")),
						Span(ID("engine"), Role("status")),
					),
					Figure(Class("stage"),
						Div(Class("frame"),
							Img(
								Src(r.demoHero), Width("1000"), Height("625"),
								Alt("The SSVE editor showing a multi-track timeline with cross-dissolve transition, picture-in-picture overlay, color controls and live preview."),
								saidIn("alt"), g.Attr("decoding", "async"),
							),
						),
						FigCaption(words("Multi-track timeline, cross-dissolve transitions, picture-in-picture and live waveforms — running locally in your browser.")),
					),
				),
				Section(Class("showcase"), Aria("label", "Features"), saidIn("aria-label"),
					showcaseRow(
						"Captions & titles",
						"Stack titles, lower thirds and timed captions.",
						"Keep subtitles on their own Captions track above layered T1/T2 titles. Edit cues inline, import or export .srt and .vtt, or run Auto-caption on your device.",
						r.demoCaptions,
						"The SSVE editor displaying stacked T2 title, T1 lower third and dedicated Captions track with inline cue editor and local Auto-caption dialog.",
						false,
					),
					showcaseRow(
						"Export",
						"MP4, GIF, WAV and snapshots, encoded locally.",
						"Switch between 16:9, 9:16, 4:5 and 1:1 with live framing. Export H.264 MP4 in three quality presets, animated GIFs, 16-bit WAV audio or PNG snapshots via WebCodecs.",
						r.demoExport,
						"The SSVE export dialog switching aspect ratios from 16:9 to 9:16, 4:5 and 1:1 and selecting MP4, animated GIF and WAV formats.",
						true,
					),
				),
				Ul(Class("pillars"),
					pillar("Zero uploads", "Your media is read where it lies. There is no server to send it to."),
					pillar("Zero accounts", "Nothing to sign up for, nothing to sign in to."),
					pillar("Free software", "Open source under AGPL-3.0. Every file of this site runs locally in your browser."),
				),
			),
			Footer(Class("wrap"),
				Div(Class("foot"),
					P(words("Editing runs on WebAssembly and WebGL 2. Exporting MP4 uses WebCodecs.")),
					P(Class("lic"),
						A(Href(Repo+"/blob/main/LICENSE"), g.Text("AGPL-3.0")),
						g.Text(" · "),
						A(Href(Repo), words("Source code")),
						g.Text(" · "),
						A(Href("/licenses.txt"), words("Third-party licenses")),
					),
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
	nodes = append(nodes, Title(t.hint), saidIn("title"), g.If(t.idle, Aria("disabled", "true")), Data("cmd", t.cmd), g.Text(t.label))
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
			out = append(out, barButton(t, said()))
		}
		return out
	}
	// The bar has three parts: the mark of the site and the length of the
	// film, at its start; the shape of the film, in the middle; and what
	// keeps and shows it, at its end. A window too narrow for them in one
	// row has them in two. The button that plays says what it does now,
	// which the script writes (bridge.js: playLabel).
	lead := Div(Class("grp lead"),
		H1(brand()),
		Span(ID("info"), Class("info"), Title("Length of the film"), saidIn("title"), g.Text("0:00.0")),
		barButton(toolPlay, ID("btn-play"), Class("sr")),
	)
	ratios := make(g.Group, 0, len(shapes))
	for i, f := range shapes {
		ratios = append(ratios, Button(Type("button"), Data("size", f.size), Aria("pressed", fmt.Sprint(i == 0)), g.Text(f.name)))
	}
	middle := Div(ID("ratios"), Class("seg"), Role("group"), Aria("label", "Film shape"), saidIn("aria-label"), ratios)
	keeping := Div(Class("grp grp-end"),
		buttons(toolsHistory), sep(),
		buttons(toolsProject), sep(),
		Button(ID("btn-shortcuts"), Type("button"), Title("Keyboard shortcuts (?)"), saidIn("title"), words("Shortcuts")),
		languagePicker(),
		themeButton(),
		barButton(toolExport, Class("primary"), said()),
	)

	sizes := make(g.Group, 0, len(formats))
	for _, f := range formats {
		sizes = append(sizes, choice("export-format", fmt.Sprintf("%dx%d", f.width, f.height), "", false,
			I(Class("ar "+f.shape)), B(words(f.name)), Small(g.Text(fmt.Sprintf("%d × %d", f.width, f.height)))))
	}
	grades := make(g.Group, 0, len(qualities))
	for _, q := range qualities {
		grades = append(grades, choice("export-quality", q.value, "plain", q.value == string(export.DefaultPreset),
			B(words(q.name)), Small(Data("bitrate", q.value), g.Text("–"))))
	}
	makes := make(g.Group, 0, len(kinds))
	for i, k := range kinds {
		makes = append(makes, choice("export-kind", k.value, "plain", i == 0, B(words(k.name)), Small(g.Text(k.file))))
	}

	return render(Doctype(HTML(Lang("en"),
		head(p, r),
		Body(
			noScript(),
			Header(ID("bar"), lead, middle, keeping),
			Div(ID("recovery"), Role("region"), Aria("label", "Session recovery"), saidIn("aria-label"), g.Attr("hidden"),
				Span(ID("recovery-text")),
				Div(Class("recovery-actions"),
					Button(ID("recovery-restore"), Type("button"), Class("primary"), words("Restore session")),
					Button(ID("recovery-discard"), Type("button"), words("Discard")),
				),
			),
			P(ID("narrow"), Class("notice"), words("The editor is made for a screen at least 760 pixels wide. On this one its panels overlap: turn the device sideways, or use a larger screen.")),
			Div(ID("mygo"), Role("application"), Aria("label", "Video editor"), saidIn("aria-label"),
				Div(ID("loading"), words("Loading the editor…")),
			),
			Canvas(ID("preview"), Aria("hidden", "true")),
			Div(ID("guides"), Aria("hidden", "true"), Span(Class("g-action")), Span(Class("g-title")), Span(Class("g-cross"))),
			Footer(ID("foot"),
				Div(ID("status"), Role("status"), Aria("live", "polite")),
				Div(ID("agent"), Role("group"), Aria("label", "AI agent access"), saidIn("aria-label"), g.Attr("hidden"),
					Label(Class("agent-opt"),
						Input(ID("agent-on"), Type("checkbox"),
							Title("Lets an AI agent in this browser read and edit the project while this tab is open. Exporting and captioning still wait for your click."), saidIn("title")),
						Span(words("AI agent access")),
					),
					Label(Class("agent-opt"),
						Input(ID("agent-frames"), Type("checkbox"), g.Attr("disabled"),
							Title("Lets the agent see small pictures of the film at the playhead. Off, it sees no picture."), saidIn("title")),
						Span(words("Share preview frames")),
					),
					Span(ID("agent-badge"), Role("status"), g.Attr("hidden"), words("Agent at work")),
				),
				Div(ID("autosave"),
					Span(ID("autosave-dot"), Aria("hidden", "true")),
					Span(ID("autosave-text")),
					Button(ID("autosave-clear"), Type("button"), Class("link-btn"), g.Attr("hidden"),
						Title("Remove the locally saved session from this browser"), saidIn("title"), words("Clear local autosave")),
				),
				Nav(Aria("label", "About"), saidIn("aria-label"),
					A(Href(Repo+"/blob/main/LICENSE"), g.Text("AGPL-3.0")),
					g.Text(" · "),
					A(Href(Repo), words("Source code")),
					g.Text(" · "),
					A(Href("/licenses.txt"), words("Third-party licenses")),
				),
			),
			Input(ID("file-input"), Type("file"), Multiple(), Accept("video/*,audio/*,image/*"), g.Attr("hidden"), Aria("label", "Media files"), saidIn("aria-label")),
			Input(ID("subtitle-input"), Type("file"), Accept(".srt,.vtt,text/vtt,application/x-subrip"), g.Attr("hidden"), Aria("label", "Subtitle file"), saidIn("aria-label")),
			Input(ID("project-input"), Type("file"), Accept(".json,.ssve,application/json"), g.Attr("hidden"), Aria("label", "Project file"), saidIn("aria-label")),
			Input(ID("asr-file"), Type("file"), Multiple(), Accept(".tzf,.gz,.onnx,.bin,application/gzip"), g.Attr("hidden"), Aria("label", "Speech model file"), saidIn("aria-label")),
			Dialog(ID("shortcuts"), Aria("labelledby", "shortcuts-title"),
				H2(ID("shortcuts-title"), words("Keyboard shortcuts")),
				shortcutLists(),
				P(Class("end"),
					Span(Class("muted"), words("Press ? in the editor to see these again.")),
					Button(ID("btn-shortcuts-close"), Type("button"), words("Close")),
				),
			),
			// The export is one dialog in two steps: what film to make, then
			// the making of it.
			Dialog(ID("export-dialog"), Aria("labelledby", "export-title"),
				H2(ID("export-title"), words("Export")),
				Div(ID("export-options"),
					FieldSet(Class("opts three"), Legend(words("Export as")), makes),
					FieldSet(ID("export-sizes"), Class("opts"), Legend(words("Format")), sizes),
					FieldSet(ID("export-grades"), Class("opts three"), Legend(words("Quality")), grades),
					FieldSet(ID("export-captions"), Class("opts sub-opts"), Legend(words("Captions")),
						Label(Class("chk"),
							Input(ID("export-burn-captions"), Type("checkbox"), Checked()),
							Span(words("Burn in captions")),
						),
						Div(Class("sub-actions"),
							Button(ID("export-srt"), Type("button"), words("Export .srt")),
							Button(ID("export-vtt"), Type("button"), words("Export .vtt")),
						),
					),
					P(ID("export-summary"), Class("muted num")),
					P(ID("export-plan"), Class("muted")),
					P(Class("end"),
						Button(ID("export-close"), Type("button"), words("Close")),
						Button(ID("export-start"), Type("button"), Class("primary"), AutoFocus(), g.Text("Export MP4")),
					),
				),
				Div(ID("export-run"), TabIndex("-1"), g.Attr("hidden"),
					P(Class("line"), Span(ID("export-step")), Span(ID("export-percent"), Class("num"))),
					Progress(ID("export-progress"), Max("1"), Aria("labelledby", "export-title")),
					Dl(Class("facts"),
						Dt(words("Elapsed")), Dd(ID("export-elapsed"), g.Text("0:00")),
						Dt(words("Remaining")), Dd(ID("export-eta"), g.Text("–")),
						Dt(words("Codec")), Dd(ID("export-codec"), g.Text("–")),
					),
					P(Class("muted"), words("Keep this tab in front: a browser slows down the work of a tab in the background.")),
					P(Class("end"), Button(ID("export-cancel"), Type("button"), words("Cancel"))),
				),
			),
			// Auto-caption: which language, what is on the device, and the
			// run. The language packs are not part of the site: the page
			// downloads one only when it is asked to (bridge.js: ASR).
			Dialog(ID("asr-dialog"), Aria("labelledby", "asr-title"),
				H2(ID("asr-title"), words("Auto-caption")),
				Div(ID("asr-options"),
					P(ID("asr-copy"), Class("muted"), words("Speech recognition runs locally on your device. Only the chosen language pack (~28–37 MiB) is downloaded once from Hugging Face.")),
					P(ID("asr-copy-auto"), Class("muted"), g.Attr("hidden"), words("Auto-detect downloads a small language detector (~3.7 MiB), then uses the matching language pack (~28–37 MiB).")),
					Div(Class("field"),
						Label(For("asr-lang"), words("Language of the speech")),
						Select(ID("asr-lang"), AutoComplete("off"), speechLanguages()),
					),
					P(Class("line"), Span(ID("asr-badge"), Class("badge")), Span(ID("asr-size"), Class("muted num"))),
					P(ID("asr-message"), Class("muted"), Role("status")),
					Div(Class("sub-actions"),
						Button(ID("asr-download"), Type("button"), words("Download model")),
						Button(ID("asr-load"), Type("button"), words("Load model from file…")),
						Button(ID("asr-delete"), Type("button"), words("Delete downloaded models")),
					),
					P(Class("end"),
						Button(ID("asr-close"), Type("button"), words("Close")),
						Button(ID("asr-start"), Type("button"), Class("primary"), words("Run Auto-caption")),
					),
				),
				Div(ID("asr-run"), TabIndex("-1"), g.Attr("hidden"),
					P(Class("line"), Span(ID("asr-step")), Span(ID("asr-percent"), Class("num"))),
					Progress(ID("asr-progress"), Max("1"), Aria("labelledby", "asr-title")),
					P(Class("end"), Button(ID("asr-cancel"), Type("button"), words("Cancel"))),
				),
			),
			Div(ID("fatal"), Role("alert"), g.Attr("hidden"),
				Div(
					P(ID("fatal-text")),
					P(Button(ID("fatal-reload"), Type("button"), Class("primary"), words("Reload the page"))),
				),
			),
			Script(Src(r.wasmExec), Defer()),
			Script(Src(r.bridge), Data("wasm", r.wasm), Data("asr-worker", r.asrWorker), Data("asr-wasm", r.asrWasm), Data("asr-models", r.asrModels), Defer()),
			Script(Src(r.webmcp), Defer()),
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
					P(Class("code"), words("Error 404")),
					H1(words("Page not found")),
					P(words("There is nothing at this address. The editor is one step away.")),
					P(Class("cta"),
						A(Class("btn primary"), Href("/editor/"), words("Open editor")),
						A(Class("btn"), Href("/"), words("Go to the start page")),
					),
				),
			),
		),
	)))
}
