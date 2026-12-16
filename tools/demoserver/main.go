// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

// Command demoserver runs a small SFTP server for trying macSFTPClient
// without a real server, and for the README screenshots. It serves a folder
// as "/" (nothing outside it is reachable) and can fill it, and a local
// folder, with a sample website. For the terminal it runs a simulated shell
// (core/testutil.Shell) on the same folder: a few commands such as ls, cd
// and cat, no real programs.
//
//	go run ./tools/demoserver -root /tmp/demo/remote -local ~/Sites -populate
//
// Then connect to 127.0.0.1:2222 as user "demo", password "demo". The host
// key is fixed, so its fingerprint stays the same between runs. This is a
// test server: it listens on the loopback interface only by default and
// must not be exposed to a network.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"github.com/spf13/afero"
	"golang.org/x/crypto/ssh"

	"github.com/alptekinsunnetci/macSFTPClient/core/testutil"
)

// banner is what the simulated shell prints when it starts.
const banner = "Welcome to the macSFTPClient demo server.\n" +
	"This is a simulated shell: type help to see its commands.\n\n"

func main() {
	root := flag.String("root", "", "folder served as / (required)")
	local := flag.String("local", "", "with -populate: also write the sample site to <local>/example.com")
	addr := flag.String("addr", "127.0.0.1:2222", "listen address")
	user := flag.String("user", "demo", "user name")
	password := flag.String("password", "demo", "password")
	populate := flag.Bool("populate", false, "fill the folders with a sample website first")
	flag.Parse()
	if *root == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := os.MkdirAll(*root, 0o755); err != nil {
		log.Fatal(err)
	}
	if *populate {
		if err := Populate(*root, *local, time.Now()); err != nil {
			log.Fatal(err)
		}
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	signer := HostKey()
	sum := sha256.Sum256(signer.PublicKey().Marshal())
	log.Printf("serving %s on %s (user %q), host key SHA256:%s", *root, ln.Addr(), *user,
		base64.RawStdEncoding.EncodeToString(sum[:]))
	log.Fatal(Serve(ln, *root, *user, *password, signer))
}

// HostKey returns the fixed ed25519 host key of the demo server.
func HostKey() ssh.Signer {
	seed := make([]byte, ed25519.SeedSize)
	copy(seed, "macSFTPClient demo server key")
	signer, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(seed))
	if err != nil {
		panic(err)
	}
	return signer
}

// Serve accepts SSH connections on ln and serves root over SFTP, and the
// simulated shell, until ln is closed.
func Serve(ln net.Listener, root, user, password string, signer ssh.Signer) error {
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			if c.User() == user && string(p) == password {
				return nil, nil
			}
			return nil, errors.New("access denied")
		},
		ServerVersion: "SSH-2.0-macSFTPClient_demo",
	}
	cfg.AddHostKey(signer)
	fs := afero.NewBasePathFs(afero.NewOsFs(), root)
	shell := &testutil.Shell{FS: fs, User: user, Host: "example.com", Home: "/home/" + user, Banner: banner}
	for {
		nc, err := ln.Accept()
		if err != nil {
			return err
		}
		go serveConn(nc, cfg, fs, shell)
	}
}

func serveConn(nc net.Conn, cfg *ssh.ServerConfig, fs afero.Fs, shell *testutil.Shell) {
	conn, chans, reqs, err := ssh.NewServerConn(nc, cfg)
	if err != nil {
		nc.Close()
		return
	}
	defer conn.Close()
	go ssh.DiscardRequests(reqs)
	for nch := range chans {
		if nch.ChannelType() != "session" {
			nch.Reject(ssh.UnknownChannelType, "only sessions")
			continue
		}
		ch, in, err := nch.Accept()
		if err != nil {
			continue
		}
		go shell.ServeSession(ch, in, func(ch ssh.Channel) {
			h := handler{fs}
			srv := sftp.NewRequestServer(ch, sftp.Handlers{FileGet: h, FilePut: h, FileCmd: h, FileList: h})
			srv.Serve()
			srv.Close()
		})
	}
}

// handler implements the sftp request server interfaces on an afero.Fs.
type handler struct{ fs afero.Fs }

func (h handler) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	return h.fs.Open(r.Filepath)
}

func (h handler) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	pf := r.Pflags()
	flags := os.O_WRONLY
	if pf.Read {
		flags = os.O_RDWR
	}
	if pf.Creat {
		flags |= os.O_CREATE
	}
	if pf.Trunc {
		flags |= os.O_TRUNC
	}
	if pf.Excl {
		flags |= os.O_EXCL
	}
	if pf.Append {
		flags |= os.O_APPEND
	}
	return h.fs.OpenFile(r.Filepath, flags, 0o644)
}

func (h handler) Filecmd(r *sftp.Request) error {
	switch r.Method {
	case "Setstat":
		a, fl := r.Attributes(), r.AttrFlags()
		if fl.Permissions {
			if err := h.fs.Chmod(r.Filepath, a.FileMode()); err != nil {
				return err
			}
		}
		if fl.Acmodtime {
			if err := h.fs.Chtimes(r.Filepath, a.AccessTime(), a.ModTime()); err != nil {
				return err
			}
		}
		if fl.Size {
			f, err := h.fs.OpenFile(r.Filepath, os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			defer f.Close()
			return f.Truncate(int64(a.Size))
		}
		return nil
	case "Rename":
		if _, err := h.fs.Stat(r.Target); err == nil {
			return os.ErrExist
		}
		return h.fs.Rename(r.Filepath, r.Target)
	case "PosixRename":
		return h.fs.Rename(r.Filepath, r.Target)
	case "Rmdir":
		fi, err := h.fs.Stat(r.Filepath)
		if err != nil {
			return err
		}
		if !fi.IsDir() {
			return errors.New("not a directory")
		}
		return h.fs.Remove(r.Filepath)
	case "Remove":
		return h.fs.Remove(r.Filepath)
	case "Mkdir":
		return h.fs.Mkdir(r.Filepath, 0o755)
	}
	return sftp.ErrSSHFxOpUnsupported
}

type lister []os.FileInfo

func (l lister) ListAt(out []os.FileInfo, off int64) (int, error) {
	if off >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(out, l[off:])
	if n < len(out) {
		return n, io.EOF
	}
	return n, nil
}

func (h handler) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	switch r.Method {
	case "List":
		entries, err := afero.ReadDir(h.fs, r.Filepath)
		if err != nil {
			return nil, err
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		return lister(entries), nil
	case "Stat", "Lstat":
		fi, err := h.fs.Stat(r.Filepath)
		if err != nil {
			return nil, err
		}
		return lister{fi}, nil
	}
	return nil, sftp.ErrSSHFxOpUnsupported
}

// RealPath keeps every path inside the served folder.
func (h handler) RealPath(p string) (string, error) {
	return path.Clean("/" + p), nil
}

// ---------------------------------------------------------------- sample

type sample struct {
	path string // slash separated, relative
	text string // content, or "" with size
	size int64  // size of a binary file (sparse)
	age  time.Duration
}

const indexPHP = `<?php
// example.com — ana sayfa / home page
require __DIR__ . '/includes/header.php';

$başlık = "Hoş geldiniz!";
$mesaj  = "Türkçe karakterler sorunsuz: ğüşıöç ĞÜŞİÖÇ";
?>
<main class="container">
    <h1><?= htmlspecialchars($başlık) ?></h1>
    <p><?= htmlspecialchars($mesaj) ?></p>
    <p>Привет! · Grüß Gott! · Salam, dünya!</p>
    <ul class="links">
        <li><a href="/hakkımızda.php">Hakkımızda</a></li>
        <li><a href="/iletisim.php">İletişim</a></li>
    </ul>
</main>
<?php require __DIR__ . '/includes/footer.php'; ?>
`

var site = []sample{
	{path: ".htaccess", text: "RewriteEngine On\nRewriteCond %{HTTPS} off\nRewriteRule ^ https://%{HTTP_HOST}%{REQUEST_URI} [L,R=301]\n", age: 40 * 24 * time.Hour},
	{path: "README.md", text: "# example.com\n\nSite sources.\n", age: 12 * 24 * time.Hour},
	{path: "assets/css/site.css", text: "body { font-family: system-ui, sans-serif; margin: 0; }\n.container { max-width: 960px; margin: 0 auto; padding: 2rem; }\n", age: 6 * 24 * time.Hour},
	{path: "assets/img/logo.svg", text: "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 64 64\"><circle cx=\"32\" cy=\"32\" r=\"30\" fill=\"#0ea5e9\"/></svg>\n", age: 90 * 24 * time.Hour},
	{path: "assets/js/app.js", text: "document.addEventListener('DOMContentLoaded', () => {\n  console.log('example.com');\n});\n", age: 6 * 24 * time.Hour},
	{path: "config.php", text: "<?php\nreturn [\n    'db_host' => 'localhost',\n    'db_name' => 'example',\n    'cache'   => true,\n];\n", age: 30 * 24 * time.Hour},
	{path: "hakkımızda.php", text: "<?php\n// Hakkımızda sayfası\nrequire __DIR__ . '/includes/header.php';\n?>\n<main class=\"container\">\n    <h1>Hakkımızda</h1>\n    <p>2009'dan beri İstanbul'da hizmet veriyoruz.</p>\n</main>\n<?php require __DIR__ . '/includes/footer.php'; ?>\n", age: 3 * time.Hour},
	{path: "iletisim.php", text: "<?php\n// İletişim sayfası\nrequire __DIR__ . '/includes/header.php';\n?>\n<main class=\"container\">\n    <h1>İletişim</h1>\n    <p>info@example.com</p>\n</main>\n<?php require __DIR__ . '/includes/footer.php'; ?>\n", age: 26 * time.Hour},
	{path: "includes/footer.php", text: "<footer>&copy; 2026 example.com</footer>\n</body>\n</html>\n", age: 20 * 24 * time.Hour},
	{path: "includes/header.php", text: "<!DOCTYPE html>\n<html lang=\"tr\">\n<head>\n<meta charset=\"utf-8\">\n<title>example.com</title>\n<link rel=\"stylesheet\" href=\"/assets/css/site.css\">\n</head>\n<body>\n", age: 20 * 24 * time.Hour},
	{path: "index.php", text: indexPHP, age: 45 * time.Minute},
	{path: "robots.txt", text: "User-agent: *\nAllow: /\nSitemap: https://example.com/sitemap.xml\n", age: 60 * 24 * time.Hour},
	{path: "sitemap.xml", text: "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n  <url><loc>https://example.com/</loc></url>\n</urlset>\n", age: 9 * 24 * time.Hour},
	{path: "uploads/tanıtım-videosu.mp4", size: 18_431_022, age: 15 * 24 * time.Hour},
}

var remoteOnly = []sample{
	{path: "var/www/example.com/uploads/kampanya-afişi.jpg", size: 734_118, age: 2 * 24 * time.Hour},
	{path: "var/backups/site-2026-12-01.tar.gz", size: 52_428_800, age: 14 * 24 * time.Hour},
	{path: "home/demo/notes.txt", text: "Deploy checklist:\n- backup\n- upload\n- smoke test\n", age: 5 * 24 * time.Hour},
	{path: "var/www/shop.example.com/index.php", text: "<?php\necho 'shop';\n", age: 70 * 24 * time.Hour},
	{path: "var/www/blog.example.com/index.php", text: "<?php\necho 'blog';\n", age: 120 * 24 * time.Hour},
}

// Populate writes the sample website to root/var/www/example.com (plus a
// few other files) and, when local is not empty, to local/example.com.
// Existing files are overwritten.
func Populate(root, local string, now time.Time) error {
	var files []sample
	for _, s := range site {
		s.path = "var/www/example.com/" + s.path
		files = append(files, s)
	}
	files = append(files, remoteOnly...)
	if err := writeSamples(root, files, now); err != nil {
		return err
	}
	if local == "" {
		return nil
	}
	var mine []sample
	for _, s := range site {
		s.path = "example.com/" + s.path
		if strings.HasSuffix(s.path, "index.php") {
			s.age = 2 * time.Minute // edited locally, newer than the server copy
		}
		mine = append(mine, s)
	}
	return writeSamples(local, mine, now)
}

func writeSamples(base string, files []sample, now time.Time) error {
	dirs := map[string]time.Time{}
	for _, s := range files {
		name := filepath.Join(base, filepath.FromSlash(s.path))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return err
		}
		if s.size > 0 {
			f, err := os.Create(name)
			if err != nil {
				return err
			}
			err = f.Truncate(s.size)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
		} else if err := os.WriteFile(name, []byte(s.text), 0o644); err != nil {
			return err
		}
		t := now.Add(-s.age)
		if err := os.Chtimes(name, t, t); err != nil {
			return err
		}
		for d := path.Dir(s.path); d != "."; d = path.Dir(d) {
			if old, ok := dirs[d]; !ok || t.After(old) {
				dirs[d] = t
			}
		}
	}
	for d, t := range dirs {
		if err := os.Chtimes(filepath.Join(base, filepath.FromSlash(d)), t, t); err != nil {
			return fmt.Errorf("set folder time: %w", err)
		}
	}
	return nil
}
