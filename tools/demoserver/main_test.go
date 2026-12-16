// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package main

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func TestServeSample(t *testing.T) {
	root, local := t.TempDir(), t.TempDir()
	if err := Populate(root, local, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(local, "example.com", "hakkımızda.php")); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	signer := HostKey()
	go Serve(ln, root, "demo", "demo", signer)

	cfg := &ssh.ClientConfig{
		User:            "demo",
		Auth:            []ssh.AuthMethod{ssh.Password("demo")},
		HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()),
		Timeout:         5 * time.Second,
	}
	if _, err := ssh.Dial("tcp", ln.Addr().String(), &ssh.ClientConfig{
		User: "demo", Auth: []ssh.AuthMethod{ssh.Password("wrong")},
		HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()), Timeout: 5 * time.Second,
	}); err == nil {
		t.Fatal("wrong password accepted")
	}
	conn, err := ssh.Dial("tcp", ln.Addr().String(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c, err := sftp.NewClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	entries, err := c.ReadDir("/var/www/example.com")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name()] = true
	}
	for _, want := range []string{"index.php", "hakkımızda.php", "uploads", ".htaccess"} {
		if !names[want] {
			t.Errorf("listing lacks %s: %v", want, names)
		}
	}
	fi, err := c.Stat("/var/www/example.com/uploads/tanıtım-videosu.mp4")
	if err != nil || fi.Size() != 18_431_022 {
		t.Fatalf("video: %v %v", fi, err)
	}

	// Write, rename (refused over an existing name), read back, remove.
	f, err := c.Create("/home/demo/yeni.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("çalışıyor\n")); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := c.Rename("/home/demo/yeni.txt", "/home/demo/notes.txt"); err == nil {
		t.Error("rename over an existing file succeeded")
	}
	if err := c.Rename("/home/demo/yeni.txt", "/home/demo/eski.txt"); err != nil {
		t.Fatal(err)
	}
	r, err := c.Open("/home/demo/eski.txt")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	r.Close()
	if string(b) != "çalışıyor\n" {
		t.Fatalf("read back %q", b)
	}
	if err := c.Remove("/home/demo/eski.txt"); err != nil {
		t.Fatal(err)
	}

	// The simulated shell starts in the user's home folder and sees the
	// same files.
	sess, err := conn.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	out, err := sess.CombinedOutput("pwd; ls /var/www/example.com; cat notes.txt; cd /..; pwd")
	if err != nil {
		t.Fatalf("exec: %v: %s", err, out)
	}
	for _, want := range []string{"/home/demo\r\n", "hakkımızda.php", "Deploy checklist:", "\r\n/\r\n"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("shell output lacks %q: %q", want, out)
		}
	}

	// Paths cannot leave the served folder.
	if wd, err := c.RealPath("../../.."); err != nil || wd != "/" {
		t.Errorf("RealPath(../../..) = %q, %v", wd, err)
	}
	if _, err := c.Stat("/../../" + filepath.Base(local)); err == nil {
		t.Error("escaped the root")
	}
}
