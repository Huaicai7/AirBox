package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResumeAndShortcut(t *testing.T) {
	dir := t.TempDir()
	a := load(dir)
	admin := a.Admin
	phone := token()
	if err := a.save("device", []byte(phone)); err != nil {
		t.Fatal(err)
	}
	a = load(dir)
	if a.Admin != admin || a.Phone != phone {
		t.Fatal("lost login")
	}
	host := "192.168.0.1" + port
	a.Hosts = []string{host}
	post := func(host, path, typ, data, cookie string, want int) string {
		r := httptest.NewRequest("POST", "http://"+host+path, strings.NewReader(data))
		r.RemoteAddr = "192.168.0.10:4321"
		r.Header.Set("Content-Type", typ)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "ab", Value: cookie})
		}
		if !strings.HasPrefix(path, "/inbox") {
			r.Header.Set("X-Airbox", "1")
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("wanted %d got %d", want, w.Code)
		}
		return w.Body.String()
	}
	post(host, "/setup", "", "", "", 403)
	var setup map[string]string
	json.Unmarshal([]byte(post(host, "/setup", "", "", phone, 200)), &setup)
	if !strings.HasSuffix(setup["move"], "#"+a.Move) || a.Move == "" {
		t.Fatal("missing ticket")
	}
	ticket := a.Move
	post(stable(), "/pair", "", ticket, "", 200)
	post(stable(), "/pair", "", ticket, "", 403)
	if a.Phone != phone {
		t.Fatal("device was replaced")
	}
	path := "/inbox?key=" + shareKey(phone)
	post(stable(), "/inbox?key=invalid", "text/plain", "abc", "", 403)
	post(stable(), path, "application/x-www-form-urlencoded", "item=https%3A%2F%2Fexample.org", "", 200)
	if a.Items[0].Text != "https://example.org" {
		t.Fatal("link")
	}
	var b bytes.Buffer
	form := multipart.NewWriter(&b)
	f, _ := form.CreateFormFile("item", "图片.png")
	f.Write([]byte("image\x00bytes"))
	form.Close()
	post(host, path, form.FormDataContentType(), b.String(), "", 200)
	i := a.Items[1]
	raw, _ := os.ReadFile(filepath.Join(a.Data, i.Stored))
	if i.Name != "图片.png" || string(raw) != "image\x00bytes" {
		t.Fatal("multipart")
	}
	var text bytes.Buffer
	fields := multipart.NewWriter(&text)
	link := "https://m.bilibili.com/video/example?a=1&b=2"
	fields.WriteField("item", link)
	fields.Close()
	post(host, path, fields.FormDataContentType(), text.String(), "", 200)
	if a.Items[2].Text != link || a.Items[2].Name != "" {
		t.Fatal("URL should be text")
	}
	a.Phone = token()
	post(host, path, "text/plain", "old", "", 403)
}
