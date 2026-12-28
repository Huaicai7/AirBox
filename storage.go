package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf16"
)

// Only a leaf name is ever accepted from another device.
func cleanName(s string) string {
	s = filepath.Base(strings.ReplaceAll(s, "\\", "/"))
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) || strings.ContainsRune("<>:\"/\\|?*", r) {
			return '_'
		}
		return r
	}, s)
	s = strings.TrimRight(s, ". ")
	if s == "" {
		s = "file"
	}
	if !filepath.IsLocal(s) {
		s = "_" + s
	}
	if strings.EqualFold(s, "desktop.ini") || strings.EqualFold(s, "autorun.inf") {
		s = "_" + s
	}
	if len(utf16.Encode([]rune(s))) > 210 {
		ext := filepath.Ext(s)
		if len(ext) > 32 {
			ext = ""
		}
		s = string(utf16.Decode(utf16.Encode([]rune(s))[:175])) + ext
	}
	return s
}
func plain(dir string) error {
	st, e := os.Lstat(dir)
	if e != nil {
		return e
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("invalid storage directory")
	}
	return nil
}
func identity(path string) (string, error) {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("not a regular file")
	}
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	var info syscall.ByHandleFileInformation
	if e = syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &info); e != nil {
		return "", e
	}
	return fmt.Sprintf("%x-%x-%x-%x", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow, info.CreationTime.Nanoseconds()), nil
}
func (a *App) resolve(i Item) (string, error) {
	if i.Stored == "" || !filepath.IsLocal(i.Stored) || filepath.Base(i.Stored) != i.Stored || plain(a.Data) != nil {
		return "", os.ErrNotExist
	}
	p := filepath.Join(a.Data, i.Stored)
	id, e := identity(p)
	if e != nil || id != i.FileID {
		return "", os.ErrNotExist
	}
	return p, nil
}

// MoveFile fails if the destination already exists, including case-only collisions.
func publish(tmp, dir, name string) (string, error) {
	name = cleanName(name)
	ext := filepath.Ext(name)
	src, e := syscall.UTF16PtrFromString(tmp)
	if e != nil {
		return "", e
	}
	for n := 1; n < 100000; n++ {
		candidate := name
		if n > 1 {
			candidate = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), n, ext)
		}
		dst, e := syscall.UTF16PtrFromString(filepath.Join(dir, candidate))
		if e != nil {
			return "", e
		}
		e = syscall.MoveFile(src, dst)
		if e == nil {
			return candidate, nil
		}
		if !os.IsExist(e) {
			return "", e
		}
	}
	return "", os.ErrExist
}
func digest(path string) ([32]byte, error) {
	var sum [32]byte
	f, e := os.Open(path)
	if e != nil {
		return sum, e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e == nil {
		copy(sum[:], h.Sum(nil))
	}
	return sum, e
}
func storeFile(dir string, i *Item, body io.Reader, verify bool) error {
	if err := plain(dir); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".airbox-*.part")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	h := sha256.New()
	var w io.Writer = f
	if verify {
		w = io.MultiWriter(f, h)
	}
	n, e := io.Copy(w, body)
	if e == nil {
		e = f.Sync()
	}
	after := f.Close()
	if e != nil {
		return e
	}
	if after != nil {
		return after
	}
	if verify {
		sum, e := digest(tmp)
		if e != nil || n != i.Size || string(sum[:]) != string(h.Sum(nil)) {
			return fmt.Errorf("attachment verification failed")
		}
	}
	i.Size = n
	i.FileID, e = identity(tmp)
	if e != nil {
		return e
	}
	i.Stored, e = publish(tmp, dir, i.Name)
	return e
}
func (a *App) prepare() error {
	if err := os.MkdirAll(a.Data, 0700); err != nil {
		return err
	}
	if err := plain(a.Data); err != nil {
		return err
	}
	// Commit one verified mapping at a time. A retry never overwrites an existing file.
	for j := range a.Items {
		i := a.Items[j]
		if i.Name == "" || i.Stored != "" {
			continue
		}
		if i.ID == "" || !filepath.IsLocal(i.ID) || filepath.Base(i.ID) != i.ID {
			return fmt.Errorf("invalid legacy ID")
		}
		old := filepath.Join(a.Dir, i.ID+".bin")
		if _, err := os.Lstat(old); os.IsNotExist(err) {
			continue
		}
		if _, err := identity(old); err != nil {
			return err
		}
		f, e := os.Open(old)
		if e != nil {
			return e
		}
		e = storeFile(a.Data, &i, f, true)
		f.Close()
		if e != nil {
			return e
		}
		dest, e := a.resolve(i)
		if e != nil {
			return e
		}
		a.Items[j] = i
		b, e := json.Marshal(a.Items)
		if e == nil {
			e = a.save("history.json", b)
		}
		if e != nil {
			os.Remove(dest)
			return e
		}
		// Remove only this legacy copy and only after a final byte-for-byte digest check.
		original, err1 := digest(old)
		saved, err2 := digest(dest)
		if err1 == nil && err2 == nil && original == saved {
			os.Remove(old)
		}
	}
	return nil
}
func dataFolder(dir string) string {
	if len(os.Args) > 1 && os.Args[1] == "--test" {
		return filepath.Join(dir, "Files")
	}
	if path := os.Getenv("AIRBOX_DATA_DIR"); path != "" && filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	if _, err := os.Stat("D:\\"); err == nil {
		return "D:\\AirBoxData"
	}
	return filepath.Join(dir, "Files")
}
