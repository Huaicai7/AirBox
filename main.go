package main

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"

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
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var templateHTML []byte

var uiVersion = fmt.Sprintf("%x", sha256.Sum256(templateHTML))[:12]
var page = []byte(strings.Replace(string(templateHTML), "__UI_VERSION__", uiVersion, 1))

var port = ":47861"
var local = "127.0.0.1" + port

type Item struct {
	Stored, FileID       string `json:",omitempty"`
	ID, Name, Text, From string
	Image                string `json:",omitempty"`
	Size, Time           int64
}
type App struct {
	Data       string
	Days       int
	Manage     sync.Mutex
	shareIssue string
	shareUntil time.Time
	sync.Mutex
	Dir, Admin, Phone, Pin string
	Until                  time.Time
	Move                   string
	MoveUntil              time.Time
	Hosts                  []string
	Items                  []Item
	Update                 chan struct{}
	Stop                   chan struct{}
}

func token() string        { return rand.Text() }
func load(dir string) *App { return loadAt(dir, filepath.Join(dir, "Files")) }
func loadAt(dir, data string) *App {
	a := &App{Dir: dir, Admin: token(), Update: make(chan struct{}), Stop: make(chan struct{}, 1)}
	raw, err := os.ReadFile(filepath.Join(dir, "history.json"))
	if err == nil {
		if err = json.Unmarshal(raw, &a.Items); err != nil {
			log.Fatal(err)
		}
	} else if !os.IsNotExist(err) {
		log.Fatal(err)
	}
	a.Data = data
	if err := a.prepare(); err != nil {
		log.Fatal(err)
	}
	setting, _ := os.ReadFile(filepath.Join(dir, "retention"))
	a.Days, _ = strconv.Atoi(string(setting))
	for j, i := range a.Items {
		if path, e := a.resolve(i); e == nil {
			a.Items[j].Image = rasterType(path)
		}
	}

	adminPath := filepath.Join(dir, "desktop")
	if key, e := os.ReadFile(adminPath); e == nil && len(key) > 20 {
		a.Admin = string(key)
	} else if err := a.save("desktop", []byte(a.Admin)); err != nil {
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
	allowed := pc || (peer.IsPrivate() && strings.EqualFold(r.Host, stable()))
	a.Lock()
	for _, v := range a.Hosts {
		if r.Host == v && peer.IsPrivate() {
			allowed = true
		}
	}
	a.Unlock()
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
	if p == "/inbox" && r.Method == "POST" && !pc && r.Header.Get("Origin") == "" {
		a.Lock()
		ok := a.Phone != "" && r.URL.Query().Get("key") == shareKey(a.Phone)
		a.Unlock()
		if !ok {
			deny()
			return
		}
		a.inbox(w, r)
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
			if string(b) != key && !(len(b) == 0 && r.Header.Get("Origin") == "http://"+local) {
				deny()
				return
			}
		} else if a.Move != "" && string(b) == a.Move && time.Now().Before(a.MoveUntil) && strings.EqualFold(r.Host, stable()) {
			key = a.Phone
			a.Move = ""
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
			a.Move = ""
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
	if p == "/setup" && r.Method == "POST" {
		defer a.Unlock()
		info := map[string]string{"home": "http://" + stable() + "/"}
		if !pc && !strings.EqualFold(r.Host, stable()) {
			a.Move = token()
			a.MoveUntil = time.Now().Add(3 * time.Minute)
			info["move"] = info["home"] + "#" + a.Move
		}
		if a.Phone != "" {
			info["url"] = info["home"] + "inbox?key=" + shareKey(a.Phone)
			if !pc {
				info["current"] = "http://" + r.Host + "/inbox?key=" + shareKey(a.Phone)
			}
		}
		json.NewEncoder(w).Encode(info)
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
		hosts := append([]string{stable()}, a.Hosts...)
		a.Unlock()
		codes := map[string][]byte{}
		for _, v := range hosts {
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
	case "POST /open", "POST /folder", "POST /storage", "POST /retention", "POST /recycle", "POST /move":
		if !pc || r.Header.Get("Origin") != "http://"+local {
			deny()
			return
		}
		a.desktop(w, r, items)
	case "GET /list":
		h.Set("X-AirBox-UI", uiVersion)
		last := "-"
		if len(items) > 0 {
			last = items[len(items)-1].ID + "-" + strconv.Itoa(len(items))
		}
		if v := r.URL.Query().Get("last"); v == last || (len(items) > 0 && v == items[len(items)-1].ID) {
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
		if pc {
			a.Lock()
			if time.Now().Before(a.shareUntil) {
				h.Set("X-AirBox-Share-Error", url.PathEscape(a.shareIssue))
			}
			a.Unlock()
		}
		h.Set("X-AirBox-Count", strconv.Itoa(len(items)))
		if len(items) > 100 {
			items = items[len(items)-100:]
		}
		json.NewEncoder(w).Encode(items)
	case "GET /file", "GET /preview":
		for _, i := range items {
			if i.ID == r.URL.Query().Get("id") && i.Name != "" {
				path, err := a.resolve(i)
				if err != nil {
					http.NotFound(w, r)
					return
				}
				if p == "/preview" {
					preview(w, r, path)
					return
				}
				h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": i.Name}))
				h.Set("Content-Type", "application/octet-stream")
				http.ServeFile(w, r, path)
				return
			}
		}
		http.NotFound(w, r)
	case "POST /send":
		a.receive(w, r.Body, r.URL.Query().Get("name"), r.URL.Query().Has("name"), pc)
	default:
		http.NotFound(w, r)
	}
}
func (a *App) receive(w http.ResponseWriter, body io.Reader, name string, file, pc bool) {
	i := Item{ID: token(), From: "iPhone", Time: time.Now().UnixMilli()}
	if pc {
		i.From = "Windows"
	}
	path := ""
	if file {
		if name == "" || len(name) > 800 || strings.ContainsAny(name, "\r\n") {
			http.Error(w, "文件名无效", 400)
			return
		}
		i.Name = cleanName(name)
		if err := storeFile(a.Data, &i, body, false); err != nil {
			http.Error(w, "无法保存附件，请检查存储目录、空间和连接", 500)
			return
		}
		path = filepath.Join(a.Data, i.Stored)
	} else {
		b, e := io.ReadAll(io.LimitReader(body, 65537))
		if e != nil {
			http.Error(w, "读取中断，请重新分享", 400)
			return
		}
		if len(b) == 0 {
			http.Error(w, "没有收到内容，请重新选择“输入快捷指令的信息”变量", 400)
			return
		}
		if len(b) > 65536 {
			http.Error(w, "文字限 64 KB", 400)
			return
		}
		i.Text = string(b)
	}
	if file {
		i.Image = rasterType(path)
	}
	if a.add(i) != nil {
		if i.Name != "" {
			os.Remove(path)
		}
		http.Error(w, "无法保存记录", 500)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	io.WriteString(w, "已发送到 AirBox")
}
func stable() string {
	name, _ := os.Hostname()
	return strings.ToLower(strings.Split(name, ".")[0]) + ".local" + port
}
func shareKey(phone string) string {
	sum := sha256.Sum256([]byte("AirBox/upload/v1/" + phone))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Record only fixed server messages in memory, never request bodies, filenames or keys.
type shareResponse struct {
	http.ResponseWriter
	failed bool
	issue  string
}

func (w *shareResponse) WriteHeader(code int) {
	w.failed = code >= 400
	w.ResponseWriter.WriteHeader(code)
}
func (w *shareResponse) Write(b []byte) (int, error) {
	if w.failed {
		w.issue = strings.TrimSpace(string(b))
	}
	return w.ResponseWriter.Write(b)
}
func (a *App) inbox(out http.ResponseWriter, r *http.Request) {
	w := &shareResponse{ResponseWriter: out}
	defer func() {
		a.Lock()
		defer a.Unlock()
		if a.shareIssue != w.issue || w.issue != "" {
			a.shareIssue = w.issue
			a.shareUntil = time.Now().Add(2 * time.Minute)
			close(a.Update)
			a.Update = make(chan struct{})
		}
	}()
	typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if typ == "multipart/form-data" {
		mr, err := r.MultipartReader()
		if err == nil {
			for {
				part, e := mr.NextPart()
				if e != nil {
					if e != io.EOF {
						http.Error(w, "表单读取中断，请检查文件是否已加载", 400)
						return
					}
					break
				}
				if !strings.EqualFold(strings.TrimSpace(part.FormName()), "item") && part.FileName() == "" {
					continue
				}
				name := part.FileName()
				a.receive(w, part, name, name != "", false)
				return
			}
		}
		if err != nil {
			http.Error(w, "表单格式错误，请清空自定义头部并选择表单", 400)
			return
		}
		http.Error(w, "未找到 item 字段，请检查快捷指令的表单键和变量", 400)
		return
	}
	if typ == "application/x-www-form-urlencoded" {
		r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
		if r.ParseForm() != nil {
			http.Error(w, "表单错误", 400)
			return
		}
		for k := range r.PostForm {
			if strings.EqualFold(strings.TrimSpace(k), "item") {
				a.receive(w, strings.NewReader(r.PostForm.Get(k)), "", false, false)
				return
			}
		}
		http.Error(w, "未找到 item 字段，请检查快捷指令的表单键和变量", 400)
		return
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Disposition"))
		name = params["filename"]
	}
	body := bufio.NewReader(r.Body)
	head, err := body.Peek(512)
	if err != nil && err != io.EOF {
		http.Error(w, "读取文件中断", 400)
		return
	}
	if len(head) == 0 {
		http.Error(w, "没有收到文件，请在请求体的文件位置选择原始快捷指令输入", 400)
		return
	}
	if typ == "" || typ == "application/octet-stream" {
		guessed, _, _ := mime.ParseMediaType(http.DetectContentType(head))
		if len(head) >= 12 && string(head[4:8]) == "ftyp" {
			switch string(head[8:12]) {
			case "heic", "heix", "hevc", "hevx", "mif1":
				guessed = "image/heic"
			case "avif", "avis":
				guessed = "image/avif"
			case "qt  ":
				guessed = "video/quicktime"
			}
		}
		if typ == "" || !strings.HasPrefix(guessed, "text/") {
			typ = guessed
		}
	}
	if name == "" && (!strings.HasPrefix(typ, "text/") || r.URL.Query().Get("raw") == "1") {
		suffix := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/heic": ".heic", "image/heif": ".heif", "video/quicktime": ".mov", "video/mp4": ".mp4", "text/plain": ".txt", "application/octet-stream": ".bin"}[typ]
		if suffix == "" {
			ext, _ := mime.ExtensionsByType(typ)
			if len(ext) > 0 {
				suffix = ext[0]
			} else {
				suffix = ".bin"
			}
		}
		name = "AirBox-" + time.Now().Format("20060102-150405.000") + suffix
	}
	a.receive(w, body, name, name != "", false)
}

// Windows can start the app before Wi-Fi has acquired an address.
func (a *App) listenLAN(s *http.Server) {
	active := map[string]net.Listener{}
	for {
		ips, err := net.InterfaceAddrs()
		if err == nil {
			wanted := map[string]bool{}
			for _, addr := range ips {
				ip, _, _ := net.ParseCIDR(addr.String())
				if ip.To4() == nil || !ip.IsPrivate() {
					continue
				}
				host := ip.String() + port
				wanted[host] = true
				if active[host] == nil {
					if l, e := net.Listen("tcp4", host); e == nil {
						active[host] = l
						go s.Serve(l)
					}
				}
			}
			var hosts []string
			for host, l := range active {
				if !wanted[host] {
					l.Close()
					delete(active, host)
				} else {
					hosts = append(hosts, host)
				}
			}
			a.Lock()
			a.Hosts = hosts
			a.Unlock()
		}
		time.Sleep(10 * time.Second)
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
	quiet := len(os.Args) > 1 && os.Args[1] == "--background"
	ln, e := net.Listen("tcp4", local)
	if e != nil {
		if quiet {
			return
		}
		exec.Command("rundll32", "url.dll,FileProtocolHandler", "http://"+local+"/").Start()
		return
	}
	a := loadAt(dir, dataFolder(dir))
	go a.cleanExpired()
	s := &http.Server{Handler: a, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	go s.Serve(ln)
	go a.listenLAN(s)
	u := "http://" + local + "/#" + url.PathEscape(a.Admin)
	if len(os.Args) > 1 && os.Args[1] == "--test" {
		fmt.Println(u)
	} else if !quiet {
		exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	}
	<-a.Stop
	time.Sleep(250 * time.Millisecond)
}
