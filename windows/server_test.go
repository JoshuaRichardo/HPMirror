package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func dial(t *testing.T, h *Hub, code string, loopbackTrusted bool) (net.Conn, byte) {
	a, b := net.Pipe()
	go h.HandlePhone(b, loopbackTrusted)
	a.SetDeadline(time.Now().Add(5 * time.Second))
	a.Write(append([]byte("HPM1"), code...))
	r := make([]byte, 1)
	if _, err := io.ReadFull(a, r); err != nil {
		t.Fatal(err)
	}
	return a, r[0]
}

func TestWrongCodeRejected(t *testing.T) {
	h := NewHub("123456")
	if _, r := dial(t, h, "000000", false); r != 0 {
		t.Fatal("wrong code accepted")
	}
}

func TestUSBNeedsNoCode(t *testing.T) {
	h := NewHub("123456")
	if _, r := dial(t, h, "000000", true); r != 1 {
		t.Fatal("usb rejected")
	}
}

func TestNewViewerGetsConfigThenKeyframe(t *testing.T) {
	h := NewHub("123456")
	c, r := dial(t, h, "123456", false)
	if r != 1 {
		t.Fatal("rejected")
	}
	c.Write(packet(typeConfig, []byte("cfg")))
	c.Write(packet(typeDelta, []byte("sync"))) // guarantees config was processed
	v := h.Subscribe()
	defer h.Unsubscribe(v)
	c.Write(packet(typeDelta, []byte("skip")))
	c.Write(packet(typeKey, []byte("key")))
	for _, want := range [][]byte{packet(typeConfig, []byte("cfg")), packet(typeKey, []byte("key"))} {
		select {
		case got := <-v.ch:
			if !bytes.Equal(got, want) {
				t.Fatalf("got %q want %q", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timeout")
		}
	}
}

func TestOversizedPacketDisconnects(t *testing.T) {
	h := NewHub("123456")
	c, _ := dial(t, h, "123456", false)
	c.Write([]byte{typeKey, 0xff, 0xff, 0xff, 0xff})
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("connection kept open")
	}
}

func TestForeignHostBlocked(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://evil.example/info", nil)
	w := httptest.NewRecorder()
	webHandler(NewHub("123456")).ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatal(w.Code)
	}
}

func TestAudioDoesNotWaitForKeyframeAndScreenIsCached(t *testing.T) {
	h := NewHub("123456")
	c, _ := dial(t, h, "123456", false)
	c.Write(packet(typeScreen, []byte("size")))
	c.Write(packet(typeDelta, []byte("sync")))
	v := h.Subscribe()
	defer h.Unsubscribe(v)
	c.Write(packet(typeAudio, []byte("pcm")))
	for _, want := range [][]byte{packet(typeScreen, []byte("size")), packet(typeAudio, []byte("pcm"))} {
		select {
		case got := <-v.ch:
			if !bytes.Equal(got, want) {
				t.Fatalf("got %q want %q", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timeout")
		}
	}
}

// ---- komputer -> HP ----

func dialWatcher(t *testing.T, h *Hub, code string, usb bool) (net.Conn, byte) {
	a, b := net.Pipe()
	go h.HandlePhone(b, usb)
	a.SetDeadline(time.Now().Add(5 * time.Second))
	a.Write(append([]byte("HPV1"), code...))
	r := make([]byte, 1)
	if _, err := io.ReadFull(a, r); err != nil {
		t.Fatal(err)
	}
	return a, r[0]
}

func waitFor(t *testing.T, what string, cond func() bool) {
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timeout:", what)
}

func readPacket(t *testing.T, c net.Conn) (byte, []byte) {
	head := make([]byte, 5)
	if _, err := io.ReadFull(c, head); err != nil {
		t.Fatal(err)
	}
	p := make([]byte, binary.BigEndian.Uint32(head[1:]))
	if _, err := io.ReadFull(c, p); err != nil {
		t.Fatal(err)
	}
	return head[0], p
}

func size(w, h uint32) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint32(b, w)
	binary.BigEndian.PutUint32(b[4:], h)
	return b
}

func TestWatcherWrongCodeRejected(t *testing.T) {
	h := NewHub("123456")
	if _, r := dialWatcher(t, h, "000000", false); r != 0 {
		t.Fatal("kode salah diterima")
	}
	if h.watching() {
		t.Fatal("tidak boleh terdaftar")
	}
}

func TestWatcherGetsCachedSizeThenWaitsForKeyframe(t *testing.T) {
	h := NewHub("123456")
	h.publishPC(typeScreen, packet(typeScreen, size(1920, 1080)))
	c, r := dialWatcher(t, h, "000000", true)
	if r != 1 {
		t.Fatal("ditolak")
	}
	waitFor(t, "terdaftar", h.watching)
	h.publishPC(typeDelta, packet(typeDelta, []byte("lama"))) // sebelum keyframe: dibuang
	h.publishPC(typeKey, packet(typeKey, []byte("key")))
	h.publishPC(typeDelta, packet(typeDelta, []byte("baru")))
	h.publishPC(typeAudio, packet(typeAudio, []byte("pcm")))
	want := []struct {
		t byte
		p string
	}{{typeScreen, string(size(1920, 1080))}, {typeKey, "key"}, {typeDelta, "baru"}, {typeAudio, "pcm"}}
	for _, w := range want {
		if gt, gp := readPacket(t, c); gt != w.t || string(gp) != w.p {
			t.Fatalf("dapat %d %q, mau %d %q", gt, gp, w.t, w.p)
		}
	}
}

func TestNewSizeMakesWatcherWaitForNewKeyframe(t *testing.T) {
	h := NewHub("123456")
	c, _ := dialWatcher(t, h, "000000", true)
	waitFor(t, "terdaftar", h.watching)
	h.publishPC(typeScreen, packet(typeScreen, size(1280, 720)))
	h.publishPC(typeKey, packet(typeKey, []byte("k1")))
	h.publishPC(typeScreen, packet(typeScreen, size(1920, 1080)))
	h.publishPC(typeDelta, packet(typeDelta, []byte("sisa")))
	h.publishPC(typeKey, packet(typeKey, []byte("k2")))
	for _, w := range []string{string(size(1280, 720)), "k1", string(size(1920, 1080)), "k2"} {
		if _, gp := readPacket(t, c); string(gp) != w {
			t.Fatalf("dapat %q, mau %q", gp, w)
		}
	}
}

func TestResetReachesWatcherAndClearsCache(t *testing.T) {
	h := NewHub("123456")
	h.publishPC(typeScreen, packet(typeScreen, size(1920, 1080)))
	c, _ := dialWatcher(t, h, "000000", true)
	waitFor(t, "terdaftar", h.watching)
	readPacket(t, c) // ukuran
	h.publishPC(typeReset, packet(typeReset, nil))
	if gt, _ := readPacket(t, c); gt != typeReset {
		t.Fatal("reset tidak sampai")
	}
	c2, _ := dialWatcher(t, h, "000000", true)
	waitFor(t, "dua penonton", func() bool { h.mu.Lock(); defer h.mu.Unlock(); return len(h.pcViewers) == 2 })
	h.publishPC(typeKey, packet(typeKey, []byte("k")))
	if gt, _ := readPacket(t, c2); gt != typeKey {
		t.Fatal("penonton baru tidak boleh menerima ukuran lama, dapat", gt)
	}
}

func TestWatcherLeavesWhenConnectionCloses(t *testing.T) {
	h := NewHub("123456")
	c, _ := dialWatcher(t, h, "000000", true)
	waitFor(t, "terdaftar", h.watching)
	c.Close()
	waitFor(t, "dilepas", func() bool { return !h.watching() })
}

func TestWatcherReceivesPing(t *testing.T) {
	old := pingEvery
	pingEvery = 30 * time.Millisecond
	defer func() { pingEvery = old }()
	h := NewHub("123456")
	c, _ := dialWatcher(t, h, "000000", true)
	if gt, gp := readPacket(t, c); gt != typePing || len(gp) != 0 {
		t.Fatal(gt, gp)
	}
}

func TestSlowWatcherDoesNotBlockOthersOrPublisher(t *testing.T) {
	h := NewHub("123456")
	slow := h.subscribePC() // tidak pernah dibaca
	fast := h.subscribePC()
	done := make(chan struct{})
	go func() {
		h.publishPC(typeKey, packet(typeKey, []byte("k")))
		for i := 0; i < 1000; i++ {
			h.publishPC(typeDelta, packet(typeDelta, []byte("d")))
			select { // yang cepat menguras
			case <-fast.ch:
			default:
			}
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("publisher terblokir")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !slow.needKey {
		t.Fatal("penonton lambat harus menunggu keyframe berikutnya")
	}
}

func TestPushValidation(t *testing.T) {
	h := NewHub("123456")
	v := h.subscribePC()
	post := func(header bool, body []byte) int {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47801/push", bytes.NewReader(body))
		if header {
			r.Header.Set("X-HPMirror", "1")
			r.Header.Set("Origin", "http://127.0.0.1:47801")
		}
		w := httptest.NewRecorder()
		webHandler(h).ServeHTTP(w, r)
		return w.Code
	}
	cases := []struct {
		name   string
		header bool
		body   []byte
		want   int
	}{
		{"tanpa header", false, []byte{typeKey, 1}, 403},
		{"kosong", true, nil, 400},
		{"jenis config tidak boleh", true, []byte{typeConfig, 1}, 400},
		{"jenis ping tidak boleh", true, []byte{typePing}, 400},
		{"ukuran pendek", true, []byte{typeScreen, 0, 0, 7, 128}, 400},
		{"ukuran nol", true, append([]byte{typeScreen}, size(0, 1080)...), 400},
		{"ukuran raksasa", true, append([]byte{typeScreen}, size(99999, 1080)...), 400},
		{"key kosong", true, []byte{typeKey}, 400},
		{"reset berisi", true, []byte{typeReset, 1}, 400},
		{"ukuran sah", true, append([]byte{typeScreen}, size(1920, 1080)...), 204},
		{"key sah", true, []byte{typeKey, 0, 0, 0, 1}, 204},
	}
	for _, c := range cases {
		if got := post(c.header, c.body); got != c.want {
			t.Errorf("%s: %d, mau %d", c.name, got, c.want)
		}
	}
	if len(v.ch) != 2 { // hanya dua yang sah yang diteruskan
		t.Errorf("diteruskan %d paket, mau 2", len(v.ch))
	}
}

func TestPushRejectsForeignOrigin(t *testing.T) {
	h := NewHub("123456")
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47801/push", bytes.NewReader([]byte{typeKey, 1}))
	r.Header.Set("X-HPMirror", "1")
	r.Header.Set("Origin", "http://evil.example")
	w := httptest.NewRecorder()
	webHandler(h).ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatal(w.Code)
	}
}

func TestInfoReportsViewing(t *testing.T) {
	h := NewHub("123456")
	get := func() bool {
		w := httptest.NewRecorder()
		webHandler(h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:47801/info", nil))
		var m map[string]any
		json.NewDecoder(w.Body).Decode(&m)
		return m["viewing"] == true
	}
	if get() {
		t.Fatal("belum ada penonton")
	}
	v := h.subscribePC()
	if !get() {
		t.Fatal("harus melapor ada penonton")
	}
	h.unsubscribePC(v)
}
