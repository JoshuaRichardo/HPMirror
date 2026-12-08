package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCommands(t *testing.T) {
	cases := map[string]string{
		`{"type":"tap","x":10,"y":20}`:                        "input tap 10 20",
		`{"type":"swipe","x":1,"y":2,"x2":3,"y2":4,"ms":300}`: "input swipe 1 2 3 4 300",
		`{"type":"key","key":"back"}`:                         "input keyevent 4",
		`{"type":"text","text":"halo dunia"}`:                 "input text 'halo%sdunia'",
		`{"type":"text","text":"a'; reboot; '"}`:              `input text 'a'\'';%sreboot;%s'\'''`,
		`{"type":"text","text":"$(id) && x"}`:                 "input text '$(id)%s&&%sx'",
	}
	for in, want := range cases {
		got, err := command([]byte(in))
		if err != nil || got != want {
			t.Errorf("%s => %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestCommandsRejected(t *testing.T) {
	for _, in := range []string{
		`{"type":"tap","x":-1,"y":2}`,
		`{"type":"tap","x":99999,"y":2}`,
		`{"type":"key","key":"4; reboot"}`,
		`{"type":"text","text":"baris\nbaru"}`,
		`{"type":"text","text":""}`,
		`{"type":"swipe","x":1,"y":2,"x2":3,"y2":4,"ms":999999}`,
		`{"type":"shell"}`,
		`bukan json`,
	} {
		if got, err := command([]byte(in)); err == nil {
			t.Errorf("%s accepted as %q", in, got)
		}
	}
}

// Situs web lain tidak boleh bisa mengendalikan HP (CSRF).
func TestInputRequiresOwnPage(t *testing.T) {
	h := NewHub("123456")
	post := func(header, origin string) int {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47801/input", strings.NewReader(`{"type":"key","key":"home"}`))
		if header != "" {
			r.Header.Set("X-HPMirror", header)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		webHandler(h).ServeHTTP(w, r)
		return w.Code
	}
	if c := post("", ""); c != http.StatusForbidden {
		t.Error("tanpa header:", c)
	}
	if c := post("1", "http://evil.example"); c != http.StatusForbidden {
		t.Error("origin asing:", c)
	}
	if c := post("1", "http://127.0.0.1:47801"); c != http.StatusNoContent {
		t.Error("halaman sendiri:", c)
	}
	if got := <-h.commands; got != "input keyevent 3" {
		t.Error(got)
	}
}
