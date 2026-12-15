// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package transfer

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alptekinsunnetci/macSFTPClient/core/remote"
	"github.com/alptekinsunnetci/macSFTPClient/core/testutil"
)

func TestUploadDownloadRoundTrip(t *testing.T) {
	serverRoot := t.TempDir()
	ts := testutil.StartSFTPServer(t, serverRoot, nil, "")
	conn := dialInsecure(t, ts)

	src := t.TempDir()
	files := testutil.WriteTree(t, src)
	var total int64
	for _, d := range files {
		total += int64(len(d))
	}

	up := NewJob(context.Background(), 1, Upload, src, "up/tree")
	if err := RunJob(remote.NewSFTPFS(conn), up, Options{}); err != nil {
		t.Fatal(err)
	}
	if st, _ := up.State(); st != JobDone {
		t.Fatalf("upload state %v", st)
	}
	if up.Total.Load() != total || up.Done.Load() != total || up.FilesDone.Load() != int64(len(files)) {
		t.Fatalf("counters: total=%d done=%d files=%d", up.Total.Load(), up.Done.Load(), up.FilesDone.Load())
	}
	testutil.CompareTree(t, filepath.Join(serverRoot, "up", "tree"), files)

	dst := filepath.Join(t.TempDir(), "down")
	down := NewJob(context.Background(), 2, Download, dst, "up/tree")
	if err := RunJob(remote.NewSFTPFS(conn), down, Options{}); err != nil {
		t.Fatal(err)
	}
	testutil.CompareTree(t, dst, files)

	// Single file download keeps the given local name.
	one := filepath.Join(t.TempDir(), "x.txt")
	if err := RunJob(remote.NewSFTPFS(conn), NewJob(context.Background(), 3, Download, one, "up/tree/a.txt"), Options{}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(one); string(b) != "merhaba dünya" {
		t.Fatalf("single download got %q", b)
	}
}

func TestSkipSameSize(t *testing.T) {
	serverRoot := t.TempDir()
	ts := testutil.StartSFTPServer(t, serverRoot, nil, "")
	conn := dialInsecure(t, ts)
	src := t.TempDir()
	testutil.WriteTree(t, src)
	if err := RunJob(remote.NewSFTPFS(conn), NewJob(context.Background(), 1, Upload, src, "t"), Options{}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	skipped := 0
	opt := Options{SkipSameSize: true, Log: func(f string, a ...any) {
		if strings.HasPrefix(f, "Atlandı (aynı boyut)") {
			mu.Lock()
			skipped++
			mu.Unlock()
		}
	}}
	if err := RunJob(remote.NewSFTPFS(conn), NewJob(context.Background(), 2, Upload, src, "t"), opt); err != nil {
		t.Fatal(err)
	}
	if skipped != 5 {
		t.Fatalf("skipped %d files, want 5", skipped)
	}
}

func TestCancelRunningJob(t *testing.T) {
	ts := testutil.StartSFTPServer(t, t.TempDir(), nil, "")
	conn := dialInsecure(t, ts)
	src := filepath.Join(t.TempDir(), "huge.bin")
	f, _ := os.Create(src)
	f.Truncate(512 << 20) // sparse 512 MB
	f.Close()

	job := NewJob(context.Background(), 1, Upload, src, "huge.bin")
	done := make(chan error, 1)
	go func() { done <- RunJob(remote.NewSFTPFS(conn), job, Options{}) }()
	deadline := time.Now().Add(10 * time.Second)
	for job.Done.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	job.Cancel()
	select {
	case err := <-done:
		if !IsCanceled(err) {
			t.Fatalf("want canceled, got %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("cancel did not stop the transfer")
	}
	if st, _ := job.State(); st != JobCanceled {
		t.Fatalf("state %v", st)
	}
}

func TestQueueWaitsForConnection(t *testing.T) {
	ts := testutil.StartSFTPServer(t, t.TempDir(), nil, "")
	conn := dialInsecure(t, ts)
	src := filepath.Join(t.TempDir(), "q.txt")
	os.WriteFile(src, []byte("kuyruk"), 0o644)

	var mu sync.Mutex
	var client remote.FS // nil = "disconnected"
	q := NewQueue()
	finished := make(chan *Job, 4)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q.RunWorkers(ctx, 2, func() remote.FS { mu.Lock(); defer mu.Unlock(); return client },
		func() Options { return Options{} },
		func(j *Job, err error) { finished <- j })

	j := NewJob(ctx, 1, Upload, src, "q.txt")
	q.Push(j)
	select {
	case <-finished:
		t.Fatal("job ran without a connection")
	case <-time.After(300 * time.Millisecond):
	}
	mu.Lock()
	client = remote.NewSFTPFS(conn)
	mu.Unlock()
	q.Notify()
	select {
	case got := <-finished:
		if st, err := got.State(); st != JobDone {
			t.Fatalf("state %v err %v", st, err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("job did not run after connecting")
	}
}

func TestSanitizeWindowsName(t *testing.T) {
	// Used when the core runs on Windows.
	cases := map[string]string{
		"normal.txt": "normal.txt",
		`a:b*c?.txt`: "a_b_c_.txt",
		"trail. ":    "trail",
		"CON":        "_CON",
		"nul.txt":    "_nul.txt",
		"...":        "_",
	}
	for in, want := range cases {
		if got := sanitizeWindowsName(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

func TestSanitizeLocalName(t *testing.T) {
	if runtime.GOOS == "windows" {
		if got := SanitizeLocalName("a:b"); got != "a_b" {
			t.Fatalf("windows: %q", got)
		}
		return
	}
	cases := map[string]string{
		"hakkımızda.php": "hakkımızda.php",
		`a:b*c?.txt`:     `a:b*c?.txt`,
		`back\slash`:     `back\slash`,
		"CON":            "CON",
		"trail. ":        "trail. ",
		"a/b":            "a_b",
		"nul\x00x":       "nul_x",
		"..":             "_",
		"":               "_",
	}
	for in, want := range cases {
		if got := SanitizeLocalName(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

func TestJobSkipSameSize(t *testing.T) {
	serverRoot := t.TempDir()
	ts := testutil.StartSFTPServer(t, serverRoot, nil, "")
	conn := dialInsecure(t, ts)
	src := filepath.Join(t.TempDir(), "same.txt")
	os.WriteFile(src, []byte("aynı boyut"), 0o644)
	os.WriteFile(filepath.Join(serverRoot, "same.txt"), []byte(strings.Repeat("x", len("aynı boyut"))), 0o644)
	j := NewJob(context.Background(), 1, Upload, src, "same.txt")
	j.SkipSameSize = true
	if err := RunJob(remote.NewSFTPFS(conn), j, Options{}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(serverRoot, "same.txt")); string(b) == "aynı boyut" {
		t.Fatal("file with the same size was uploaded again")
	}
}
