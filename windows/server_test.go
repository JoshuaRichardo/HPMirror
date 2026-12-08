package main

import (
	"bytes"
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
