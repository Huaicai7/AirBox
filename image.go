package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Only raster formats are allowed inline. Never trust a filename or client MIME type.
func rasterType(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	var head [512]byte
	n, _ := io.ReadFull(f, head[:])
	typ := http.DetectContentType(head[:n])
	switch typ {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp":
		return typ
	}
	if n >= 16 && string(head[4:8]) == "ftyp" {
		switch string(head[8:12]) {
		case "avif", "avis":
			return "image/avif"
		case "heic", "heix", "hevc", "hevx", "mif1":
			return "image/heic"
		}
	}
	return ""
}

var codecSlot = make(chan struct{}, 1)

// Use the Windows imaging codecs only if the browser cannot open HEIF.
// No uploaded content or user-provided filename is interpolated into the script.
const decodeHEIF = `$ErrorActionPreference='Stop'
Add-Type -AssemblyName PresentationCore
$stream=[IO.File]::OpenRead($env:AIRBOX_IMAGE)
try {
 $decoder=[System.Windows.Media.Imaging.BitmapDecoder]::Create($stream,0,2)
 $frame=$decoder.Frames[0]
 if ([long]$frame.PixelWidth*$frame.PixelHeight -gt 65000000) { throw 'Image too large' }
 $encoder=New-Object System.Windows.Media.Imaging.JpegBitmapEncoder
 $encoder.QualityLevel=94
 $encoder.Frames.Add([System.Windows.Media.Imaging.BitmapFrame]::Create($frame))
 $buffer=New-Object System.IO.MemoryStream
 $encoder.Save($buffer)
 $buffer.WriteTo([Console]::OpenStandardOutput())
} finally { $stream.Dispose() }`

func preview(w http.ResponseWriter, r *http.Request, path string) {
	typ := rasterType(path)
	if typ == "" {
		http.Error(w, "不支持预览", 415)
		return
	}
	h := w.Header()
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Content-Disposition", "inline")
	if typ == "image/heic" && r.URL.Query().Get("jpeg") == "1" {
		select {
		case codecSlot <- struct{}{}:
			defer func() { <-codecSlot }()
		case <-r.Context().Done():
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Getenv("SystemRoot")+`\System32\WindowsPowerShell\v1.0\powershell.exe`, "-NoProfile", "-NonInteractive", "-STA", "-Command", decodeHEIF)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		cmd.Env = append(os.Environ(), "AIRBOX_IMAGE="+path)
		b, err := cmd.Output()
		if err != nil || http.DetectContentType(b) != "image/jpeg" {
			http.Error(w, "系统无法解码图片", 415)
			return
		}
		h.Set("Content-Type", "image/jpeg")
		w.Write(b)
		return
	}
	h.Set("Content-Type", typ)
	http.ServeFile(w, r, path)
}

func enrichImages(dir string, items []Item) {
	for j := range items {
		i := &items[j]
		if i.Name != "" && !strings.ContainsAny(i.ID, "/\\:") {
			i.Image = rasterType(dir + string(os.PathSeparator) + i.ID + ".bin")
		}
	}
}
