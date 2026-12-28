package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func canOpen(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".bmp", ".webp", ".avif", ".heic", ".heif", ".tif", ".tiff", ".pdf", ".txt", ".md", ".csv", ".docx", ".xlsx", ".pptx", ".doc", ".xls", ".ppt", ".mp4", ".mov", ".mkv", ".avi", ".m4v", ".mp3", ".flac", ".wav", ".m4a", ".ogg", ".zip", ".7z", ".rar", ".epub", ".webm", ".json", ".log":
		return true
	}
	return false
}
func openFile(path string) error {
	if !canOpen(path) {
		return errors.New("此格式请在文件夹中查看")
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	p, _ := syscall.UTF16PtrFromString(path)
	result, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(p)), 0, 0, 1)
	if result <= 32 {
		return errors.New("没有可用的默认应用，请打开所在文件夹")
	}
	return nil
}
func reveal(path string, selectFile bool) error {
	args := []string{path}
	if selectFile {
		args = []string{"/select,", path}
	}
	c := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), args...)
	if c.Start() != nil {
		return errors.New("无法打开资源管理器")
	}
	go c.Wait()
	return nil
}
func (a *App) desktop(w http.ResponseWriter, r *http.Request, items []Item) {
	q := r.URL.Query()
	if r.URL.Path == "/storage" {
		var size int64
		var files []Item
		for n := len(items) - 1; n >= 0; n-- {
			i := items[n]
			if i.Name == "" {
				continue
			}
			p, e := a.resolve(i)
			if e != nil {
				continue
			}
			st, e := os.Stat(p)
			if e != nil {
				continue
			}
			i.Size = st.Size()
			size += i.Size
			files = append(files, i)
		}
		a.Lock()
		days := a.Days
		a.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"dir": a.Data, "files": files, "size": size, "days": days})
		return
	}
	if r.URL.Path == "/retention" {
		d, e := strconv.Atoi(q.Get("days"))
		if e != nil || (d != 0 && d != 7 && d != 30) {
			http.Error(w, "仅支持永久、7 天或 30 天", 400)
			return
		}
		a.Lock()
		e = a.save("retention", []byte(strconv.Itoa(d)))
		if e == nil {
			a.Days = d
		}
		a.Unlock()
		if e != nil {
			http.Error(w, "无法保存设置", 500)
		}
		return
	}
	if r.URL.Path == "/folder" && q.Get("id") == "" {
		if e := reveal(a.Data, false); e != nil {
			http.Error(w, e.Error(), 500)
		}
		return
	}
	for _, i := range items {
		if i.ID != q.Get("id") || i.Name == "" {
			continue
		}
		path, e := a.resolve(i)
		if e != nil {
			break
		}
		switch r.URL.Path {
		case "/open":
			e = openFile(path)
		case "/folder":
			e = reveal(path, true)
		case "/recycle":
			e = a.takeOut(i, false)
		case "/move":
			e = a.takeOut(i, true)
		}
		if e != nil {
			http.Error(w, e.Error(), 409)
		}
		return
	}
	http.Error(w, "文件已移走、删除或被替换", 404)
}

// Use a native destination picker. File paths are data, never PowerShell source.
func desktopPS(script string, path string) (string, error) {
	c := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-STA", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop';[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false);"+script)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	c.Env = append(os.Environ(), "AIRBOX_TARGET="+path)
	b, e := c.Output()
	return strings.TrimSpace(string(b)), e
}
func (a *App) takeOut(i Item, move bool) error {
	a.Manage.Lock()
	defer a.Manage.Unlock()
	path, e := a.resolve(i)
	if e != nil {
		return errors.New("文件已不在收件箱")
	}
	if move {
		dir, err := desktopPS("Add-Type -AssemblyName System.Windows.Forms;$d=New-Object Windows.Forms.FolderBrowserDialog;$d.Description='AirBox';if($d.ShowDialog() -eq 'OK'){$d.SelectedPath}", path)
		if err != nil {
			return errors.New("无法打开目录选择器")
		}
		if dir == "" {
			return errors.New("已取消移动")
		}
		if strings.EqualFold(filepath.Clean(dir), filepath.Clean(a.Data)) {
			return errors.New("请选择其他文件夹")
		}
		f, err := os.Open(path)
		if err != nil {
			return errors.New("无法读取文件")
		}
		copyItem := i
		copyItem.Name = i.Stored
		if st, e := f.Stat(); e == nil {
			copyItem.Size = st.Size()
		}
		err = storeFile(dir, &copyItem, f, true)
		f.Close()
		if err != nil {
			return errors.New("未能移动，原文件已保留")
		}
		sum1, e1 := digest(path)
		sum2, e2 := digest(filepath.Join(dir, copyItem.Stored))
		if _, err = a.resolve(i); err != nil || e1 != nil || e2 != nil || sum1 != sum2 || os.Remove(path) != nil {
			return errors.New("已复制，原文件未删除，请检查目标目录")
		}
	} else {
		_, e = desktopPS("Add-Type -AssemblyName Microsoft.VisualBasic;[Microsoft.VisualBasic.FileIO.FileSystem]::DeleteFile($env:AIRBOX_TARGET,'OnlyErrorDialogs','SendToRecycleBin')", path)
		if e != nil {
			return errors.New("无法移入回收站，文件可能正被占用")
		}
	}
	a.Lock()
	defer a.Unlock()
	changes := make([]Item, 0, len(a.Items))
	for _, v := range a.Items {
		if v.ID != i.ID {
			changes = append(changes, v)
		}
	}
	data, e := json.Marshal(changes)
	if e != nil || a.save("history.json", data) != nil {
		return errors.New("文件已移出，记录未能更新")
	}
	a.Items = changes
	close(a.Update)
	a.Update = make(chan struct{})
	return nil
}
func (a *App) cleanExpired() {
	for {
		a.Lock()
		days := a.Days
		items := a.Items
		a.Unlock()
		if days == 7 || days == 30 {
			cutoff := time.Now().AddDate(0, 0, -days)
			for _, i := range items {
				if i.Name == "" || i.Time >= cutoff.UnixMilli() {
					continue
				}
				a.Lock()
				active := a.Days == days
				a.Unlock()
				if !active {
					break
				}
				if p, e := a.resolve(i); e == nil {
					if st, e := os.Stat(p); e == nil && st.ModTime().Before(cutoff) {
						a.takeOut(i, false)
					}
				}
			}
		}
		time.Sleep(time.Hour)
	}
}
