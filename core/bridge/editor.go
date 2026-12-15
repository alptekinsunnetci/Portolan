// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/alptekinsunnetci/macSFTPClient/core/humanize"
	"github.com/alptekinsunnetci/macSFTPClient/core/i18n"
	"github.com/alptekinsunnetci/macSFTPClient/core/remote"
	"github.com/alptekinsunnetci/macSFTPClient/core/textenc"
)

// maxEditSize is the largest file the editor opens.
const maxEditSize = 10 << 20

// encUTF8BOM is the encoding ID for UTF-8 with a byte order mark: the
// editor offers it as an encoding of its own, so saving can keep (or add)
// the mark.
const encUTF8BOM = "utf-8-bom"

// editorDoc is a remote text file open in the editor. The file is read
// into memory, decoded with textenc (keeping its encoding, byte order mark
// and line endings) and written back in place, so its permissions stay as
// they were.
type editorDoc struct {
	mu        sync.Mutex // one save or reload at a time
	id        string
	sessionID string
	path      string
	doc       textenc.Document // encoding, BOM and line ending
	// size and mtime of the remote file when last read or written, to notice
	// changes made by someone else in the meantime.
	size  int64
	mtime time.Time
}

// errTooBig stops a download that grew past maxEditSize.
var errTooBig = i18n.E("dosya düzenlemek için çok büyük")

type cappedBuffer struct{ bytes.Buffer }

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > maxEditSize {
		return 0, errTooBig
	}
	return b.Buffer.Write(p)
}

func readRemoteText(ctx context.Context, c remote.FS, p string) ([]byte, os.FileInfo, error) {
	fi, err := c.Stat(p)
	if err != nil {
		return nil, nil, err
	}
	if fi.IsDir() {
		return nil, fi, errors.New(T("bu bir klasör"))
	}
	if fi.Size() > maxEditSize {
		return nil, fi, errTooBig
	}
	var buf cappedBuffer
	if err := c.Download(ctx, p, &buf); err != nil {
		return nil, fi, err
	}
	return buf.Bytes(), fi, nil
}

// openError maps an error of reading a file for the editor.
func openError(p string, fi os.FileInfo, err error, rfs remote.FS) error {
	switch {
	case errors.Is(err, errTooBig):
		size := int64(maxEditSize + 1)
		if fi != nil {
			size = fi.Size()
		}
		return newError(ErrCodeTooLarge, Tf("%s düzenlemek için çok büyük (%s). En fazla %s olan dosyalar açılabilir.",
			path.Base(p), humanize.Size(size), humanize.Size(maxEditSize)))
	case errors.Is(err, textenc.ErrBinary):
		return newError(ErrCodeBinary, Tf("%s açılamadı:\n%v", p, err))
	case fi != nil && fi.IsDir():
		return newError(ErrCodeInvalid, Tf("%s açılamadı:\n%v", p, err))
	}
	e := toError(fsError("", err, rfs))
	e.Message = Tf("%s açılamadı:\n%v", p, err)
	return e
}

// encodingID is the editor's ID for the encoding of d.
func encodingID(d textenc.Document) string {
	if d.Encoding == textenc.UTF8 && d.BOM {
		return encUTF8BOM
	}
	return d.Encoding
}

func encodingLabel(d textenc.Document) string {
	enc, _ := textenc.Lookup(d.Encoding)
	label := enc.Display()
	if d.BOM {
		label += " " + T("(BOM)")
	}
	return label
}

func eolCode(eol string) string {
	switch eol {
	case textenc.CRLF:
		return EOLCRLF
	case textenc.CR:
		return EOLCR
	}
	return EOLLF
}

func eolString(code string) (string, bool) {
	switch code {
	case EOLCRLF:
		return textenc.CRLF, true
	case EOLLF:
		return textenc.LF, true
	case EOLCR:
		return textenc.CR, true
	}
	return "", false
}

// defaultEOL is used for files without any line break yet: CRLF for
// Windows-flavoured files (ASP, batch, PowerShell...), LF otherwise.
func defaultEOL(p string) string {
	switch strings.ToLower(path.Ext(p)) {
	case ".asp", ".aspx", ".ascx", ".asax", ".ashx", ".asmx", ".config", ".cs", ".vb", ".bat", ".cmd", ".ps1", ".psm1", ".reg", ".ini", ".sln", ".csproj", ".vbs":
		return textenc.CRLF
	}
	return textenc.LF
}

// decodeText decodes data with the encoding id, or detects it when id is "".
func decodeText(data []byte, id string) (textenc.Document, error) {
	if id == "" {
		return textenc.Detect(data, textenc.Fallback(i18n.Current()))
	}
	if id == encUTF8BOM {
		id = textenc.UTF8
	}
	doc, err := textenc.DecodeAs(data, id)
	if err != nil && !errors.Is(err, textenc.ErrBinary) {
		return doc, newError(ErrCodeInvalid, err.Error())
	}
	return doc, err
}

func (d *editorDoc) out() EditorDoc {
	return EditorDoc{
		DocID:         d.id,
		SessionID:     d.sessionID,
		Path:          d.path,
		Name:          path.Base(d.path),
		Text:          d.doc.Text,
		Encoding:      encodingID(d.doc),
		EncodingLabel: encodingLabel(d.doc),
		EOL:           eolCode(d.doc.EOL),
		MixedEOL:      d.doc.MixedEOL,
		Lossless:      d.doc.Lossless,
		Size:          d.size,
		ModTime:       timeUnix(d.mtime),
	}
}

func timeUnix(t time.Time) int64 {
	if t.IsZero() || t.Unix() <= 0 {
		return 0
	}
	return t.Unix()
}

func (c *Core) doc(id string) (*editorDoc, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if d := c.docs[id]; d != nil {
		return d, nil
	}
	return nil, newError(ErrCodeNotFound, T("Belge bulunamadı."))
}

// ---------------------------------------------------------------- methods

func (c *Core) editorEncodings(noParams) (any, error) {
	out := make([]EncodingInfo, 0, len(textenc.Encodings)+1)
	for _, e := range textenc.Encodings {
		out = append(out, EncodingInfo{ID: e.ID, Label: e.Display()})
		if e.ID == textenc.UTF8 {
			out = append(out, EncodingInfo{ID: encUTF8BOM, Label: e.Display() + " " + T("(BOM)")})
		}
	}
	return out, nil
}

func (c *Core) editorOpen(p EditorOpenParams) (any, error) {
	s, rfs, err := c.remoteFS(p.SessionID)
	if err != nil {
		return nil, err
	}
	target := s.remotePath(p.Path)
	s.logf(T("Düzenlemek için açılıyor: %s"), target)
	data, fi, err := readRemoteText(s.ctx, rfs, target)
	if err != nil {
		s.logf(T("Açılamadı: %s: %v"), target, err)
		return nil, openError(target, fi, err, rfs)
	}
	doc, err := decodeText(data, p.Encoding)
	if err != nil {
		return nil, openError(target, fi, err, rfs)
	}
	if doc.EOL == "" {
		doc.EOL = defaultEOL(target)
	}
	d := &editorDoc{id: newID(), sessionID: s.id, path: target, doc: doc, size: fi.Size(), mtime: fi.ModTime()}
	c.mu.Lock()
	if c.sessions[s.id] != s {
		c.mu.Unlock()
		return nil, errCanceled()
	}
	c.docs[d.id] = d
	c.mu.Unlock()
	s.logf(T("Düzenleniyor: %s (%s, %s)"), target, encodingLabel(doc), humanize.Size(int64(len(data))))
	return d.out(), nil
}

func (c *Core) editorReload(p EditorReloadParams) (any, error) {
	d, err := c.doc(p.DocID)
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	s, rfs, err := c.remoteFS(d.sessionID)
	if err != nil {
		return nil, err
	}
	data, fi, err := readRemoteText(s.ctx, rfs, d.path)
	if err != nil {
		return nil, openError(d.path, fi, err, rfs)
	}
	var doc textenc.Document
	if p.Encoding != "" {
		doc, err = decodeText(data, p.Encoding)
	} else {
		// Keep a chosen encoding if it still decodes cleanly.
		doc, err = textenc.DecodeAs(data, d.doc.Encoding)
		if err != nil || !doc.Lossless {
			doc, err = decodeText(data, "")
		}
	}
	if err != nil {
		return nil, openError(d.path, fi, err, rfs)
	}
	if doc.EOL == "" {
		doc.EOL = d.doc.EOL
	}
	d.doc, d.size, d.mtime = doc, fi.Size(), fi.ModTime()
	return d.out(), nil
}

// saveEncoding resolves the encoding ID chosen for saving.
func saveEncoding(id string, cur textenc.Document) (enc string, bom bool, err error) {
	switch id {
	case "":
		return cur.Encoding, cur.BOM, nil
	case encUTF8BOM:
		return textenc.UTF8, true, nil
	case textenc.UTF8:
		return textenc.UTF8, false, nil
	case textenc.UTF16LE, textenc.UTF16BE:
		if cur.Encoding == id {
			return id, cur.BOM, nil
		}
		return id, true, nil
	}
	if _, ok := textenc.Lookup(id); !ok {
		return "", false, newError(ErrCodeInvalid, Tf("bilinmeyen kodlama: %s", id))
	}
	return id, false, nil
}

func (c *Core) editorSave(p EditorSaveParams) (any, error) {
	d, err := c.doc(p.DocID)
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	s, err := c.session(d.sessionID)
	if err != nil {
		return nil, err
	}
	rfs := s.remote()
	if rfs == nil || remote.IsClosed(rfs) {
		return nil, newError(ErrCodeNotConnected, T("Sunucu bağlantısı yok. Oturum yeniden bağlandığında tekrar kaydedin; değişiklikleriniz bu pencerede duruyor."))
	}
	enc, bom, err := saveEncoding(p.Encoding, d.doc)
	if err != nil {
		return nil, err
	}
	eol := d.doc.EOL
	if p.EOL != "" {
		var ok bool
		if eol, ok = eolString(p.EOL); !ok {
			return nil, newError(ErrCodeInvalid, Tf("Geçersiz parametreler: %v", "eol"))
		}
	}
	text := strings.ReplaceAll(p.Text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	nd := textenc.Document{Text: text, Encoding: enc, BOM: bom, EOL: eol, Lossless: true}
	data, err := nd.Encode()
	if err != nil {
		var ue *textenc.UnencodableError
		if errors.As(err, &ue) {
			return nil, &Error{Code: ErrCodeUnencodable, Message: err.Error(), Line: ue.Line, Column: ue.Column, Char: string(ue.Char)}
		}
		return nil, newError(ErrCodeInvalid, err.Error())
	}

	if !p.Force {
		// Someone else may have changed the file since it was opened.
		fi, statErr := rfs.Stat(d.path)
		switch {
		case errors.Is(statErr, os.ErrNotExist):
			return nil, newError(ErrCodeConflict, Tf("%s sunucuda artık yok (silinmiş ya da taşınmış olabilir). Yeniden oluşturulsun mu?", d.path))
		case statErr == nil && (fi.Size() != d.size || (!d.mtime.IsZero() && !fi.ModTime().Equal(d.mtime))):
			return nil, newError(ErrCodeConflict, Tf("%s siz açtıktan sonra sunucuda değiştirilmiş (%s, %s).\n\nÜzerine yazılırsa o değişiklikler kaybolur. Yine de kaydedilsin mi?",
				d.path, humanize.Time(fi.ModTime()), humanize.Size(fi.Size())))
		}
	}

	if err := rfs.Upload(s.ctx, d.path, bytes.NewReader(data), int64(len(data))); err != nil {
		s.logf(T("Kaydedilemedi: %s: %v"), d.path, err)
		e := toError(fsError("", err, rfs))
		if e.Code != ErrCodeNotConnected {
			e.Code = ErrCodeGeneric
		}
		e.Message = Tf("%s kaydedilemedi:\n%v\n\nDeğişiklikleriniz bu pencerede duruyor; yeniden deneyebilirsiniz.", d.path, err)
		return nil, e
	}
	d.doc = nd
	d.size, d.mtime = int64(len(data)), time.Time{}
	if after, err := rfs.Stat(d.path); err == nil {
		d.size, d.mtime = after.Size(), after.ModTime()
	}
	s.logf(T("Kaydedildi: %s (%s, %s)"), d.path, encodingLabel(nd), humanize.Size(int64(len(data))))
	s.c.emit(Event{Type: EventRemoteChanged, SessionID: s.id, Path: path.Dir(d.path)})
	return EditorSaved{Size: d.size, ModTime: timeUnix(d.mtime), EncodingLabel: encodingLabel(nd)}, nil
}

func (c *Core) editorClose(p DocParams) (any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.docs[p.DocID] == nil {
		return nil, newError(ErrCodeNotFound, T("Belge bulunamadı."))
	}
	delete(c.docs, p.DocID)
	return nil, nil
}
