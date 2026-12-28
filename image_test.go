package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestImagePreview(t *testing.T) {
	dir := t.TempDir()
	a := load(dir)
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=")
	a.receive(httptest.NewRecorder(), strings.NewReader(string(png)), "unknown.bin", true, true)
	a.receive(httptest.NewRecorder(), strings.NewReader("<svg onload='alert(1)'/>"), "fake.jpg", true, true)
	a = load(dir)
	if a.Items[0].Image != "image/png" || a.Items[1].Image != "" {
		t.Fatal("sniffing")
	}
	get := func(route string, index int, auth bool, status int) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "http://"+local+route+"?id="+a.Items[index].ID, nil)
		r.RemoteAddr = "127.0.0.1:1200"
		if auth {
			r.AddCookie(&http.Cookie{Name: "ab", Value: a.Admin})
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s got %d", route, w.Code)
		}
		return w
	}
	get("/preview", 0, false, 403)
	get("/preview", 1, true, 415)
	w := get("/preview", 0, true, 200)
	if w.Header().Get("Content-Type") != "image/png" || w.Body.String() != string(png) {
		t.Fatal("preview")
	}
	w = get("/file", 0, true, 200)
	if !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") || w.Body.String() != string(png) {
		t.Fatal("original")
	}
}
