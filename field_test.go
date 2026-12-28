package main

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileField(t *testing.T) {
	a := load(t.TempDir())
	for _, key := range []string{"item", "Item", "item ", "", "empty", "item"} {
		var b bytes.Buffer
		m := multipart.NewWriter(&b)
		if key == "empty" {
			m.WriteField("item", "")
		} else {
			f, _ := m.CreateFormFile(key, "图像.png")
			f.Write([]byte("sample"))
		}
		m.Close()
		r := httptest.NewRequest("POST", "http://localhost/inbox", &b)
		r.Header.Set("Content-Type", m.FormDataContentType())
		w := httptest.NewRecorder()
		a.inbox(w, r)
		if key == "empty" {
			if w.Code != 400 || a.shareIssue == "" {
				t.Fatal("empty input not reported")
			}
		} else if w.Code != 200 || a.shareIssue != "" {
			t.Fatal("file field", key, w.Code)
		}

	}
}
func TestRawShortcuts(t *testing.T) {
	a := load(t.TempDir())
	for _, tc := range []struct{ typ, data, query, suffix string }{
		{"", "\x89PNG\r\n\x1a\nabc", "", ".png"},
		{"application/octet-stream", "\xff\xd8\xffsample", "", ".jpg"},
		{"application/octet-stream", "\x00\x00\x00\x18ftypheic", "", ".heic"},
		{"application/pdf", "%PDF-1.4", "", ".pdf"},
		{"text/plain", "hello", "?raw=1", ".txt"},
		{"text/plain", "hello", "", ""},
	} {
		r := httptest.NewRequest("POST", "http://localhost/inbox"+tc.query, bytes.NewBufferString(tc.data))
		r.Header.Set("Content-Type", tc.typ)
		w := httptest.NewRecorder()
		a.inbox(w, r)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		i := a.Items[len(a.Items)-1]
		if tc.suffix == "" {
			if i.Text != tc.data {
				t.Fatal("text")
			}
			continue
		}
		if !strings.HasSuffix(i.Name, tc.suffix) {
			t.Fatal(i.Name)
		}
		data, e := os.ReadFile(filepath.Join(a.Dir, i.ID+".bin"))
		if e != nil || string(data) != tc.data {
			t.Fatal("data mismatch")
		}
	}
}
