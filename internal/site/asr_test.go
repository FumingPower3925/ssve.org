package site

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/i18n"
)

// The recognizer of Auto-caption is one file, taken from one commit of its
// project and not built here: this pins it, so that it changes only when
// someone means to change it (asr/PROVENANCE says how).
const (
	tinyASRBytes  = 885977
	tinyASRSHA256 = "feaf674f85b66ff80243397f3c10f103d5eef92ffae277490601ea45af2eb0e7"
	tinyASRCommit = "82df8aaa266baacd80f54f80459028dd24e55b31"
)

func TestTinyASRIsTheOneThatWasVendored(t *testing.T) {
	wasm, err := asset("asr/tinyasr.wasm")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasm)
	if len(wasm) != tinyASRBytes || hex.EncodeToString(sum[:]) != tinyASRSHA256 {
		t.Errorf("asr/tinyasr.wasm is %d bytes, sha256 %x: not the one of %s (see asr/PROVENANCE)", len(wasm), sum, tinyASRCommit)
	}
	if string(wasm[:4]) != "\x00asm" {
		t.Error("asr/tinyasr.wasm is not WebAssembly")
	}
	prov, err := asset("asr/PROVENANCE")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{tinyASRCommit, tinyASRSHA256, "885977", "TestTinyASRIsTheOneThatWasVendored", "tinylid.bin.gz", "40237963d6012b31ac8a62a3efe887f0a1a1a07ed6dd99bf0b3e48b739029876"} {
		if !strings.Contains(string(prov), want) {
			t.Errorf("asr/PROVENANCE does not say %s", want)
		}
	}
	for _, name := range []string{"asr/LICENSE-tinyasr", "asr/NOTICE"} {
		if b, err := asset(name); err != nil || len(b) == 0 {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// file is a file of the list of packs: whole, or in parts, at the addresses
// that have it.
type speechFile struct {
	ID    string   `json:"id"`
	Langs []string `json:"langs"`
	Bytes int64    `json:"bytes"`
	// Unpacked is the size of the file once unzipped, given for some;
	// Revision the commit of the repository of a pack that is not the
	// one of the list.
	Unpacked int64  `json:"unpackedBytes"`
	Revision string `json:"revision"`
	SHA256   string `json:"sha256"`
	URLs     []struct {
		Base  string   `json:"base"`
		File  string   `json:"file"`
		Parts []string `json:"parts"`
	} `json:"urls"`
}

type speechList struct {
	Version  int          `json:"version"`
	Revision string       `json:"revision"`
	VAD      speechFile   `json:"vad"`
	LID      speechFile   `json:"lid"`
	Packs    []speechFile `json:"packs"`
}

func TestSpeechModelList(t *testing.T) {
	data, err := asset("asr/models.json")
	if err != nil {
		t.Fatal(err)
	}
	var list speechList
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	if list.Version != 10 {
		t.Errorf("version %d: the recognizer reports 10", list.Version)
	}
	if !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(list.Revision) {
		t.Errorf("revision %q is not a commit", list.Revision)
	}
	var ids []string
	covered := map[string]bool{}
	for _, f := range append([]speechFile{list.VAD, list.LID}, list.Packs...) {
		ids = append(ids, f.ID)
		if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(f.SHA256) || f.Bytes <= 0 || len(f.URLs) == 0 {
			t.Errorf("%s: sha256 %q, %d bytes, %d addresses", f.ID, f.SHA256, f.Bytes, len(f.URLs))
		}
		for _, u := range f.URLs {
			// One address: a base ending in a slash, and a file or its parts.
			base, err := url.Parse(u.Base)
			if err != nil || base.Scheme != "https" || !strings.HasSuffix(u.Base, "/") || (base.Host != "huggingface.co" && !strings.HasSuffix(base.Host, ".hf.co")) {
				t.Errorf("%s: base %q is not an address the policy lets the page connect to", f.ID, u.Base)
			}
			rev := list.Revision
			if f.Revision != "" {
				rev = f.Revision
				if !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(rev) || rev == list.Revision {
					t.Errorf("%s: revision %q is not a commit of its own", f.ID, rev)
				}
			}
			if !strings.Contains(u.Base, "/resolve/"+rev+"/") {
				t.Errorf("%s: base %q is not pinned to the revision %s", f.ID, u.Base, rev)
			}
			if (u.File == "") == (len(u.Parts) == 0) || strings.Contains(u.File, "/") {
				t.Errorf("%s: an address must have a file, or parts, not both: %+v", f.ID, u)
			}
		}
		for _, l := range f.Langs {
			covered[l] = true
		}
	}
	want := []string{"silero-vad", "tinylid", "en-ru-uk", "en-es-it-pt", "fr-de", "ja", "ko", "zh", "ca"}
	if !slices.Equal(ids, want) {
		t.Errorf("files %v, want %v", ids, want)
	}
	// Every language of the site has a pack, Catalan's being the one of
	// Softcatalà, pinned as it was checked: to its commit, its size and sum.
	for _, l := range i18n.Langs() {
		if !covered[string(l)] {
			t.Errorf("language %s: has no pack", l)
		}
	}
	// The language detector of Auto-detect is the one that was checked: the
	// same revision as the list, its sizes and its sum.
	if f := list.LID; f.ID != "tinylid" || f.Bytes != 3877996 || f.Unpacked != 4443098 || f.SHA256 != "40237963d6012b31ac8a62a3efe887f0a1a1a07ed6dd99bf0b3e48b739029876" ||
		f.Revision != "" || len(f.URLs) != 1 || f.URLs[0].File != "tinylid.bin.gz" || !strings.Contains(f.URLs[0].Base, "/TelegramMessenger/TinyASR/resolve/"+list.Revision+"/models/") {
		t.Errorf("the language detector is not the one of TinyASR that was checked: %+v", f)
	}
	for _, f := range list.Packs {
		if f.ID != "ca" {
			continue
		}
		if f.Bytes != 29186299 || f.Unpacked != 33649104 || f.SHA256 != "341896451eef262948cc688e17505fa584a1b09991416f9c2f25f3b642190dcd" ||
			f.Revision != "703297aa591b9ff05cb60c72e0e20129f648a5c7" || !slices.Equal(f.Langs, []string{"ca"}) ||
			len(f.URLs) != 1 || f.URLs[0].Base != "https://huggingface.co/softcatala/tinyasr-ca/resolve/703297aa591b9ff05cb60c72e0e20129f648a5c7/models/" || f.URLs[0].File != "ca.tzf.gz" {
			t.Errorf("the Catalan pack is not the one of softcatala/tinyasr-ca that was checked: %+v", f)
		}
	}
	notice, err := asset("asr/NOTICE")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"TinyLID", "tinylid.bin.gz", "softcatala/tinyasr-ca", "Softcatalà", "Apache License 2.0", "ParlamentParla v3", "CC BY 4.0", "Common Voice Catalan 28"} {
		if !strings.Contains(string(notice), want) {
			t.Errorf("asr/NOTICE does not say %s", want)
		}
	}
}

// The worker and the page that starts it keep to what the policy allows.
func TestSpeechWorkerAndPage(t *testing.T) {
	files := build(t)
	worker := string(files[one(t, files, `editor/asr-worker\..*\.js`)])
	bridge := string(files[one(t, files, `editor/bridge\..*\.js`)])
	if n := strings.Count(worker, "\n"); n < 100 || n > 260 {
		t.Errorf("the worker is %d lines", n)
	}
	for _, want := range []string{"'init'", "'model'", "'transcribe'", "'free'", "'ready'", "'lid-load'", "'lid-push'", "'lid-finish'", "tinylid_load", "tinylid_set_vad", "tinylid_speech", "tinylid_predict", "tinylid_free", "tinyasr_file_next", "tinyasr_version", "DecompressionStream", "80000"} {
		if !strings.Contains(worker, want) {
			t.Errorf("the worker does not speak of %s", want)
		}
	}
	// The worker has no network of its own but the file the page names.
	if n := strings.Count(worker, "fetch("); n != 1 {
		t.Errorf("the worker fetches %d times", n)
	}
	// The detector answers for all its languages, never forced to one of ours.
	if strings.Contains(worker, "tinylid_detect") || strings.Contains(worker, "tinylid_restrict") {
		t.Error("the worker restricts the detector to a list of languages")
	}
	// Trusted Types: one worker, made through a policy that lets one address in.
	if n := strings.Count(bridge, "new Worker("); n != 1 {
		t.Errorf("bridge.js starts %d workers", n)
	}
	for _, want := range []string{"createPolicy('ssve-asr'", "createScriptURL", "u !== url", "TAG.asrWorker", "new Worker(asrWorkerURL())", "credentials: 'omit'", "referrerPolicy: 'no-referrer'", "'ssve-models'", "crypto.subtle.digest('SHA-256'"} {
		if !strings.Contains(bridge, want) {
			t.Errorf("bridge.js lacks %s", want)
		}
	}
	// The models are downloaded on a click, and nowhere else.
	if !strings.Contains(bridge, "$('asr-download').addEventListener('click', asrDownload)") || strings.Count(bridge, "asrFetch(") != 2 {
		t.Error("the speech models are not fetched on the click of the button alone")
	}
}
