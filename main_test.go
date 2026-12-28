package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExchange(t *testing.T) {
	dir := t.TempDir()
	a := load(dir)
	host := "192.168.0.1" + port
	a.Hosts = []string{host}
	call := func(pc bool, path, body, key string, status int) *httptest.ResponseRecorder {
		method := "POST"
		if body == "GET" {
			method = "GET"
			body = ""
		}
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		r.RemoteAddr = "192.168.0.2:1234"
		if pc {
			r.Host = local
			r.RemoteAddr = "127.0.0.1:1234"
		}
		r.Header.Set("X-Airbox", "1")
		r.AddCookie(&http.Cookie{Name: "ab", Value: key})
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s got %d want %d", path, w.Code, status)
		}
		return w
	}
	call(false, "/list", "GET", "", 403)
	call(true, "/pair", a.Admin, "", 200)
	call(true, "/qr", "", a.Admin, 200)
	pin := a.Pin
	phone := call(false, "/pair", pin, "", 200).Result().Cookies()[0].Value
	call(false, "/pair", pin, "", 403)
	call(false, "/stop", "", phone, 403)
	call(false, "/send", "你好", phone, 200)
	call(true, "/send", "https://example.com", a.Admin, 200)
	blob := strings.Repeat("abc\x00", 1024*1024)
	call(false, "/send?name=photo.jpg", blob, phone, 200)
	path := "/file?id=" + a.Items[2].ID
	call(false, path, "GET", "", 403)
	if call(true, path, "GET", a.Admin, 200).Body.String() != blob {
		t.Fatal("file mismatch")
	}
	call(true, "/send?name=test.txt", "data", a.Admin, 200)
	a = load(dir)
	a.Hosts = []string{host}
	var items []Item
	json.Unmarshal(call(false, "/list", "GET", phone, 200).Body.Bytes(), &items)
	if len(items) != 4 || items[0].Text != "你好" || items[1].Text != "https://example.com" {
		t.Fatal("history")
	}
	if call(false, "/file?id="+items[3].ID, "GET", phone, 200).Body.String() != "data" {
		t.Fatal("download")
	}
	a.Pin = token()
	a.Until = time.Now().Add(-time.Minute)
	call(false, "/pair", a.Pin, "", 403)
}
