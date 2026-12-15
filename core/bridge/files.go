// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/alptekinsunnetci/macSFTPClient/core/humanize"
	"github.com/alptekinsunnetci/macSFTPClient/core/remote"
)

// fsError maps a file system error: a lost connection, a missing or an
// existing item get their own codes; prefix (translated) goes before the
// error text.
func fsError(prefix string, err error, rfs remote.FS) error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	code := ErrCodeGeneric
	switch {
	case rfs != nil && remote.IsClosed(rfs):
		code = ErrCodeNotConnected
	case errors.Is(err, os.ErrNotExist):
		code = ErrCodeNotFound
	case errors.Is(err, os.ErrExist):
		code = ErrCodeExists
	}
	msg := err.Error()
	if prefix != "" {
		msg = prefix + ": " + msg
	}
	return newError(code, msg)
}

func errExists(name string) *Error {
	return newError(ErrCodeExists, Tf("\"%s\" adında bir öğe zaten var.", name))
}

// sortEntries puts folders first, then sorts by name without regard to case.
func sortEntries(es []Entry) {
	sort.SliceStable(es, func(i, j int) bool {
		a, b := es[i], es[j]
		if a.IsDir != b.IsDir {
			return a.IsDir
		}
		la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if la != lb {
			return la < lb
		}
		return a.Name < b.Name
	})
}

// listing completes a listing: order, parent and the footer text.
func listing(dir, parent string, es []Entry) Listing {
	sortEntries(es)
	dirs, files, size := 0, 0, int64(0)
	for _, e := range es {
		if e.IsDir {
			dirs++
		} else {
			files++
			size += e.Size
		}
	}
	return Listing{
		Path:    dir,
		Parent:  parent,
		Entries: es,
		Summary: Tf("%d klasör, %d dosya (%s)", dirs, files, humanize.Size(size)),
	}
}

func entryOf(name, full string, fi os.FileInfo, showPerms bool) Entry {
	e := Entry{
		Name:    name,
		Path:    full,
		IsDir:   fi.IsDir(),
		IsLink:  fi.Mode()&os.ModeSymlink != 0,
		Hidden:  strings.HasPrefix(name, "."),
		Size:    fi.Size(),
		ModTime: unixTime(fi),
		Mode:    uint32(fi.Mode().Perm()),
	}
	if showPerms {
		e.Perms = fi.Mode().String()
	}
	return e
}

func unixTime(fi os.FileInfo) int64 {
	t := fi.ModTime()
	if t.IsZero() || t.Unix() <= 0 {
		return 0
	}
	return t.Unix()
}

func finishEntry(e *Entry, fi os.FileInfo) {
	if e.IsDir {
		e.Size = 0
	} else {
		e.SizeText = humanize.Size(e.Size)
	}
	e.TimeText = humanize.Time(fi.ModTime())
}

// ---------------------------------------------------------------- remote

func (c *Core) remoteFS(sessionID string) (*session, remote.FS, error) {
	s, err := c.session(sessionID)
	if err != nil {
		return nil, nil, err
	}
	rfs, err := s.requireFS()
	if err != nil {
		return s, nil, err
	}
	return s, rfs, nil
}

// remotePath makes p absolute: "" is the login folder, relative paths are
// below it.
func (s *session) remotePath(p string) string {
	s.mu.Lock()
	home := s.home
	s.mu.Unlock()
	if home == "" {
		home = "/"
	}
	p = strings.TrimSpace(p)
	if p == "" || p == "." || p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		p = path.Join(home, p[2:])
	}
	if !strings.HasPrefix(p, "/") {
		p = path.Join(home, p)
	}
	return path.Clean(p)
}

func (c *Core) remoteList(p PathParams) (any, error) {
	s, rfs, err := c.remoteFS(p.SessionID)
	if err != nil {
		return nil, err
	}
	dir := s.remotePath(p.Path)
	if real, err := rfs.RealPath(dir); err == nil && real != "" {
		dir = path.Clean(real)
	}
	infos, err := rfs.ReadDir(dir)
	if err != nil {
		s.logf(T("Uzak klasör açılamadı: %s: %v"), dir, err)
		return nil, fsError(T("Uzak klasör açılamadı"), err, rfs)
	}
	showPerms := rfs.Caps().Perms
	es := make([]Entry, 0, len(infos))
	for _, fi := range infos {
		name := fi.Name()
		if name == "." || name == ".." || name == "" {
			continue
		}
		full := path.Join(dir, name)
		e := entryOf(name, full, fi, showPerms)
		if e.IsLink {
			// Show where a link leads; a broken link stays a file.
			if st, err := rfs.Stat(full); err == nil {
				e.IsDir = st.IsDir()
				if !e.IsDir {
					e.Size = st.Size()
				}
			}
		}
		finishEntry(&e, fi)
		es = append(es, e)
	}
	parent := ""
	if dir != "/" {
		parent = path.Dir(dir)
	}
	return listing(dir, parent, es), nil
}

func (c *Core) remoteMkdir(p PathParams) (any, error) {
	s, rfs, err := c.remoteFS(p.SessionID)
	if err != nil {
		return nil, err
	}
	target := s.remotePath(p.Path)
	if _, err := rfs.Lstat(target); err == nil {
		return nil, errExists(path.Base(target))
	}
	if err := rfs.Mkdir(target); err != nil {
		s.logf("%s: %v", T("Klasör oluşturma başarısız"), err)
		return nil, fsError(T("Klasör oluşturma başarısız"), err, rfs)
	}
	s.logf(T("Uzak klasör oluşturuldu: %s"), target)
	return nil, nil
}

func (c *Core) remoteRename(p RenameParams) (any, error) {
	s, rfs, err := c.remoteFS(p.SessionID)
	if err != nil {
		return nil, err
	}
	from, to := s.remotePath(p.From), s.remotePath(p.To)
	if from == to {
		return nil, nil
	}
	// A change of case only is allowed on servers that ignore case.
	if _, err := rfs.Lstat(to); err == nil && !strings.EqualFold(from, to) {
		return nil, errExists(path.Base(to))
	}
	if err := rfs.Rename(from, to); err != nil {
		s.logf("%s: %v", T("Yeniden adlandırma başarısız"), err)
		return nil, fsError(T("Yeniden adlandırma başarısız"), err, rfs)
	}
	s.logf(T("Yeniden adlandırıldı: %s → %s"), from, to)
	return nil, nil
}

func (c *Core) remoteDelete(p PathsParams) (any, error) {
	s, rfs, err := c.remoteFS(p.SessionID)
	if err != nil {
		return nil, err
	}
	var errs []string
	var last error
	for _, raw := range p.Paths {
		target := s.remotePath(raw)
		if target == "/" {
			continue
		}
		st, err := rfs.Lstat(target)
		if err == nil {
			if st.IsDir() {
				err = remote.RemoveAll(rfs, target)
			} else {
				err = rfs.Remove(target)
			}
		}
		if err != nil {
			last = err
			errs = append(errs, fmt.Sprintf("%s: %v", target, err))
			continue
		}
		s.logf(T("Silindi: %s"), target)
	}
	if len(errs) > 0 {
		msg := strings.Join(errs, "\n")
		s.logf("%s: %s", T("Silme başarısız"), msg)
		e := toError(fsError("", last, rfs))
		e.Message = T("Silme başarısız") + ":\n" + msg
		return nil, e
	}
	return nil, nil
}

func (c *Core) remoteChmod(p ChmodParams) (any, error) {
	s, rfs, err := c.remoteFS(p.SessionID)
	if err != nil {
		return nil, err
	}
	if !rfs.Caps().Chmod {
		return nil, newError(ErrCodeInvalid, remote.ErrUnsupported.Error())
	}
	if p.Mode > 0o7777 {
		return nil, newError(ErrCodeInvalid, T("İzin değeri 0000 ile 7777 arasında sekizlik bir sayı olmalı."))
	}
	target := s.remotePath(p.Path)
	mode := os.FileMode(p.Mode & 0o777)
	if p.Mode&0o4000 != 0 {
		mode |= os.ModeSetuid
	}
	if p.Mode&0o2000 != 0 {
		mode |= os.ModeSetgid
	}
	if p.Mode&0o1000 != 0 {
		mode |= os.ModeSticky
	}
	if err := rfs.Chmod(target, mode); err != nil {
		s.logf("%s: %s: %v", T("İzin değiştirme başarısız"), target, err)
		return nil, fsError(T("İzin değiştirme başarısız"), err, rfs)
	}
	s.logf(T("İzinler %04o yapıldı: %s"), p.Mode, target)
	return nil, nil
}

// ---------------------------------------------------------------- local

func localPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" || p == "~" {
		return os.UserHomeDir()
	}
	if strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, p[2:])
	}
	return filepath.Abs(p)
}

func (c *Core) localList(p PathParams) (any, error) {
	dir, err := localPath(p.Path)
	if err != nil {
		return nil, fsError(T("Klasör açılamadı"), err, nil)
	}
	st, err := os.Stat(dir)
	if err != nil {
		return nil, fsError(T("Klasör açılamadı"), err, nil)
	}
	if !st.IsDir() {
		return nil, newError(ErrCodeInvalid, Tf("%s bir klasör değil", dir))
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, fsError(T("Klasör açılamadı"), err, nil)
	}
	es := make([]Entry, 0, len(ents))
	for _, d := range ents {
		fi, err := d.Info()
		if err != nil {
			continue // removed meanwhile
		}
		full := filepath.Join(dir, d.Name())
		e := entryOf(d.Name(), full, fi, true)
		if fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			e.IsLink = fi.Mode()&os.ModeSymlink != 0
			if t, err := os.Stat(full); err == nil {
				e.IsDir = t.IsDir()
				e.Size = t.Size()
			}
		}
		finishEntry(&e, fi)
		es = append(es, e)
	}
	parent := filepath.Dir(dir)
	if parent == dir {
		parent = ""
	}
	return listing(dir, parent, es), nil
}

func (c *Core) localMkdir(p PathParams) (any, error) {
	target, err := localPath(p.Path)
	if err != nil {
		return nil, fsError(T("Klasör oluşturulamadı"), err, nil)
	}
	if _, err := os.Lstat(target); err == nil {
		return nil, errExists(filepath.Base(target))
	}
	if err := os.Mkdir(target, 0o755); err != nil {
		return nil, fsError(T("Klasör oluşturulamadı"), err, nil)
	}
	return nil, nil
}

func (c *Core) localRename(p RenameParams) (any, error) {
	from, err := localPath(p.From)
	if err != nil {
		return nil, fsError(T("Yeniden adlandırılamadı"), err, nil)
	}
	to, err := localPath(p.To)
	if err != nil {
		return nil, fsError(T("Yeniden adlandırılamadı"), err, nil)
	}
	if from == to {
		return nil, nil
	}
	fromInfo, err := os.Lstat(from)
	if err != nil {
		return nil, fsError(T("Yeniden adlandırılamadı"), err, nil)
	}
	// On a volume that ignores case, "a.txt" → "A.txt" finds the file
	// itself at the target: that is a rename, not a conflict.
	if toInfo, err := os.Lstat(to); err == nil && !os.SameFile(fromInfo, toInfo) {
		return nil, errExists(filepath.Base(to))
	}
	if err := os.Rename(from, to); err != nil {
		return nil, fsError(T("Yeniden adlandırılamadı"), err, nil)
	}
	return nil, nil
}

func (c *Core) localHome(noParams) (any, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return PathResult{Path: home}, nil
}
