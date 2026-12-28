package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	qr "github.com/skip2/go-qrcode"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var page []byte

const port = ":47861"
const local = "127.0.0.1" + port

type Item struct {
	ID, Name, Text, From string
	Size, Time           int64
}
type App struct {
	sync.Mutex
	Dir, Admin, Phone, Pin string
	Until                  time.Time
	Hosts                  []string
	Items                  []Item
	Update                 chan struct{}
	Stop                   chan struct{}
}

func token() string { return rand.Text() }
func load(dir string) *App {
	a := &App{Dir: dir, Admin: token(), Update: make(chan struct{}), Stop: make(chan struct{}, 1)}
	raw, err := os.ReadFile(filepath.Join(dir, "history.json"))
	if err == nil {
		if err = json.Unmarshal(raw, &a.Items); err != nil {
			log.Fatal(err)
		}
	} else if !os.IsNotExist(err) {
		log.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "device"))
	a.Phone = string(b)
	return a
}
func (a *App) save(name string, b []byte) error {
	p := filepath.Join(a.Dir, name)
	if err := os.WriteFile(p+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}
func (a *App) add(i Item) error {
	a.Lock()
	defer a.Unlock()
	list := append(a.Items, i)
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err = a.save("history.json", b); err != nil {
		return err
	}
	a.Items = list
	close(a.Update)
	a.Update = make(chan struct{})
	return nil
}
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	deny := func() { http.Error(w, "请重新扫码配对", 403) }
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	peer := net.ParseIP(ip)
	pc := r.Host == local && peer.IsLoopback()
	allowed := pc
	for _, v := range a.Hosts {
		if r.Host == v && peer.IsPrivate() {
			allowed = true
		}
	}
	if !allowed || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host) {
		deny()
		return
	}
	p := r.URL.Path
	if p == "/" && r.Method == "GET" {
		h.Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
		return
	}
	if r.Method == "POST" {
		if r.Header.Get("X-Airbox") != "1" {
			deny()
			return
		}
	} else if r.Method != "GET" {
		deny()
		return
	}
	a.Lock()
	if p == "/pair" && r.Method == "POST" {
		defer a.Unlock()
		b, _ := io.ReadAll(io.LimitReader(r.Body, 100))
		key := a.Admin
		if pc {
			if string(b) != key {
				deny()
				return
			}
		} else {
			if a.Pin == "" || string(b) != a.Pin || time.Now().After(a.Until) {
				deny()
				return
			}
			key = token()
			if a.save("device", []byte(key)) != nil {
				http.Error(w, "写入失败", 500)
				return
			}
			a.Phone = key
			a.Pin = ""
		}
		http.SetCookie(w, &http.Cookie{Name: "ab", Value: key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 31536000})
		return
	}
	c, err := r.Cookie("ab")
	if err != nil || c.Value == "" || !(pc && c.Value == a.Admin || !pc && c.Value == a.Phone) {
		a.Unlock()
		deny()
		return
	}
	if !pc && (p == "/stop" || p == "/qr") {
		a.Unlock()
		deny()
		return
	}
	if pc && p == "/qr" && r.Method == "POST" {
		a.Pin = token()
		a.Until = time.Now().Add(3 * time.Minute)
		pin := a.Pin
		a.Unlock()
		codes := map[string][]byte{}
		for _, v := range a.Hosts {
			codes[v], _ = qr.Encode("http://"+v+"/#"+pin, qr.Medium, 256)
		}
		json.NewEncoder(w).Encode(codes)
		return
	}
	if pc && p == "/stop" && r.Method == "POST" {
		a.Unlock()
		select {
		case a.Stop <- struct{}{}:
		default:
		}
		return
	}
	items, ch := a.Items, a.Update
	a.Unlock()
	switch r.Method + " " + p {
	case "GET /list":
		last := "-"
		if len(items) > 0 {
			last = items[len(items)-1].ID
		}
		if r.URL.Query().Get("last") == last {
			select {
			case <-ch:
			case <-time.After(25 * time.Second):
			case <-r.Context().Done():
				return
			}
			a.Lock()
			items = a.Items
			a.Unlock()
		}
		if len(items) > 100 {
			items = items[len(items)-100:]
		}
		json.NewEncoder(w).Encode(items)
	case "GET /file":
		for _, i := range items {
			if i.ID == r.URL.Query().Get("id") && i.Name != "" {
				h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": i.Name}))
				h.Set("Content-Type", "application/octet-stream")
				http.ServeFile(w, r, filepath.Join(a.Dir, i.ID+".bin"))
				return
			}
		}
		http.NotFound(w, r)
	case "POST /send":
		i := Item{ID: token(), From: "iPhone", Time: time.Now().UnixMilli()}
		if pc {
			i.From = "Windows"
		}
		path := filepath.Join(a.Dir, i.ID+".bin")
		if r.URL.Query().Has("name") {
			i.Name = filepath.Base(r.URL.Query().Get("name"))
			if len(i.Name) > 800 || i.Name == "." || strings.ContainsAny(i.Name, "\r\n") {
				http.Error(w, "文件名无效", 400)
				return
			}
			f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if e != nil {
				http.Error(w, "无法保存文件", 500)
				return
			}
			i.Size, e = io.Copy(f, r.Body)
			if f.Close() != nil || e != nil {
				os.Remove(path)
				http.Error(w, "传输中断", 500)
				return
			}
		} else {
			b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
			if e != nil || len(b) == 0 {
				http.Error(w, "文字限 64 KB", 400)
				return
			}
			i.Text = string(b)
		}
		if a.add(i) != nil {
			if i.Name != "" {
				os.Remove(path)
			}
			http.Error(w, "无法保存记录", 500)
		}
	default:
		http.NotFound(w, r)
	}
}
func main() {
	root := os.Getenv("LOCALAPPDATA")
	if root == "" {
		root = os.TempDir()
	}
	dir := filepath.Join(root, "AirBox")
	if err := os.MkdirAll(dir, 0700); err != nil {
		log.Fatal(err)
	}
	ln, e := net.Listen("tcp4", local)
	if e != nil {
		exec.Command("rundll32", "url.dll,FileProtocolHandler", "http://"+local+"/").Start()
		return
	}
	a := load(dir)
	ls := []net.Listener{ln}
	ips, _ := net.InterfaceAddrs()
	for _, addr := range ips {
		ip, _, _ := net.ParseCIDR(addr.String())
		if ip.To4() == nil || !ip.IsPrivate() {
			continue
		}
		host := ip.String() + port
		if l, e := net.Listen("tcp4", host); e == nil {
			ls = append(ls, l)
			a.Hosts = append(a.Hosts, host)
		}
	}
	s := &http.Server{Handler: a, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	for _, l := range ls {
		go s.Serve(l)
	}
	u := "http://" + local + "/#" + url.PathEscape(a.Admin)
	if len(os.Args) > 1 && os.Args[1] == "--test" {
		fmt.Println(u)
	} else {
		exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	}
	<-a.Stop
	time.Sleep(250 * time.Millisecond)
}
