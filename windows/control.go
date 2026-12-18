package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

var keyCodes = map[string]int{
	"back": 4, "home": 3, "recents": 187, "power": 26, "volup": 24, "voldown": 25,
	"enter": 66, "backspace": 67, "delete": 112, "tab": 61,
	"up": 19, "down": 20, "left": 21, "right": 22,
}

type event struct {
	Type string `json:"type"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
	X2   int    `json:"x2"`
	Y2   int    `json:"y2"`
	Ms   int    `json:"ms"`
	Key  string `json:"key"`
	Text string `json:"text"`
}

var errBad = errors.New("perintah tidak sah")

// command mengubah kejadian dari jendela penampil menjadi satu baris perintah shell Android.
// Hanya angka, tombol terdaftar, dan teks ASCII yang dikutip yang boleh lewat.
func command(body []byte) (string, error) {
	var e event
	if err := json.Unmarshal(body, &e); err != nil {
		return "", errBad
	}
	for _, n := range []int{e.X, e.Y, e.X2, e.Y2} {
		if n < 0 || n > 10000 {
			return "", errBad
		}
	}
	switch e.Type {
	case "tap":
		return fmt.Sprintf("input tap %d %d", e.X, e.Y), nil
	case "swipe":
		if e.Ms < 1 || e.Ms > 5000 {
			return "", errBad
		}
		return fmt.Sprintf("input swipe %d %d %d %d %d", e.X, e.Y, e.X2, e.Y2, e.Ms), nil
	case "key":
		if code, ok := keyCodes[e.Key]; ok {
			return fmt.Sprintf("input keyevent %d", code), nil
		}
	case "text":
		if e.Text == "" || len(e.Text) > 200 {
			return "", errBad
		}
		for _, r := range e.Text {
			if r < 32 || r > 126 {
				return "", errBad
			}
		}
		t := strings.ReplaceAll(e.Text, "'", `'\''`)
		return "input text '" + strings.ReplaceAll(t, " ", "%s") + "'", nil
	}
	return "", errBad
}

// ownPage: hanya halaman Mirror sendiri yang boleh mengirim perintah atau layar.
// Header khusus memaksa preflight CORS, sehingga situs lain tidak bisa melakukannya.
func ownPage(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return r.Method == http.MethodPost && r.Header.Get("X-HPMirror") == "1" && (origin == "" || origin == "http://"+r.Host)
}

func (h *Hub) handleInput(w http.ResponseWriter, r *http.Request) {
	if !ownPage(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 2048))
	if err != nil {
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
	line, err := command(body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	select {
	case h.commands <- line:
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "antrean penuh", http.StatusTooManyRequests)
	}
}

// runCommands menjalankan perintah lewat satu "adb shell" yang dibiarkan terbuka.
func runCommands(h *Hub) {
	var shell *exec.Cmd
	var stdin io.WriteCloser
	var done chan struct{}
	for line := range h.commands {
		if shell != nil {
			select {
			case <-done:
				shell = nil
			default:
			}
		}
		if shell == nil {
			adb := findAdb()
			if adb == "" {
				continue
			}
			c := exec.Command(adb, "-d", "shell")
			in, err := c.StdinPipe()
			if err != nil || c.Start() != nil {
				time.Sleep(time.Second)
				continue
			}
			shell, stdin, done = c, in, make(chan struct{})
			go func(c *exec.Cmd, done chan struct{}) {
				c.Wait()
				close(done)
			}(c, done)
		}
		if _, err := io.WriteString(stdin, line+"\n"); err != nil {
			shell.Process.Kill()
			shell = nil
		}
	}
}
