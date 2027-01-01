package site

import (
	"fmt"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/palette"
)

// font is the family every page is set in: the one the editor draws its own
// interface with in a browser, so that the bar above the editor and a panel
// inside it are in the same type. What is measured (times, sizes, the names
// of things on a slate) is set in the palette's monospaced type, as the
// editor sets it.
const font = `system-ui,-apple-system,"Segoe UI",Roboto,"Helvetica Neue",Arial,"Noto Sans",sans-serif`

// look writes the colours of one appearance as custom properties. They are
// those of internal/palette, which the editor makes its own theme of: a page
// has no colour of its own.
func look(c palette.Colors, playhead string) string {
	halo := "transparent"
	if r, g, b, err := palette.RGB(c.Accent); err == nil {
		halo = fmt.Sprintf("rgba(%d,%d,%d,.25)", r, g, b)
	}
	var b strings.Builder
	for _, v := range [][2]string{
		{"bg", c.Background}, {"card", c.Surface}, {"hover", c.SurfaceHover}, {"press", c.SurfacePressed},
		{"line", c.Border}, {"strong", c.BorderStrong}, {"fg", c.Text}, {"mut", c.TextMuted},
		{"acc", c.Accent}, {"acch", c.AccentHover}, {"accp", c.AccentPressed}, {"accfg", c.AccentText},
		{"link", c.Link}, {"ok", c.Success}, {"focus", c.Focus}, {"matte", c.Matte},
		{"head", playhead}, {"halo", halo},
	} {
		fmt.Fprintf(&b, "--%s:%s;", v[0], v[1])
	}
	return strings.TrimSuffix(b.String(), ";")
}

// themeCSS gives a page its two appearances: the one the system asks for,
// unless the visitor chose one (theme.js sets data-theme on the page).
func themeCSS() string {
	light, dark := look(palette.Light, palette.PlayheadLight), look(palette.Dark, palette.PlayheadDark)
	shared := fmt.Sprintf("--r:%dpx;--rp:%dpx", palette.Radius, palette.Panel)
	return ":root{color-scheme:light dark;" + shared + ";" + light + "}\n" +
		"@media(prefers-color-scheme:dark){:root{" + dark + "}}\n" +
		":root[data-theme=light]{color-scheme:light;" + light + "}\n" +
		":root[data-theme=dark]{color-scheme:dark;" + dark + "}\n"
}

// sheet makes a style sheet of rules written with FONT where the family of
// the type goes, and MONO where that of the monospaced type does.
func sheet(rules ...string) string {
	return strings.NewReplacer("FONT", font, "MONO", strings.ReplaceAll(palette.Mono, ", ", ",")).Replace(strings.Join(rules, "\n"))
}

// One small sheet inside each page: no request for a stylesheet. The colours
// are checked against WCAG AA (4.5:1 for text) by internal/palette.
//
// A page whose language is not the one it is written in is not shown until
// it has been said in the visitor's (lang.js marks it data-wait for that
// moment), so that nobody reads it in two languages.
const baseRules = `*{box-sizing:border-box}[hidden]{display:none!important}
html{-webkit-text-size-adjust:100%;text-size-adjust:100%}html[data-wait] body{visibility:hidden}
body{margin:0;background:var(--bg);color:var(--fg);font:16px/1.55 FONT}
a{color:var(--link);text-underline-offset:.15em}:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
button,.btn,select{font:inherit;color:var(--fg);background:var(--card);border:1px solid var(--line);border-radius:var(--r);padding:.4rem .85rem;cursor:pointer;transition:background-color .12s,border-color .12s}
.btn{display:inline-block;text-decoration:none}
button:hover,.btn:hover{background:var(--hover);border-color:var(--strong)}button:active,.btn:active{background:var(--press)}
.primary{background:var(--acc);border-color:var(--acc);color:var(--accfg);font-weight:600}
.primary:hover{background:var(--acch);border-color:var(--acch)}.primary:active{background:var(--accp);border-color:var(--accp)}
button:disabled,button[aria-disabled=true]{opacity:.45;cursor:default}
button:disabled:hover,button[aria-disabled=true]:hover,button[aria-disabled=true]:active{background:var(--card);border-color:var(--line)}
.primary:disabled:hover{background:var(--acc);border-color:var(--acc)}
select{appearance:none;-webkit-appearance:none;padding-right:1.7rem;background-image:linear-gradient(45deg,transparent 50%,currentColor 50%),linear-gradient(135deg,currentColor 50%,transparent 50%);background-position:calc(100% - .8rem) 55%,calc(100% - .5rem) 55%;background-size:.3rem .3rem;background-repeat:no-repeat}
select:hover{background-color:var(--hover);border-color:var(--strong)}.pick{display:inline-flex}
.sr{position:absolute;left:-9999px}.sr:focus-visible{left:.5rem;top:.5rem;z-index:30;padding:.45rem .8rem;background:var(--card);border-radius:var(--r)}
.vh{position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%);white-space:nowrap}
kbd{display:inline-block;min-width:1.8em;padding:0 .45em;font:500 .75em/1.75 MONO;text-align:center;color:var(--fg);background:var(--card);border:1px solid var(--line);border-bottom-width:2px;border-radius:3px}
.notice{margin:0;padding:.6rem .9rem;background:var(--card);border-bottom:1px solid var(--line)}
.brand{display:inline-flex;align-items:center;gap:.55rem;font-weight:700;letter-spacing:.02em;color:var(--fg);text-decoration:none}
#btn-theme{display:inline-flex;align-items:center;gap:.4rem}
.keys table{width:100%;border-collapse:collapse}.keys th,.keys td{padding:.3rem 0;text-align:left;vertical-align:top;font-weight:400}
.keys th{width:15.5em;padding-right:1rem;white-space:nowrap}.keys td{color:var(--mut)}
@media(max-width:36rem){.keys tr,.keys th,.keys td{display:block;width:auto}.keys tr{padding:.3rem 0}.keys th,.keys td{padding:0}.keys th{white-space:normal}}
.keys h3{margin:0 0 .4rem;padding-bottom:.4rem;border-bottom:1px solid var(--line);font:500 .6875rem/1.6 MONO;letter-spacing:.1em;text-transform:uppercase;color:var(--mut)}
.keys section{break-inside:avoid}
:lang(zh),:lang(ja),:lang(ko){line-break:strict}
:lang(zh),:lang(ja){word-break:auto-phrase}:lang(ko){word-break:keep-all}
:lang(zh) h1,:lang(ja) h1,:lang(ko) h1{font-size:clamp(2rem,4.4vw,3.2rem);line-height:1.2;letter-spacing:0}
:lang(zh) h2,:lang(ja) h2,:lang(ko) h2,:lang(zh) .creed h3,:lang(ja) .creed h3,:lang(ko) .creed h3{line-height:1.3;letter-spacing:0}
:lang(zh) :is(.kicker,.over,.n,.k,.slate,.keys h3,.opts legend,.code,.art b),:lang(ja) :is(.kicker,.over,.n,.k,.slate,.keys h3,.opts legend,.code,.art b),:lang(ko) :is(.kicker,.over,.n,.k,.slate,.keys h3,.opts legend,.code,.art b){letter-spacing:.03em}
@media(prefers-reduced-motion:reduce){*{transition:none!important;animation:none!important}}`

const landingRules = `.wrap{max-width:72rem;margin:0 auto;padding:0 1.5rem}
.head{border-bottom:1px solid var(--line)}.band{border-top:1px solid var(--line)}
.top{display:flex;align-items:center;gap:.5rem;min-height:3.5rem;padding-top:.6rem;padding-bottom:.6rem}.top .brand{font-size:1.0625rem}
.top nav{display:flex;flex-wrap:wrap;align-items:center;justify-content:flex-end;gap:.35rem;margin-left:auto;font-size:.875rem}
.top .btn,.top button,.top select{padding-top:.3rem;padding-bottom:.3rem}
.link{padding:.3rem .6rem;color:var(--mut);text-decoration:none;border-radius:var(--r)}.link:hover{color:var(--fg);background:var(--hover)}
@media(max-width:51.99rem){.link{display:none}}@media(max-width:30rem){.top .btn{display:none}}
.slate{display:flex;flex-wrap:wrap;gap:.15rem 2rem;padding-top:.55rem;padding-bottom:.55rem;list-style:none;font:500 .6875rem/1.6 MONO;letter-spacing:.08em;text-transform:uppercase;color:var(--mut)}
.slate b{font-weight:500;color:var(--fg)}
.hero{display:grid;grid-template-columns:minmax(0,1fr);gap:2.5rem;align-items:center;padding:3rem 0 4rem}
@media(min-width:64rem){.hero{grid-template-columns:minmax(0,1fr) minmax(0,1.18fr);gap:4rem;padding:4.5rem 0 5.5rem}}
.kicker,.over{display:flex;align-items:center;gap:.7rem;margin:0 0 1.1rem;font:500 .75rem/1.4 MONO;letter-spacing:.1em;text-transform:uppercase;color:var(--mut)}
.kicker::before,.over::before{content:"";flex:none;width:1.5rem;height:2px;background:var(--acc)}
h1{margin:0 0 1.25rem;font-size:clamp(2.5rem,5.4vw,4.1rem);font-weight:700;line-height:1;letter-spacing:-.035em;text-wrap:balance;overflow-wrap:break-word}
@media(max-width:24rem){h1{font-size:2rem}}
.lead{margin:0;max-width:33rem;font-size:1.125rem;color:var(--mut);text-wrap:pretty}
.cta{display:flex;flex-wrap:wrap;align-items:center;gap:.7rem 1.1rem;margin:1.75rem 0 0}
.big{padding:.7rem 1.4rem;font-size:1.0625rem}
#engine,#handoff{font:.75rem/1.5 MONO;color:var(--mut)}#engine:empty,#handoff:empty{display:none}#handoff{margin:.7rem 0 0}
#engine::before{content:"";display:inline-block;width:.45rem;height:.45rem;margin-right:.55rem;border-radius:50%;background:var(--strong)}
#engine[data-state=ready]::before{background:var(--ok)}#engine[data-state=loading]::before{animation:beat 1.2s ease-in-out infinite}
@keyframes beat{50%{opacity:.3}}
#drop{display:flex;align-items:center;gap:1rem;margin:1.75rem 0 0;padding:1rem 1.15rem;background:var(--card);border:1px dashed var(--strong);border-radius:var(--rp);cursor:pointer;transition:background-color .12s,border-color .12s,box-shadow .12s}
#drop:hover{background:var(--hover);border-color:var(--acc)}
#drop:focus-within{outline:2px solid var(--focus);outline-offset:2px}
#drop.over{background:var(--hover);border-style:solid;border-color:var(--acc);box-shadow:0 0 0 4px var(--halo)}
#drop input{position:absolute;opacity:0;width:1px;height:1px}
#drop strong,#drop small{display:block}#drop strong{line-height:1.3}#drop small{margin-top:.2rem;font-size:.875rem;line-height:1.5;color:var(--mut)}
.tile{display:grid;flex:none;place-items:center;width:2.75rem;height:2.75rem;color:var(--link);background:var(--bg);border:1px solid var(--line);border-radius:var(--r);transition:background-color .12s,border-color .12s,color .12s}
#drop.over .tile{color:var(--accfg);background:var(--acc);border-color:var(--acc)}
.art{margin:0}.art svg{display:block;width:100%;height:auto;background:var(--bg);border:1px solid var(--line);border-radius:var(--rp);box-shadow:0 30px 60px -32px rgba(0,0,0,.5)}
.art figcaption{display:flex;gap:.8rem;margin-top:.8rem;font:.6875rem/1.6 MONO;color:var(--mut)}.art b{flex:none;font-weight:500;letter-spacing:.1em;text-transform:uppercase;color:var(--fg)}
main>section{margin-bottom:5rem;scroll-margin-top:1.5rem}
h2{margin:0 0 .7rem;max-width:44rem;font-size:clamp(1.6rem,3.2vw,2.25rem);line-height:1.1;letter-spacing:-.025em;text-wrap:balance}
.sub{margin:0 0 1.75rem;max-width:40rem;color:var(--mut)}
.rows{margin:1.75rem 0 0;padding:0;list-style:none;border-top:1px solid var(--line)}
.rows li{display:grid;grid-template-columns:2.5rem 7rem minmax(0,1fr) minmax(0,1.5fr);gap:.2rem 1.5rem;align-items:baseline;padding:1.05rem 0;border-bottom:1px solid var(--line)}
.n,.k{font:500 .75rem/1.6 MONO;letter-spacing:.1em;text-transform:uppercase}.n{color:var(--link)}.k{color:var(--mut)}
.rows h3{margin:0;font-size:1.0625rem;line-height:1.35}.rows p{margin:0;font-size:.9375rem;color:var(--mut);text-wrap:pretty}
@media(max-width:59.99rem){.rows li{grid-template-columns:2.5rem minmax(0,1fr)}.rows h3,.rows p{grid-column:2}}
.creed{display:grid;margin:0;padding:0;list-style:none;border-top:1px solid var(--line)}
.creed li{padding:1.2rem 0 1.3rem;border-bottom:1px solid var(--line)}
.creed h3{margin:0 0 .35rem;font-size:1.125rem;line-height:1.25;letter-spacing:-.01em}.creed p{margin:0;font-size:.9375rem;color:var(--mut);text-wrap:pretty}
@media(min-width:40rem){.creed{grid-template-columns:1fr 1fr}.creed li{padding-right:1.5rem}.creed li:nth-child(even){padding-left:1.5rem;border-left:1px solid var(--line)}}
@media(min-width:64rem){.creed{grid-template-columns:repeat(4,1fr)}.creed li{padding-left:1.5rem;border-left:1px solid var(--line)}.creed li:first-child{padding-left:0;border-left:0}}
.keys{columns:2 27rem;column-gap:3rem}.keys section{margin:0 0 1.75rem}.keys th,.keys td{font-size:.9375rem}
.foot{padding:1.5rem 0 2.5rem;border-top:1px solid var(--line);font-size:.875rem;color:var(--mut)}
.foot p{margin:0 0 .5rem;max-width:48rem}.foot a{color:inherit}.foot a:hover{color:var(--fg)}.lic{font:.75rem/1.7 MONO}
` + artRules

// artRules paint the drawing of the editor (art.go) in the colours of the
// page, so that it turns dark and light with it. What lies on a clip is
// white in both looks, as the editor draws it.
const artRules = `.i-b{fill:var(--bg)}.i-c{fill:var(--card);stroke:var(--line)}.i-w{fill:var(--bg);stroke:var(--line)}
.i-h{fill:var(--hover)}.i-l{fill:var(--line)}.i-s{fill:var(--strong)}.i-m{fill:var(--matte);stroke:var(--line)}.i-a{fill:var(--acc)}.i-j{fill:var(--accfg)}.i-p{fill:var(--head)}.i-k{fill:var(--fg)}
.i-e{fill:#fff;stroke:var(--acc);stroke-width:1.5}.i-r{fill:none;stroke:#fff;stroke-width:1.5}.i-d{fill:none;stroke:var(--mut);stroke-width:1.25;stroke-dasharray:4 3}.i-x{fill:none;stroke:var(--strong)}
.i-q{fill:none;stroke:#fff;stroke-opacity:.5;stroke-width:2}.i-f{fill:var(--matte);fill-opacity:.55}.i-v{fill:none;stroke:#fff;stroke-opacity:.9}
.i-t{fill:var(--fg);font:600 9px FONT}.i-o{fill:var(--mut);font:500 6.5px MONO;letter-spacing:.08em}.i-g{fill:var(--fg);font:500 8.5px MONO}.i-n{fill:#fff;font:600 7.5px FONT}`

const editorRules = `html,body{height:100%;overflow:hidden}body{display:flex;flex-direction:column;font-size:13px;line-height:1.4}
#bar{display:flex;flex:none;flex-wrap:wrap;align-items:center;gap:6px 12px;margin:8px 8px 0;padding:7px 12px;background:var(--card);border:1px solid var(--line);border-radius:var(--rp)}
.grp{display:flex;flex-wrap:wrap;align-items:center;gap:6px}.grp-end{margin-left:auto}#bar h1{margin:0 4px 0 0;font-size:13px;line-height:1}
#bar button,#bar select{height:28px;padding:0 10px;font-size:12px;white-space:nowrap}#bar select{padding-right:24px}
#bar .sep{width:1px;height:18px;margin:0 4px;background:var(--line)}
@media(max-width:1299px){#bar{padding:7px 10px;gap:6px 8px}.grp{gap:4px}#bar button{padding:0 7px}#bar .sep{margin:0 2px}}
#narrow{display:none;margin:8px 8px 0;font-size:12px;border:1px solid var(--line);border-radius:var(--rp)}@media(max-width:759px){#narrow{display:block}}
#recovery{position:fixed;top:58px;left:50%;transform:translateX(-50%);z-index:10;display:flex;flex-wrap:wrap;align-items:center;gap:8px 12px;max-width:calc(100vw - 2rem);padding:8px 14px;background:var(--card);border:1px solid var(--acc);border-radius:var(--rp);box-shadow:0 12px 32px -8px rgba(0,0,0,.45);font-size:12px}
#recovery-text{min-width:0}
.recovery-actions{display:flex;align-items:center;gap:6px}
#recovery button{height:26px;padding:0 10px;font-size:12px;white-space:nowrap}
#mygo{flex:1;min-height:0;position:relative}#loading{position:absolute;inset:0;display:grid;place-items:center;font:12px/1.4 MONO;color:var(--mut);pointer-events:none}
#preview{position:fixed;display:none;pointer-events:none;z-index:2}
#foot{display:flex;flex:none;align-items:center;gap:16px;min-height:26px;padding:0 20px 8px;font-size:12px;color:var(--mut)}
#status{flex:1;min-width:0;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
#autosave{display:inline-flex;align-items:center;gap:6px;white-space:nowrap;font:12px/1.4 MONO;color:var(--mut)}
#autosave-dot{width:6px;height:6px;border-radius:50%;background:var(--strong);flex:none}
#autosave[data-state=saved] #autosave-dot{background:var(--ok)}
#autosave[data-state=saving] #autosave-dot{background:var(--acc)}
#autosave[data-state=off] #autosave-dot{display:none}
.link-btn{height:auto;padding:0 2px;font:12px/1.4 FONT;color:var(--mut);background:transparent;border:0;border-radius:2px;text-decoration:underline;text-underline-offset:.15em}
.link-btn:hover,.link-btn:active{color:var(--fg);background:transparent;border:0}
#foot nav{white-space:nowrap}#foot a{color:inherit}#foot a:hover{color:var(--fg)}
dialog{width:min(27rem,calc(100vw - 2rem));max-height:calc(100vh - 2rem);padding:20px;overflow:auto;color:var(--fg);background:var(--card);border:1px solid var(--strong);border-radius:var(--rp);box-shadow:0 24px 64px -12px rgba(0,0,0,.55)}
dialog::backdrop{background:rgba(8,9,12,.6)}
dialog h2{margin:0 0 14px;font-size:15px}dialog button{height:30px;padding:0 14px}
.muted{margin:0;font-size:12px;color:var(--mut)}
.end{display:flex;align-items:center;justify-content:flex-end;gap:8px;margin:16px 0 0}.end .muted{margin-right:auto}
#shortcuts{width:min(60rem,calc(100vw - 2rem))}#shortcuts .keys{columns:2 24rem;column-gap:32px}#shortcuts section{margin:0 0 14px}
.opts{display:grid;grid-template-columns:1fr 1fr;gap:8px;min-width:0;margin:0 0 14px;padding:0;border:0}
.opts[hidden]{display:none}.three{grid-template-columns:repeat(3,1fr)}
.opts legend{margin:0 0 6px;padding:0;font:500 11px/1.6 MONO;letter-spacing:.1em;text-transform:uppercase;color:var(--mut)}
.opt{position:relative;display:block;cursor:pointer}.opt input{position:absolute;opacity:0;pointer-events:none}
.opt span{display:grid;grid-template-columns:auto 1fr;align-items:center;gap:0 10px;height:100%;padding:8px 10px;background:var(--bg);border:1px solid var(--line);border-radius:var(--r);transition:border-color .12s,box-shadow .12s}
.opt:hover span{border-color:var(--strong)}.opt input:checked+span{border-color:var(--acc);box-shadow:inset 0 0 0 1px var(--acc)}
.opt input:focus-visible+span{outline:2px solid var(--focus);outline-offset:2px}
.opt b{font-weight:600}.opt small{grid-column:2;font:11px/1.5 MONO;color:var(--mut)}.plain span{grid-template-columns:1fr}.plain small{grid-column:1;font:11px/1.5 FONT}
.sub-opts{grid-template-columns:1fr;gap:8px}
.chk{display:flex;align-items:center;gap:8px;padding:7px 10px;background:var(--bg);border:1px solid var(--line);border-radius:var(--r);cursor:pointer;font-size:12px}
.chk:hover{border-color:var(--strong)}.chk input{margin:0;accent-color:var(--acc)}
.sub-actions{display:flex;gap:8px}.sub-actions button{flex:1;height:28px;font-size:12px}
.ar{display:grid;grid-row:span 2;place-items:center;width:26px;height:22px}.ar::before{content:"";border:1.5px solid var(--mut);border-radius:1px}
.r169::before{width:24px;height:14px}.r916::before{width:11px;height:20px}.r11::before{width:17px;height:17px}.r45::before{width:15px;height:19px}
#asr-run:focus{outline:0}
#asr-dialog{width:min(30rem,calc(100vw - 2rem))}#asr-dialog .field{display:flex;align-items:center;gap:10px;margin:14px 0 10px}#asr-dialog .field label{flex:none;font-size:12px}#asr-dialog .field select{flex:1;min-width:0;height:28px;padding-top:0;padding-bottom:0;font-size:12px}
#asr-dialog .line{align-items:center;margin:0 0 8px}.badge{display:inline-block;padding:2px 8px;font:500 11px/1.5 MONO;color:var(--mut);border:1px solid var(--line);border-radius:var(--r)}.badge[data-state=ready]{color:var(--ok);border-color:var(--ok)}.badge[data-state=off]{color:var(--mut);border-style:dashed}
#asr-message{min-height:1.4em;margin:0 0 10px}#asr-message[data-kind=error]{color:var(--fg);border-left:2px solid var(--acc);padding-left:8px}
#asr-unavailable{margin:0 0 10px}#asr-dialog .sub-actions{flex-wrap:wrap}#asr-dialog .sub-actions button{flex:1 1 auto;white-space:normal;height:auto;min-height:28px;padding:4px 10px}
#export-run:focus{outline:0}.line{display:flex;gap:12px;justify-content:space-between;margin:0}.num,.facts dd{font:12px/1.5 MONO}
progress{display:block;width:100%;height:6px;margin:10px 0 12px;overflow:hidden;appearance:none;-webkit-appearance:none;background:var(--press);border:0;border-radius:1px}
progress::-webkit-progress-bar{background:var(--press)}progress::-webkit-progress-value{background:var(--acc)}progress::-moz-progress-bar{background:var(--acc)}
progress:indeterminate{background:linear-gradient(90deg,var(--press) 30%,var(--acc) 50%,var(--press) 70%) 0 0/200% 100%;animation:run 1.2s linear infinite}
progress:indeterminate::-webkit-progress-bar{background:transparent}progress:indeterminate::-moz-progress-bar{background:transparent}
@keyframes run{to{background-position:-200% 0}}
.facts{display:grid;grid-template-columns:auto 1fr;gap:4px 14px;margin:0 0 12px;font-size:12px}.facts dt{color:var(--mut)}.facts dd{margin:0}
#fatal{position:fixed;inset:0;z-index:20;display:grid;place-items:center;background:rgba(8,9,12,.6)}
#fatal div{max-width:30rem;margin:1rem;padding:20px;background:var(--card);border:1px solid var(--strong);border-radius:var(--rp)}
#fatal p{margin:0 0 14px}#fatal p:last-child{margin:0}`

const notFoundRules = `main{display:grid;place-items:center;min-height:100vh;min-height:100dvh;padding:2rem 1.5rem}
.lost{max-width:30rem;text-align:center}.lost .brand{margin-bottom:2.25rem;font-size:1.0625rem}
.lost svg.strip{display:block;width:100%;max-width:20rem;height:auto;margin:0 auto 2rem}
.code{margin:0 0 .6rem;font:500 .75rem/1.4 MONO;letter-spacing:.1em;text-transform:uppercase;color:var(--mut)}
h1{margin:0 0 .6rem;font-size:2.25rem;line-height:1.1;letter-spacing:-.03em}
.lost p{margin:0 0 1.6rem;color:var(--mut);text-wrap:balance}.lost .cta{display:flex;flex-wrap:wrap;justify-content:center;gap:.6rem;margin:0}
` + artRules

// The sheets of the three pages.
var (
	landingCSS  = themeCSS() + sheet(baseRules, landingRules)
	editorCSS   = themeCSS() + sheet(baseRules, editorRules)
	notFoundCSS = themeCSS() + sheet(baseRules, notFoundRules)
)
