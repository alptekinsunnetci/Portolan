// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/alptekinsunnetci/Portolan/core/appinfo"
	"github.com/alptekinsunnetci/Portolan/core/humanize"
	"github.com/alptekinsunnetci/Portolan/core/update"
)

// updater is the state of the app's own update: the release found by the
// last check, the download in progress and the prepared new app.
type updater struct {
	mu       sync.Mutex
	client   *update.Client
	release  *update.Release
	cancel   context.CancelFunc // set while update.download runs
	prepared *update.Prepared
	work     string // the download's private folder
}

func (c *Core) updateClient() *update.Client {
	c.upd.mu.Lock()
	defer c.upd.mu.Unlock()
	if c.upd.client == nil {
		c.upd.client = update.NewClient(appinfo.Version)
	}
	return c.upd.client
}

// updateCheck asks GitHub for the newest release.
func (c *Core) updateCheck(_ noParams) (any, error) {
	r, err := c.updateClient().Latest(context.Background())
	if err != nil {
		return nil, updateError(Tf("Güncellemeler denetlenemedi: %v", err), err)
	}
	c.upd.mu.Lock()
	c.upd.release = r
	c.upd.mu.Unlock()
	info := UpdateInfo{
		CurrentVersion: appinfo.Version,
		LatestVersion:  r.Version,
		Available:      update.Newer(r.Version, appinfo.Version),
		Notes:          update.PlainNotes(r.Notes),
		PageURL:        r.PageURL,
		Size:           r.Image.Size,
		SizeText:       humanize.Size(r.Image.Size),
	}
	if !r.Published.IsZero() {
		info.PublishedAt = r.Published.Unix()
	}
	return info, nil
}

// updateDownload downloads, checks and prepares the release found by the
// last update.check, reporting progress with "update" events.
func (c *Core) updateDownload(p UpdateAppParams) (any, error) {
	c.upd.mu.Lock()
	if c.upd.cancel != nil {
		c.upd.mu.Unlock()
		return nil, newError(ErrCodeGeneric, T("Güncelleme zaten indiriliyor."))
	}
	r := c.upd.release
	if r == nil || !update.Newer(r.Version, appinfo.Version) {
		c.upd.mu.Unlock()
		return nil, newError(ErrCodeInvalid, update.ErrNotNewer.Error())
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.upd.cancel = cancel
	c.discardPreparedLocked()
	c.upd.mu.Unlock()
	defer func() {
		c.upd.mu.Lock()
		c.upd.cancel = nil
		c.upd.mu.Unlock()
		cancel()
	}()

	if err := update.CheckTarget(p.AppPath); err != nil {
		return nil, updateError(Tf("Güncelleme indirilemedi: %v", err), err)
	}
	work, err := update.WorkFolder()
	if err != nil {
		return nil, updateError(Tf("Güncelleme indirilemedi: %v", err), err)
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(work)
		}
	}()

	var last time.Time
	progress := func(done, total int64) {
		if now := time.Now(); done == total || now.Sub(last) >= 100*time.Millisecond {
			last = now
			c.emitUpdate(UpdateProgress{Phase: UpdatePhaseDownloading, Done: done, Total: total,
				Text: Tf("İndiriliyor: %s / %s", humanize.Size(done), humanize.Size(total))})
		}
	}
	image, err := c.updateClient().Download(ctx, r, work, progress)
	if err != nil {
		if ctx.Err() != nil {
			err = context.Canceled
		}
		return nil, updateError(Tf("Güncelleme indirilemedi: %v", err), err)
	}
	c.emitUpdate(UpdateProgress{Phase: UpdatePhasePreparing, Done: r.Image.Size, Total: r.Image.Size,
		Text: T("Yeni sürüm doğrulanıyor ve hazırlanıyor…")})
	prep, err := update.Prepare(ctx, image, p.AppPath, r.Version, work)
	if err != nil {
		if ctx.Err() != nil {
			err = context.Canceled
		}
		return nil, updateError(err.Error(), err)
	}
	os.Remove(image)

	c.upd.mu.Lock()
	c.upd.prepared = prep
	c.upd.work = work
	c.upd.mu.Unlock()
	ok = true
	return UpdateReady{Version: prep.Version, NeedsAdmin: prep.Admin}, nil
}

// updateCancel stops a running update.download.
func (c *Core) updateCancel(_ noParams) (any, error) {
	c.upd.mu.Lock()
	defer c.upd.mu.Unlock()
	if c.upd.cancel != nil {
		c.upd.cancel()
	}
	return nil, nil
}

// updateInstall replaces the app with the prepared new version. Swift then
// quits, deletes UpdateInstalled.Cleanup and opens the app again.
func (c *Core) updateInstall(p UpdateAppParams) (any, error) {
	c.upd.mu.Lock()
	prep := c.upd.prepared
	work := c.upd.work
	c.upd.mu.Unlock()
	if prep == nil || prep.Target != p.AppPath {
		return nil, newError(ErrCodeInvalid, T("Önce güncellemenin indirilmesi gerekiyor."))
	}
	if err := update.Install(context.Background(), prep); err != nil {
		return nil, updateError(err.Error(), err)
	}
	c.upd.mu.Lock()
	c.upd.prepared = nil
	c.upd.work = ""
	c.upd.mu.Unlock()
	res := UpdateInstalled{Version: prep.Version, Cleanup: []string{prep.Cleanup}}
	if work != "" && work != prep.Cleanup {
		res.Cleanup = append(res.Cleanup, work)
	}
	return res, nil
}

// updateCleanup deletes what earlier updates left behind; Swift calls it
// at start-up.
func (c *Core) updateCleanup(p UpdateAppParams) (any, error) {
	c.upd.mu.Lock()
	defer c.upd.mu.Unlock()
	if c.upd.cancel == nil && c.upd.prepared == nil {
		update.RemoveLeftovers(p.AppPath)
	}
	return nil, nil
}

// discardPreparedLocked deletes a prepared update that was not installed.
// c.upd.mu is held.
func (c *Core) discardPreparedLocked() {
	if c.upd.prepared != nil {
		os.RemoveAll(c.upd.prepared.Cleanup)
		c.upd.prepared = nil
	}
	if c.upd.work != "" {
		os.RemoveAll(c.upd.work)
		c.upd.work = ""
	}
}

func (c *Core) emitUpdate(p UpdateProgress) {
	c.emit(Event{Type: EventUpdate, Update: &p})
}

// updateError is an API error for a failed update step: canceled ones get
// ErrCodeCanceled, so Swift shows nothing.
func updateError(msg string, err error) *Error {
	if errors.Is(err, context.Canceled) {
		return newError(ErrCodeCanceled, T("İptal edildi"))
	}
	return newError(ErrCodeGeneric, msg)
}
