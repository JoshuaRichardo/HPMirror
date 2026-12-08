package main

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const phonePort = "47800"

func fatal(msg string, err error) {
	fmt.Println(msg, err)
	fmt.Println("Tekan Enter untuk keluar.")
	fmt.Scanln()
	os.Exit(1)
}

// findAdb mencari adb di folder aplikasi, lalu di PATH.
func findAdb() string {
	name := "adb"
	if runtime.GOOS == "windows" {
		name = "adb.exe"
	}
	if exe, err := os.Executable(); err == nil {
		for _, p := range []string{filepath.Join(filepath.Dir(exe), name), filepath.Join(filepath.Dir(exe), "platform-tools", name)} {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	p, _ := exec.LookPath(name)
	return p
}

func keepUSB(h *Hub) {
	for ; ; time.Sleep(3 * time.Second) {
		status := "adb.exe tidak ditemukan (lihat BACA-SAYA)"
		if adb := findAdb(); adb != "" {
			out, err := exec.Command(adb, "-d", "reverse", "tcp:"+phonePort, "tcp:"+phonePort).CombinedOutput()
			status = "siap"
			if err != nil {
				status = strings.TrimSpace(string(out))
			}
		}
		h.mu.Lock()
		h.usbStatus = status
		h.mu.Unlock()
	}
}

func openWindow(url string) {
	if runtime.GOOS != "windows" {
		return
	}
	for _, browser := range []string{"msedge", "chrome"} {
		if exec.Command("cmd", "/c", "start", "", browser, "--app="+url).Run() == nil {
			return
		}
	}
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func main() {
	noOpen := flag.Bool("no-open", false, "jangan buka jendela")
	code := flag.String("code", newCode(), "kode 6 angka")
	flag.Parse()
	h := NewHub(*code)

	phones, err := net.Listen("tcp4", ":"+phonePort)
	if err != nil {
		fatal("Port "+phonePort+" tidak bisa dipakai (aplikasi sudah berjalan?):", err)
	}
	web, err := net.Listen("tcp4", "127.0.0.1:47801")
	if err != nil {
		fatal("Port 47801 tidak bisa dipakai:", err)
	}
	go func() {
		for {
			c, err := phones.Accept()
			if err != nil {
				time.Sleep(time.Second)
				continue
			}
			usb := c.RemoteAddr().(*net.TCPAddr).IP.IsLoopback()
			go h.HandlePhone(c, usb)
		}
	}()
	go keepUSB(h)
	go runCommands(h)

	url := "http://127.0.0.1:47801/"
	fmt.Println("HP Mirror berjalan. Tampilan:", url)
	fmt.Println("Biarkan jendela ini terbuka. Tutup untuk berhenti.")
	if !*noOpen {
		openWindow(url)
	}
	if err := http.Serve(web, webHandler(h)); err != nil {
		fatal("Server berhenti:", err)
	}
}
