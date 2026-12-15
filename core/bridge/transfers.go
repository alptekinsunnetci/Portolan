// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/alptekinsunnetci/macSFTPClient/core/humanize"
	"github.com/alptekinsunnetci/macSFTPClient/core/transfer"
)

// transferInterval is the shortest time between two "transfers" events.
const transferInterval = 250 * time.Millisecond

// jobEntry is a row of the transfer list.
type jobEntry struct {
	job   *transfer.Job
	speed float64 // bytes per second, sampled by transferLoop
}

func (s *session) wakeTransfers() {
	select {
	case s.xferWake <- struct{}{}:
	default:
	}
}

func (s *session) enqueue(dir transfer.Direction, local, remotePath string, skipSameSize bool) *transfer.Job {
	j := transfer.NewJob(s.ctx, s.c.nextJobID.Add(1), dir, local, remotePath)
	j.SkipSameSize = skipSameSize
	s.jobsMu.Lock()
	s.jobs = append(s.jobs, &jobEntry{job: j})
	s.jobsMu.Unlock()
	s.queue.Push(j)
	s.wakeTransfers()
	return j
}

// jobFinished runs on a worker after a job ran.
func (s *session) jobFinished(j *transfer.Job, _ error) {
	state, err := j.State()
	started, finished := j.Times()
	switch state {
	case transfer.JobDone:
		s.logf(T("Tamamlandı: %s (%d dosya, %s, %s)"), j.Name, j.FilesDone.Load(), humanize.Size(j.Total.Load()), humanize.Duration(finished.Sub(started)))
	case transfer.JobFailed:
		s.logf(T("BAŞARISIZ: %s: %v"), j.Name, err)
	case transfer.JobCanceled:
		s.logf(T("İptal edildi: %s"), j.Name)
	}
	if s.ctx.Err() == nil {
		// Even a failed or canceled job may have left something behind.
		if j.Dir == transfer.Upload {
			s.c.emit(Event{Type: EventRemoteChanged, SessionID: s.id, Path: path.Dir(j.Remote)})
		} else {
			s.c.emit(Event{Type: EventLocalChanged, SessionID: s.id, Path: filepath.Dir(j.Local)})
		}
	}
	s.wakeTransfers()
}

// transferLoop sends the transfer list whenever it changes, at most every
// transferInterval, and keeps sending it while jobs run (progress, speed).
func (s *session) transferLoop() {
	tick := time.NewTicker(transferInterval)
	defer tick.Stop()
	var last time.Time
	for {
		var tickC <-chan time.Time
		if s.hasRunningJobs() {
			tickC = tick.C
		}
		select {
		case <-s.ctx.Done():
			return
		case <-s.xferWake:
		case <-tickC:
		}
		if wait := transferInterval - time.Since(last); wait > 0 {
			t := time.NewTimer(wait)
			select {
			case <-s.ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
		}
		s.sampleSpeeds(time.Now())
		s.c.emit(Event{Type: EventTransfers, SessionID: s.id, Jobs: s.jobSnapshot()})
		last = time.Now()
	}
}

func (s *session) hasRunningJobs() bool {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()
	for _, e := range s.jobs {
		if st, _ := e.job.State(); st == transfer.JobRunning {
			return true
		}
	}
	return false
}

// sampleSpeeds updates the speed estimates; only transferLoop calls it.
func (s *session) sampleSpeeds(now time.Time) {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()
	for _, e := range s.jobs {
		if st, _ := e.job.State(); st == transfer.JobRunning {
			e.speed = e.job.SampleSpeed(now)
		}
	}
}

func (s *session) jobSnapshot() []Job {
	connected := s.connected()
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()
	out := make([]Job, 0, len(s.jobs))
	for _, e := range s.jobs {
		out = append(out, jobInfo(e, connected))
	}
	return out
}

// jobInfo builds a transfer row with the texts of netio.winSftpClient.
func jobInfo(e *jobEntry, connected bool) Job {
	j := e.job
	state, err := j.State()
	total, done := j.Total.Load(), j.Done.Load()
	out := Job{
		ID:     j.ID,
		Name:   j.Name,
		Local:  j.Local,
		Remote: j.Remote,
		Active: state == transfer.JobQueued || state == transfer.JobRunning,
	}
	if j.Dir == transfer.Upload {
		out.Direction, out.Target = DirUpload, j.Remote
	} else {
		out.Direction, out.Target = DirDownload, j.Local
	}
	switch {
	case state == transfer.JobDone:
		out.Progress = 1
	case total > 0:
		out.Progress = min(float64(done)/float64(total), 1)
	}
	switch {
	case total == 0 && state == transfer.JobQueued:
	case state == transfer.JobDone:
		out.SizeText = humanize.Size(total)
	default:
		out.SizeText = humanize.Size(done) + " / " + humanize.Size(total)
	}
	switch state {
	case transfer.JobQueued:
		out.State = JobQueued
		out.StateText = T("Sırada")
		if !connected {
			out.StateText = T("Sırada (bağlantı bekleniyor)")
		}
	case transfer.JobRunning:
		out.State = JobRunning
		out.StateText = Tf("Aktarılıyor %d/%d", j.FilesDone.Load(), j.Files.Load())
		if cur := j.Current(); cur != "" {
			out.StateText += " — " + path.Base(filepath.ToSlash(cur))
		}
		out.SpeedText = humanize.Speed(e.speed)
		if e.speed > 0 {
			if left := total - done; left > 0 {
				out.SpeedText += " (" + humanize.Duration(time.Duration(float64(left)/e.speed*float64(time.Second))) + ")"
			}
		}
	case transfer.JobDone:
		out.State = JobDone
		started, finished := j.Times()
		out.StateText = Tf("Tamamlandı (%s)", humanize.Duration(finished.Sub(started)))
		if d := finished.Sub(started).Seconds(); d > 0 {
			out.SpeedText = humanize.Speed(float64(done) / d)
		}
	case transfer.JobFailed:
		out.State = JobFailed
		out.StateText = T("Hata")
		if err != nil {
			out.StateText = Tf("Hata: %s", err.Error())
			out.Error = err.Error()
		}
	case transfer.JobCanceled:
		out.State = JobCanceled
		out.StateText = T("İptal edildi")
	}
	return out
}

// ---------------------------------------------------------------- methods

func direction(d string) (transfer.Direction, error) {
	switch d {
	case DirUpload:
		return transfer.Upload, nil
	case DirDownload:
		return transfer.Download, nil
	}
	return 0, newError(ErrCodeInvalid, Tf("Geçersiz parametreler: %v", "direction"))
}

// sourceName is the base name of a source path.
func sourceName(dir transfer.Direction, src string) string {
	if dir == transfer.Upload {
		return filepath.Base(filepath.Clean(src))
	}
	return path.Base(path.Clean(src))
}

func (c *Core) transferCheck(p TransferParams) (any, error) {
	s, err := c.session(p.SessionID)
	if err != nil {
		return nil, err
	}
	dir, err := direction(p.Direction)
	if err != nil {
		return nil, err
	}
	conflicts := []string{}
	if dir == transfer.Upload {
		rfs, err := s.requireFS()
		if err != nil {
			return nil, err
		}
		target := s.remotePath(p.TargetDir)
		infos, err := rfs.ReadDir(target)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fsError(T("Uzak klasör açılamadı"), err, rfs)
		}
		existing := map[string]bool{}
		for _, fi := range infos {
			if !fi.IsDir() {
				existing[fi.Name()] = true
			}
		}
		for _, src := range p.Sources {
			if name := sourceName(dir, src); existing[name] && !slices.Contains(conflicts, name) {
				conflicts = append(conflicts, name)
			}
		}
		return CheckResult{Conflicts: conflicts}, nil
	}
	target, err := localPath(p.TargetDir)
	if err != nil {
		return nil, fsError("", err, nil)
	}
	for _, src := range p.Sources {
		name := sourceName(dir, src)
		st, err := os.Stat(filepath.Join(target, transfer.SanitizeLocalName(name)))
		if err == nil && !st.IsDir() && !slices.Contains(conflicts, name) {
			conflicts = append(conflicts, name)
		}
	}
	return CheckResult{Conflicts: conflicts}, nil
}

func (c *Core) transferEnqueue(p TransferParams) (any, error) {
	s, err := c.session(p.SessionID)
	if err != nil {
		return nil, err
	}
	dir, err := direction(p.Direction)
	if err != nil {
		return nil, err
	}
	skip := map[string]bool{}
	for _, n := range p.Skip {
		skip[n] = true
	}
	var localTarget, remoteTarget string
	if dir == transfer.Download {
		if localTarget, err = localPath(p.TargetDir); err != nil {
			return nil, fsError("", err, nil)
		}
	} else {
		remoteTarget = s.remotePath(p.TargetDir)
	}
	ids := make([]int64, 0, len(p.Sources))
	for _, src := range p.Sources {
		if strings.TrimSpace(src) == "" {
			continue
		}
		name := sourceName(dir, src)
		if skip[name] {
			continue
		}
		var j *transfer.Job
		if dir == transfer.Upload {
			local, err := localPath(src)
			if err != nil {
				return nil, fsError("", err, nil)
			}
			j = s.enqueue(dir, local, path.Join(remoteTarget, name), p.SkipSameSize)
		} else {
			j = s.enqueue(dir, filepath.Join(localTarget, transfer.SanitizeLocalName(name)), s.remotePath(src), p.SkipSameSize)
		}
		ids = append(ids, j.ID)
	}
	return EnqueueResult{JobIDs: ids}, nil
}

func (c *Core) transferCancel(p JobsParams) (any, error) {
	s, err := c.session(p.SessionID)
	if err != nil {
		return nil, err
	}
	s.jobsMu.Lock()
	for _, e := range s.jobs {
		if (len(p.JobIDs) == 0 || slices.Contains(p.JobIDs, e.job.ID)) && e.job.Active() {
			e.job.Cancel()
		}
	}
	s.jobsMu.Unlock()
	s.wakeTransfers()
	return nil, nil
}

// transferRetry queues failed or canceled jobs again. The new job takes the
// old one's place in the list, with a new ID.
func (c *Core) transferRetry(p JobsParams) (any, error) {
	s, err := c.session(p.SessionID)
	if err != nil {
		return nil, err
	}
	var again []*transfer.Job
	s.jobsMu.Lock()
	for _, e := range s.jobs {
		j := e.job
		st, _ := j.State()
		if (st != transfer.JobFailed && st != transfer.JobCanceled) || (len(p.JobIDs) > 0 && !slices.Contains(p.JobIDs, j.ID)) {
			continue
		}
		nj := transfer.NewJob(s.ctx, s.c.nextJobID.Add(1), j.Dir, j.Local, j.Remote)
		nj.SkipSameSize = j.SkipSameSize
		e.job, e.speed = nj, 0
		again = append(again, nj)
	}
	s.jobsMu.Unlock()
	for _, j := range again {
		s.queue.Push(j)
	}
	s.wakeTransfers()
	return nil, nil
}

func (c *Core) transferClear(p ClearParams) (any, error) {
	s, err := c.session(p.SessionID)
	if err != nil {
		return nil, err
	}
	s.jobsMu.Lock()
	s.jobs = slices.DeleteFunc(s.jobs, func(e *jobEntry) bool {
		st, _ := e.job.State()
		return st == transfer.JobDone || st == transfer.JobCanceled || (p.IncludeFailed && st == transfer.JobFailed)
	})
	s.jobsMu.Unlock()
	s.wakeTransfers()
	return nil, nil
}

func (c *Core) transferList(p SessionParams) (any, error) {
	s, err := c.session(p.SessionID)
	if err != nil {
		return nil, err
	}
	return s.jobSnapshot(), nil
}
