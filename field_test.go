package main

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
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
