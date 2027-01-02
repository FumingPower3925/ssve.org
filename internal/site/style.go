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
const font = `-apple-system,BlinkMacSystemFont,"Segoe UI","IBM Plex Sans",system-ui,Roboto,"Helvetica Neue",Arial,"Noto Sans",sans-serif`

// look writes the colours of one appearance as custom properties. They are
// those of internal/palette, which the editor makes its own theme of: a page
// has no colour of its own.
func look(c palette.Colors, playhead string) string {
	// lift is the edge of light on a machined key that is down: white, as
	// faint on the charcoal as it is strong on the alabaster.
	// pick and pickedge are the face and the edge of the key that is chosen
	// in a row of keys: a raised card with a hairline on the alabaster, the
	// lit face of the charcoal with its edge of light.
	lift := "rgba(255,255,255,.06)"
	pick, pickedge := c.Active, "inset 0 0 0 1px var(--strong),inset 0 1px 0 var(--lift)"
	if playhead == palette.PlayheadLight {
		lift = "rgba(255,255,255,.7)"
		pick, pickedge = c.Surface, "0 1px 1px rgba(0,0,0,.08),inset 0 0 0 1px var(--strong)"
	}
	var b strings.Builder
	for _, v := range [][2]string{
		{"bg", c.Background}, {"card", c.Surface}, {"hover", c.SurfaceHover}, {"press", c.SurfacePressed},
		{"line", c.Border}, {"strong", c.BorderStrong}, {"fg", c.Text}, {"mut", c.TextMuted},
		{"acc", c.Accent}, {"acch", c.AccentHover}, {"accp", c.AccentPressed}, {"accfg", c.AccentText},
		{"link", c.Link}, {"ok", c.Success}, {"focus", c.Focus}, {"matte", c.Matte},
		{"raised", c.Raised}, {"well", c.Well}, {"act", c.Active}, {"faint", c.Faint}, {"lift", lift},
		{"pick", pick}, {"pickedge", pickedge},
		{"head", playhead},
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
input[type=checkbox]{width:14px;height:14px;margin:0;accent-color:var(--fg);border-radius:2px}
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
#btn-theme{display:inline-flex;align-items:center;justify-content:center;padding:0;min-width:2rem;min-height:2rem}
#btn-theme svg{display:block;flex:none}
#btn-theme .ico-sun{display:none}
@media(prefers-color-scheme:dark){:root:not([data-theme=light]) #btn-theme .ico-sun{display:block}:root:not([data-theme=light]) #btn-theme .ico-moon{display:none}}
:root[data-theme=dark] #btn-theme .ico-sun{display:block}:root[data-theme=dark] #btn-theme .ico-moon{display:none}
:root[data-theme=light] #btn-theme .ico-sun{display:none}:root[data-theme=light] #btn-theme .ico-moon{display:block}
.keys table{width:100%;border-collapse:collapse}.keys th,.keys td{padding:.3rem 0;text-align:left;vertical-align:top;font-weight:400}
.keys th{width:15.5em;padding-right:1rem;white-space:nowrap}.keys td{color:var(--mut)}
@media(max-width:36rem){.keys tr,.keys th,.keys td{display:block;width:auto}.keys tr{padding:.3rem 0}.keys th,.keys td{padding:0}.keys th{white-space:normal}}
.keys h3{margin:0 0 .4rem;padding-bottom:.4rem;border-bottom:1px solid var(--line);font:500 .6875rem/1.6 MONO;letter-spacing:.1em;text-transform:uppercase;color:var(--mut)}
.keys section{break-inside:avoid}
:lang(zh),:lang(ja),:lang(ko){line-break:strict}
:lang(zh),:lang(ja){word-break:auto-phrase}:lang(ko){word-break:keep-all}
:lang(zh) h1,:lang(ja) h1,:lang(ko) h1{font-size:clamp(2rem,4.4vw,3.2rem);line-height:1.2;letter-spacing:0}
:lang(zh) h2,:lang(ja) h2,:lang(ko) h2,:lang(zh) .pillars h3,:lang(ja) .pillars h3,:lang(ko) .pillars h3{line-height:1.3;letter-spacing:0}
:lang(zh) :is(.kicker,.over,.keys h3,.opts legend,.code),:lang(ja) :is(.kicker,.over,.keys h3,.opts legend,.code),:lang(ko) :is(.kicker,.over,.keys h3,.opts legend,.code){letter-spacing:.03em}
@media(prefers-reduced-motion:reduce){*{transition:none!important;animation:none!important}}`

const landingRules = `.wrap{max-width:72rem;margin:0 auto;padding:0 1.5rem}
.head{border-bottom:1px solid var(--line)}
.top{display:flex;align-items:center;gap:.5rem;min-height:3.5rem;padding-top:.6rem;padding-bottom:.6rem}.top .brand{font-size:1.0625rem}
.top nav{display:flex;flex-wrap:nowrap;align-items:center;justify-content:flex-end;gap:.4rem;margin-left:auto;font-size:.875rem}
.top .btn,.top button,.top select{padding-top:.3rem;padding-bottom:.3rem;white-space:nowrap}
.top #btn-theme{width:2rem;height:2rem;min-width:2rem;min-height:2rem;padding:0}
@media(max-width:34rem){.wrap{padding:0 1rem}.top .btn{display:none}.top nav{gap:.3rem;font-size:.8125rem}.top button,.top select{padding:.28rem .6rem}.top select{padding-right:1.45rem}.top #btn-theme{width:1.9rem;height:1.9rem;min-width:1.9rem;min-height:1.9rem;padding:0}}
.hero{padding:2.5rem 0 0;text-align:center}
@media(min-width:64rem){.hero{padding:3rem 0 0}}
.kicker,.over{display:inline-flex;align-items:center;gap:.65rem;margin:0 0 .9rem;font:500 .75rem/1.4 MONO;letter-spacing:.1em;text-transform:uppercase;color:var(--mut)}
.kicker::before,.over::before{content:"";flex:none;width:1.4rem;height:2px;background:var(--acc)}
h1{margin:0 auto 1rem;max-width:21ch;font-size:clamp(2.2rem,4.7vw,3.65rem);font-weight:700;line-height:1.05;letter-spacing:-.035em;text-wrap:balance;overflow-wrap:break-word}
@media(max-width:24rem){h1{font-size:1.95rem}}
.lead{margin:0 auto;max-width:38rem;font-size:1.0625rem;line-height:1.55;color:var(--mut);text-wrap:pretty}
.cta{display:flex;flex-wrap:wrap;align-items:center;justify-content:center;gap:.7rem 1.15rem;margin:1.55rem 0 0}
.big{padding:.75rem 1.65rem;font-size:1.0625rem}
#engine{font:.75rem/1.5 MONO;color:var(--mut)}#engine:empty{display:none}
#engine::before{content:"";display:inline-block;width:.45rem;height:.45rem;margin-right:.5rem;border-radius:1px;background:var(--strong)}
#engine[data-state=ready]::before{background:var(--ok)}#engine[data-state=loading]::before{animation:beat 1.2s ease-in-out infinite}
@keyframes beat{50%{opacity:.3}}
.stage{margin:2.15rem 0 5rem}
@media(min-width:64rem){.stage{margin:2.4rem 0 6rem}}
.frame{background:var(--matte);border:1px solid var(--strong);border-radius:var(--rp);padding:0;overflow:hidden}
:root[data-theme=light] .frame{border-color:var(--line)}
@media(prefers-color-scheme:light){:root:not([data-theme=dark]) .frame{border-color:var(--line)}}
.frame img{display:block;width:100%;height:auto}
.stage figcaption{margin:.9rem auto 0;max-width:46rem;font:.8125rem/1.55 MONO;color:var(--mut);text-wrap:pretty}
.showcase{display:grid;gap:4.5rem;margin:0 0 5.5rem}
@media(min-width:64rem){.showcase{gap:6rem;margin:0 0 6.5rem}}
.split{display:grid;grid-template-columns:minmax(0,1fr);gap:1.75rem;align-items:center}
@media(min-width:56rem){.split{grid-template-columns:minmax(0,.82fr) minmax(0,1.18fr);gap:3.25rem}.split.flip{grid-template-columns:minmax(0,1.18fr) minmax(0,.82fr)}.split.flip .copy{order:2}.split.flip .frame{order:1}}
.copy h2{margin:0 0 .8rem;font-size:clamp(1.5rem,2.7vw,2.1rem);line-height:1.14;letter-spacing:-.025em;text-wrap:balance}
.copy p:last-child{margin:0;max-width:30rem;font-size:1rem;line-height:1.6;color:var(--mut);text-wrap:pretty}
.pillars{display:grid;margin:0 0 3.5rem;padding:0;list-style:none;border-top:1px solid var(--line);border-bottom:1px solid var(--line)}
.pillars li{padding:1.4rem 0;border-bottom:1px solid var(--line)}
.pillars li:last-child{border-bottom:0}
.pillars h3{margin:0 0 .35rem;font-size:1.0625rem;line-height:1.3;letter-spacing:-.01em}
.pillars p{margin:0;font-size:.9375rem;line-height:1.55;color:var(--mut);text-wrap:pretty}
@media(min-width:48rem){.pillars{grid-template-columns:repeat(3,1fr)}.pillars li{padding:1.75rem 1.75rem 1.75rem 0;border-bottom:0}.pillars li+li{padding-left:1.75rem;border-left:1px solid var(--line)}.pillars li:last-child{padding-right:0}}
.foot{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:.65rem 1.5rem;padding:1.4rem 0 2.5rem;font-size:.8125rem;color:var(--mut)}
.foot p{margin:0}.foot a{color:inherit}.foot a:hover{color:var(--fg)}.lic{font:.75rem/1.7 MONO}`

// artRules paint the 404 page's small SVG drawing (art.go: lostArt) in the
// colours of the page, so that it turns dark and light with it.
const artRules = `.i-c{fill:var(--card);stroke:var(--line)}.i-d{fill:none;stroke:var(--mut);stroke-width:1.25;stroke-dasharray:4 3}.i-p{fill:var(--head)}`

const editorRules = `html,body{height:100%;overflow:hidden}body{display:flex;flex-direction:column;font-size:13px;line-height:1.4;font-variant-numeric:tabular-nums}
#bar{display:grid;flex:none;grid-template-columns:minmax(0,1fr) auto auto;align-items:center;gap:6px 12px;min-height:40px;padding:0 10px;background:var(--raised);border-bottom:1px solid var(--line)}
.grp{display:flex;flex-wrap:nowrap;align-items:center;gap:4px}.lead{gap:12px;min-width:0}.grp-end{justify-content:flex-end}
#bar h1{margin:0;font-size:13px;line-height:1}#bar .brand svg{width:20px;height:20px}
.info{font:12px/1 MONO;color:var(--mut);white-space:nowrap}
#bar button,#bar select{height:28px;padding:0 10px;font-size:12px;white-space:nowrap;background:transparent;border-color:transparent}
#bar select{padding-right:24px}
#bar button:hover,#bar select:hover{background-color:var(--hover);border-color:var(--line)}#bar button:active{background:var(--press)}
#bar button[aria-disabled=true]:hover{background:transparent;border-color:transparent}
#bar .primary{margin-left:6px;background:var(--acc);border-color:var(--acc);color:var(--accfg);font-weight:600;padding:0 14px}
#bar .primary:hover{background:var(--acch);border-color:var(--acch)}#bar .primary:active{background:var(--accp)}
#bar #btn-theme{width:28px;min-width:28px;min-height:28px;padding:0}
#bar .sep{width:1px;height:16px;margin:0 6px;background:var(--line)}
.seg{display:inline-flex;gap:2px;padding:2px;background:var(--well);border:1px solid var(--line);border-radius:var(--r)}
#bar .seg button{height:22px;min-width:42px;padding:0 10px;font:500 12px/1 MONO;color:var(--mut);border:0;border-radius:var(--r)}
#bar .seg button:hover{color:var(--fg);background:var(--hover)}
#bar .seg button:active{background:var(--act)}
#bar .seg button[aria-pressed=true]{font-weight:600;color:var(--fg);background:var(--pick);box-shadow:var(--pickedge)}
@media(max-width:1179px){#bar .sep{margin:0 2px}#bar button{padding:0 7px}.lead{gap:8px}}
@media(max-width:1099px){#bar{display:flex;flex-wrap:wrap;padding:4px 10px}.lead{flex:1 1 auto}.grp-end{flex-wrap:wrap}}
#narrow{display:none;margin:0;font-size:12px;border-width:0 0 1px}@media(max-width:759px){#narrow{display:block}}
#recovery{position:fixed;top:48px;left:50%;transform:translateX(-50%);z-index:10;display:flex;flex-wrap:wrap;align-items:center;gap:8px 12px;max-width:calc(100vw - 2rem);padding:8px 14px;background:var(--raised);border:1px solid var(--strong);border-radius:var(--rp);font-size:12px}
#recovery-text{min-width:0}
.recovery-actions{display:flex;align-items:center;gap:6px}
#recovery button{height:26px;padding:0 10px;font-size:12px;white-space:nowrap}
#mygo{flex:1;min-height:0;position:relative}#loading{position:absolute;inset:0;display:grid;place-items:center;font:12px/1.4 MONO;color:var(--mut);pointer-events:none}
#preview{position:fixed;display:none;pointer-events:none;z-index:2}
#guides{position:fixed;display:none;pointer-events:none;z-index:3}
#guides span{position:absolute;display:block;box-shadow:0 0 0 1px rgba(0,0,0,.55)}
.g-action{inset:5%;border:1px solid rgba(255,255,255,.55)}.g-title{inset:10%;border:1px dashed rgba(255,255,255,.4)}
.g-cross{left:calc(50% - 10px);top:calc(50% - 10px);width:20px;height:20px;box-shadow:none!important;background:linear-gradient(rgba(255,255,255,.75),rgba(255,255,255,.75)) center/1px 100% no-repeat,linear-gradient(rgba(255,255,255,.75),rgba(255,255,255,.75)) center/100% 1px no-repeat}
#foot{display:flex;flex:none;align-items:center;gap:16px;height:26px;padding:0 10px;font-size:12px;color:var(--mut);background:var(--raised);border-top:1px solid var(--line)}
#status{flex:1;min-width:0;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
#autosave{display:inline-flex;align-items:center;gap:6px;white-space:nowrap;font:12px/1.4 MONO;color:var(--mut)}
#agent{display:inline-flex;align-items:center;gap:4px 14px;white-space:nowrap}
.agent-opt{display:inline-flex;align-items:center;gap:6px;cursor:pointer}.agent-opt:hover{color:var(--fg)}
#agent-badge{display:inline-flex;align-items:center;gap:6px;color:var(--fg)}
#agent-badge::before{content:"";width:7px;height:7px;border-radius:1px;background:var(--head);animation:agent-pulse 1s ease-in-out infinite}
@keyframes agent-pulse{0%,100%{opacity:1}50%{opacity:.3}}
#autosave-dot{width:6px;height:6px;border-radius:1px;background:var(--faint);flex:none}
#autosave[data-state=saved] #autosave-dot{background:var(--ok)}
#autosave[data-state=saving] #autosave-dot{background:var(--mut)}
#autosave[data-state=off] #autosave-dot{display:none}
.link-btn{height:auto;padding:0 2px;font:12px/1.4 FONT;color:var(--mut);background:transparent;border:0;border-radius:2px;text-decoration:underline;text-underline-offset:.15em}
.link-btn:hover,.link-btn:active{color:var(--fg);background:transparent;border:0}
#foot nav{white-space:nowrap}#foot a{color:inherit}#foot a:hover{color:var(--fg)}
dialog{width:min(27rem,calc(100vw - 2rem));max-height:calc(100vh - 2rem);padding:20px;overflow:auto;color:var(--fg);background:var(--card);border:1px solid var(--strong);border-radius:var(--rp)}
dialog::backdrop{background:rgba(8,8,9,.66)}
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
.chk:hover{border-color:var(--strong)}.chk input{margin:0}
.sub-actions{display:flex;gap:8px}.sub-actions button{flex:1;height:28px;font-size:12px}
.ar{display:grid;grid-row:span 2;place-items:center;width:26px;height:22px}.ar::before{content:"";border:1.5px solid var(--mut);border-radius:1px}
.r169::before{width:24px;height:14px}.r916::before{width:11px;height:20px}.r11::before{width:17px;height:17px}.r45::before{width:15px;height:19px}
#asr-run:focus{outline:0}
#asr-dialog{width:min(30rem,calc(100vw - 2rem))}#asr-dialog .field{display:flex;align-items:center;gap:10px;margin:14px 0 10px}#asr-dialog .field label{flex:none;font-size:12px}#asr-dialog .field select{flex:1;min-width:0;height:28px;padding-top:0;padding-bottom:0;font-size:12px}
#asr-dialog .line{align-items:center;margin:0 0 8px}.badge{display:inline-block;padding:2px 8px;font:500 11px/1.5 MONO;color:var(--mut);border:1px solid var(--line);border-radius:var(--r)}.badge[data-state=ready]{color:var(--ok);border-color:var(--ok)}.badge[data-state=off]{color:var(--mut);border-style:dashed}
#asr-message{min-height:1.4em;margin:0 0 10px}#asr-message[data-kind=error]{color:var(--fg);border-left:2px solid var(--acc);padding-left:8px}
#asr-dialog .sub-actions{flex-wrap:wrap}#asr-dialog .sub-actions button{flex:1 1 auto;white-space:normal;height:auto;min-height:28px;padding:4px 10px}
#export-run:focus{outline:0}.line{display:flex;gap:12px;justify-content:space-between;margin:0}.num,.facts dd{font:12px/1.5 MONO}
progress{display:block;width:100%;height:6px;margin:10px 0 12px;overflow:hidden;appearance:none;-webkit-appearance:none;background:var(--press);border:0;border-radius:1px}
progress::-webkit-progress-bar{background:var(--press)}progress::-webkit-progress-value{background:var(--fg)}progress::-moz-progress-bar{background:var(--fg)}
progress:indeterminate{background:linear-gradient(90deg,var(--press) 30%,var(--fg) 50%,var(--press) 70%) 0 0/200% 100%;animation:run 1.2s linear infinite}
progress:indeterminate::-webkit-progress-bar{background:transparent}progress:indeterminate::-moz-progress-bar{background:transparent}
@keyframes run{to{background-position:-200% 0}}
.facts{display:grid;grid-template-columns:auto 1fr;gap:4px 14px;margin:0 0 12px;font-size:12px}.facts dt{color:var(--mut)}.facts dd{margin:0}
#fatal{position:fixed;inset:0;z-index:20;display:grid;place-items:center;background:rgba(8,8,9,.66)}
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
