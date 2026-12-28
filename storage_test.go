package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigration(t *testing.T) {
	dir := t.TempDir()
	data := t.TempDir()
	old := []Item{{ID: "msg", Text: "hello"}, {ID: "one", Name: "截图.png", Size: 3}, {ID: "two", Name: "截图.png", Size: 3}}
	b, _ := json.Marshal(old)
	os.WriteFile(filepath.Join(dir, "history.json"), b, 0600)
	os.WriteFile(filepath.Join(data, "截图.png"), []byte("owned"), 0600)
	for _, i := range old[1:] {
		os.WriteFile(filepath.Join(dir, i.ID+".bin"), []byte(i.ID), 0600)
	}
	for pass := 0; pass < 2; pass++ {
		a := loadAt(dir, data)
		if len(a.Items) != 3 || a.Items[0].Text != "hello" || a.Items[1].Stored != "截图 (2).png" || a.Items[2].Stored != "截图 (3).png" {
			t.Fatal("collision or history")
		}
		for _, i := range a.Items[1:] {
			p, e := a.resolve(i)
			if e != nil {
				t.Fatal(e)
			}
			got, e := os.ReadFile(p)
			if e != nil || string(got) != i.ID {
				t.Fatal("content")
			}
			if _, e = os.Stat(filepath.Join(dir, i.ID+".bin")); !os.IsNotExist(e) {
				t.Fatal("legacy copy")
			}
		}
	}
	orig, _ := os.ReadFile(filepath.Join(data, "截图.png"))
	if string(orig) != "owned" {
		t.Fatal("overwritten")
	}
}
func TestBadSizePreservesSource(t *testing.T) {
	a := &App{Dir: t.TempDir(), Data: t.TempDir(), Items: []Item{{ID: "old", Name: "old.txt", Size: 1}}}
	path := filepath.Join(a.Dir, "old.bin")
	os.WriteFile(path, []byte("data"), 0600)
	if a.prepare() == nil {
		t.Fatal("wrong size accepted")
	}
	b, _ := os.ReadFile(path)
	if string(b) != "data" {
		t.Fatal("lost original")
	}
}
func TestStoragePermissions(t *testing.T) {
	a := load(t.TempDir())
	a.Phone = token()
	a.Hosts = []string{"192.168.0.1" + port}
	a.receive(httptest.NewRecorder(), strings.NewReader("test"), "预算.xlsx", true, false)
	i := a.Items[0]
	if i.Stored != "预算.xlsx" {
		t.Fatal(i.Stored)
	}
	for _, route := range []string{"open", "folder", "move", "storage", "retention", "recycle"} {
		r := httptest.NewRequest("POST", "http://"+a.Hosts[0]+"/"+route+"?id="+i.ID, nil)
		r.RemoteAddr = "192.168.0.2:2212"
		r.Header.Set("Origin", "http://"+r.Host)
		r.Header.Set("X-Airbox", "1")
		r.AddCookie(&http.Cookie{Name: "ab", Value: a.Phone})
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal(route)
		}
	}
	if canOpen("a.exe") || canOpen("b.lnk") || canOpen("x.cmd") || !canOpen("你好.JPG") {
		t.Fatal("extensions")
	}
	p, _ := a.resolve(i)
	os.Rename(p, p+".moved")
	os.WriteFile(p, []byte("replacement"), 0600)
	if _, e := a.resolve(i); e == nil {
		t.Fatal("wrong file")
	}
	for _, s := range []string{"CON", "NUL.txt", "../a:stream", "C:\\abc\\test.jpg", "..", "desktop.ini"} {
		got := cleanName(s)
		if !filepath.IsLocal(got) || filepath.Base(got) != got || strings.Contains(got, ":") || got == "desktop.ini" {
			t.Fatal(got)
		}
	}
}
