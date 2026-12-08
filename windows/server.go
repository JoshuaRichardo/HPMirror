package main

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	typeReset  = 0
	typeConfig = 1
	typeKey    = 2
	typeDelta  = 3
	typeScreen = 4 // ukuran layar HP: 2 x uint32
	typeAudio  = 5 // PCM 16-bit stereo 48 kHz
	maxPacket  = 8 << 20
)

//go:embed index.html
var indexHTML []byte

//go:embed logo.svg
var logoSVG []byte

type viewer struct {
	ch      chan []byte
	needKey bool
}

// Hub meneruskan video dari satu HP ke semua jendela penampil.
type Hub struct {
	mu        sync.Mutex
	authMu    sync.Mutex
	code      string
	fails     int
	phone     net.Conn
	config    []byte
	viewers   map[*viewer]bool
	usbStatus string
	screen    []byte
	commands  chan string
}

func NewHub(code string) *Hub {
	return &Hub{code: code, viewers: map[*viewer]bool{}, commands: make(chan string, 32)}
}

func newCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%06d", n.Int64())
}

func packet(t byte, p []byte) []byte {
	b := make([]byte, 5+len(p))
	b[0] = t
	binary.BigEndian.PutUint32(b[1:], uint32(len(p)))
	copy(b[5:], p)
	return b
}

// send tidak pernah memblokir: penampil yang lambat menunggu keyframe berikutnya.
func (v *viewer) send(b []byte) {
	select {
	case v.ch <- b:
	default:
		v.needKey = true
	}
}

func (h *Hub) Subscribe() *viewer {
	h.mu.Lock()
	defer h.mu.Unlock()
	v := &viewer{ch: make(chan []byte, 240), needKey: true}
	if h.screen != nil {
		v.send(h.screen)
	}
	if h.config != nil {
		v.send(h.config)
	}
	h.viewers[v] = true
	return v
}

func (h *Hub) Unsubscribe(v *viewer) {
	h.mu.Lock()
	delete(h.viewers, v)
	h.mu.Unlock()
}

func (h *Hub) publish(from net.Conn, t byte, b []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if from != h.phone {
		return
	}
	if t == typeConfig {
		h.config = b
	}
	if t == typeScreen {
		h.screen = b
	}
	for v := range h.viewers {
		switch {
		case t == typeScreen:
			v.send(b)
		case t == typeAudio:
			select { // suara yang tertinggal dibuang, video tidak ikut terganggu
			case v.ch <- b:
			default:
			}
		case t == typeConfig:
			v.needKey = true
			v.send(b)
		case t == typeKey:
			v.needKey = false
			v.send(b)
		case !v.needKey:
			v.send(b)
		}
	}
}

func (h *Hub) auth(code string, usb bool) bool {
	h.authMu.Lock()
	defer h.authMu.Unlock()
	h.mu.Lock()
	ok := usb || code == h.code
	if ok {
		h.fails = 0
	} else if h.fails++; h.fails >= 10 {
		h.code, h.fails = newCode(), 0
	}
	h.mu.Unlock()
	if !ok {
		time.Sleep(time.Second) // memperlambat tebak-tebakan kode
	}
	return ok
}

// HandlePhone melayani satu koneksi HP. usb=true untuk koneksi lewat adb reverse (loopback).
func (h *Hub) HandlePhone(c net.Conn, usb bool) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	hello := make([]byte, 10)
	if _, err := io.ReadFull(c, hello); err != nil || !bytes.Equal(hello[:4], []byte("HPM1")) {
		return
	}
	if !h.auth(string(hello[4:]), usb) {
		c.Write([]byte{0})
		return
	}
	if _, err := c.Write([]byte{1}); err != nil {
		return
	}
	h.mu.Lock()
	if h.phone != nil {
		h.phone.Close()
	}
	h.phone, h.config, h.screen = c, nil, nil
	for v := range h.viewers {
		v.needKey = true
		v.send(packet(typeReset, nil))
	}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.phone == c {
			h.phone, h.config, h.screen = nil, nil, nil
			for v := range h.viewers {
				v.send(packet(typeReset, nil))
			}
		}
	}()
	head := make([]byte, 5)
	for {
		c.SetDeadline(time.Now().Add(15 * time.Second))
		if _, err := io.ReadFull(c, head); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(head[1:])
		if n > maxPacket || head[0] < typeConfig || head[0] > typeAudio {
			return
		}
		p := make([]byte, n)
		if _, err := io.ReadFull(c, p); err != nil {
			return
		}
		h.publish(c, head[0], packet(head[0], p))
	}
}

func lanIPs() []string {
	out := []string{}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLinkLocalUnicast() {
				out = append(out, n.IP.String()+"  ("+i.Name+")")
			}
		}
	}
	return out
}

// webHandler hanya untuk komputer ini sendiri; pemeriksaan Host mencegah DNS rebinding.
func webHandler(h *Hub) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	mux.HandleFunc("/info", func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		info := map[string]any{"code": h.code, "connected": h.phone != nil, "usb": h.usbStatus}
		h.mu.Unlock()
		info["ips"] = lanIPs()
		json.NewEncoder(w).Encode(info)
	})
	mux.HandleFunc("/input", h.handleInput)
	mux.HandleFunc("/logo.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write(logoSVG)
	})
	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		f, ok := w.(http.Flusher)
		if !ok {
			return
		}
		v := h.Subscribe()
		defer h.Unsubscribe(v)
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Cache-Control", "no-store")
		f.Flush()
		for {
			select {
			case b := <-v.ch:
				if _, err := w.Write(b); err != nil {
					return
				}
				f.Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil || (host != "127.0.0.1" && host != "localhost") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
