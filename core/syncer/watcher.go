// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package syncer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Kinds of change in an fsEvent.
const (
	actionAdded uint32 = iota + 1
	actionRemoved
	actionModified
	// A rename comes as two events in a row: the old name, then the new one.
	actionRenamedOld
	actionRenamedNew
)

// fsEvent is one change below the watched folder. Rel uses "/" separators.
type fsEvent struct {
	Rel    string
	Action uint32 // action*
}

// Polling intervals. The watcher waits pollInterval between scans, but at
// least pollFactor times as long as the last scan took (so a huge tree does
// not keep a core busy), and never more than pollMaxInterval. Variables so
// that tests can shorten them; nothing changes them while watchers run.
var (
	pollInterval    = time.Second
	pollMaxInterval = 30 * time.Second
	pollFactor      = 10
)

// maxPollEvents is the most changes one scan reports one by one; beyond it
// the watcher reports an overflow and the syncer compares the whole tree.
const maxPollEvents = 10000

// maxRenameCandidates bounds the rename detection work per scan.
const maxRenameCandidates = 64

// entrySig is what a scan remembers of one file or folder.
type entrySig struct {
	isDir bool
	size  int64
	mtime int64 // UnixNano
}

// dirWatcher reports changes below a folder (recursively) by scanning it
// periodically and comparing with the previous scan (macOS has no portable
// recursive change notification in the standard library, and polling also
// works on network volumes). Events are buffered until Take is called; C
// gets a signal whenever new ones arrive.
type dirWatcher struct {
	root string

	C chan struct{}

	mu       sync.Mutex
	events   []fsEvent
	overflow bool
	err      error

	stop      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

func watchDir(root string) (*dirWatcher, error) {
	w := &dirWatcher{
		root: root,
		C:    make(chan struct{}, 1),
		stop: make(chan struct{}),
		done: make(chan struct{}),
	}
	prev, err := w.scan(nil)
	if err != nil {
		return nil, err
	}
	go w.loop(prev)
	return w, nil
}

func (w *dirWatcher) loop(prev map[string]entrySig) {
	defer close(w.done)
	wait := pollInterval
	for {
		t := time.NewTimer(wait)
		select {
		case <-w.stop:
			t.Stop()
			return
		case <-t.C:
		}
		start := time.Now()
		cur, err := w.scan(prev)
		took := time.Since(start)
		if err != nil {
			w.fail(err)
			return
		}
		evs := diffScans(prev, cur)
		prev = cur
		if len(evs) > maxPollEvents {
			w.setOverflow()
		} else if len(evs) > 0 {
			w.mu.Lock()
			w.events = append(w.events, evs...)
			w.mu.Unlock()
			w.signal()
		}
		wait = max(pollInterval, time.Duration(pollFactor)*took)
		wait = min(wait, pollMaxInterval)
	}
}

// scan lists everything below the root without following links. A
// subfolder that cannot be read keeps what the previous scan saw in it, so
// a passing permission problem is not taken for a deletion. The root itself
// must be readable.
func (w *dirWatcher) scan(prev map[string]entrySig) (map[string]entrySig, error) {
	st, err := os.Stat(w.root)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s: %w", w.root, errNotDir)
	}
	out := make(map[string]entrySig, len(prev))
	err = filepath.WalkDir(w.root, func(p string, d fs.DirEntry, err error) error {
		if p == w.root {
			return err // the root must be listable
		}
		rel, rerr := filepath.Rel(w.root, p)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if err != nil {
			if d != nil && d.IsDir() {
				// Unreadable folder: carry its previous contents over.
				if old, ok := prev[rel]; ok {
					out[rel] = old
				} else {
					out[rel] = entrySig{isDir: true}
				}
				for k, v := range prev {
					if strings.HasPrefix(k, rel+"/") {
						out[k] = v
					}
				}
				return filepath.SkipDir
			}
			return nil // gone between listing and stat
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		sig := entrySig{isDir: d.IsDir()}
		if !sig.isDir {
			sig.size, sig.mtime = info.Size(), info.ModTime().UnixNano()
		}
		out[rel] = sig
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

var errNotDir = errors.New("not a folder")

// diffScans compares two scans. Added and removed folders are reported
// once, without their contents (the syncer handles a folder as a whole).
// A removed item and an added one that look the same (a file with the same
// size and time, a folder with the same contents) are reported as a rename.
func diffScans(prev, cur map[string]entrySig) []fsEvent {
	var removed, added, modified []string
	for rel, old := range prev {
		now, ok := cur[rel]
		switch {
		case !ok:
			removed = append(removed, rel)
		case now.isDir != old.isDir:
			removed = append(removed, rel)
			added = append(added, rel)
		case !now.isDir && now != old:
			modified = append(modified, rel)
		}
	}
	for rel := range cur {
		if _, ok := prev[rel]; !ok {
			added = append(added, rel)
		}
	}
	removed = topLevel(removed)
	added = topLevel(added)
	sort.Strings(modified)

	var evs []fsEvent
	pairedOld, pairedNew := map[string]bool{}, map[string]bool{}
	if len(removed) > 0 && len(added) > 0 && len(removed) <= maxRenameCandidates && len(added) <= maxRenameCandidates {
		for _, r := range removed {
			match := ""
			for _, a := range added {
				if pairedNew[a] || !sameItem(prev, r, cur, a) {
					continue
				}
				if match != "" {
					match = "" // ambiguous: no rename
					break
				}
				match = a
			}
			if match == "" {
				continue
			}
			// The match must also be unique the other way round.
			unique := true
			for _, r2 := range removed {
				if r2 != r && !pairedOld[r2] && sameItem(prev, r2, cur, match) {
					unique = false
					break
				}
			}
			if !unique {
				continue
			}
			pairedOld[r], pairedNew[match] = true, true
			evs = append(evs, fsEvent{Rel: r, Action: actionRenamedOld}, fsEvent{Rel: match, Action: actionRenamedNew})
		}
	}
	for _, r := range removed {
		if !pairedOld[r] {
			evs = append(evs, fsEvent{Rel: r, Action: actionRemoved})
		}
	}
	for _, a := range added {
		if !pairedNew[a] {
			evs = append(evs, fsEvent{Rel: a, Action: actionAdded})
		}
	}
	for _, m := range modified {
		evs = append(evs, fsEvent{Rel: m, Action: actionModified})
	}
	return evs
}

// topLevel drops the paths whose parent folder is in the list too, and
// sorts the rest.
func topLevel(rels []string) []string {
	if len(rels) == 0 {
		return nil
	}
	set := make(map[string]bool, len(rels))
	for _, r := range rels {
		set[r] = true
	}
	var out []string
	for _, r := range rels {
		covered := false
		for p := path.Dir(r); p != "." && p != "/" && p != ""; p = path.Dir(p) {
			if set[p] {
				covered = true
				break
			}
		}
		if !covered {
			out = append(out, r)
		}
	}
	sort.Strings(out)
	return out
}

// sameItem reports whether prev[a] and cur[b] look like the same file or
// folder under two names.
func sameItem(prev map[string]entrySig, a string, cur map[string]entrySig, b string) bool {
	x, y := prev[a], cur[b]
	if x.isDir != y.isDir {
		return false
	}
	if !x.isDir {
		return x == y // same size and modification time
	}
	return subtreeSig(prev, a) == subtreeSig(cur, b)
}

// subtreeSig describes the contents of folder dir in scan m.
func subtreeSig(m map[string]entrySig, dir string) string {
	prefix := dir + "/"
	var lines []string
	for k, v := range m {
		if strings.HasPrefix(k, prefix) {
			lines = append(lines, fmt.Sprintf("%s|%v|%d|%d", k[len(prefix):], v.isDir, v.size, v.mtime))
		}
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

func (w *dirWatcher) setOverflow() {
	w.mu.Lock()
	w.overflow = true
	w.events = nil
	w.mu.Unlock()
	w.signal()
}

func (w *dirWatcher) fail(err error) {
	w.mu.Lock()
	w.err = err
	w.mu.Unlock()
	w.signal()
}

func (w *dirWatcher) signal() {
	select {
	case w.C <- struct{}{}:
	default:
	}
}

// Take returns and clears the pending events. overflow means some events
// were lost and the whole tree must be rescanned; err means watching stopped.
func (w *dirWatcher) Take() (events []fsEvent, overflow bool, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	events, overflow, err = w.events, w.overflow, w.err
	w.events, w.overflow = nil, false
	return
}

// Close stops watching and waits for the watcher goroutine.
func (w *dirWatcher) Close() {
	w.closeOnce.Do(func() {
		close(w.stop)
		<-w.done
	})
}
