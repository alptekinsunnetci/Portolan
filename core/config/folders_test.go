// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package config

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/alptekinsunnetci/Portolan/core/remote"
)

func TestNormalizeFolder(t *testing.T) {
	for in, want := range map[string]string{
		"":                      "",
		"/":                     "",
		"  Customers ":          "Customers",
		"Customers//ACME/":      "Customers/ACME",
		" a /  b  c / ":         "a/b c",
		"/Ev/Sunucular/":        "Ev/Sunucular",
		"Müşteriler/Şirket İçi": "Müşteriler/Şirket İçi",
	} {
		if got := NormalizeFolder(in); got != want {
			t.Errorf("NormalizeFolder(%q) = %q, want %q", in, got, want)
		}
	}
	if err := checkFolder(strings.Repeat("x", MaxFolderName+1)); !errors.Is(err, ErrFolderInvalid) {
		t.Errorf("long name: %v", err)
	}
	if err := checkFolder(strings.Repeat("a/", MaxFolderDepth) + "a"); !errors.Is(err, ErrFolderInvalid) {
		t.Errorf("deep folder: %v", err)
	}
	if err := checkFolder(strings.Repeat("ş", MaxFolderName)); err != nil {
		t.Errorf("name of %d letters refused: %v", MaxFolderName, err)
	}
}

func folderStore(t *testing.T) *Store {
	t.Helper()
	useDataDir(t)
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func put(t *testing.T, s *Store, name, folder string) *Profile {
	t.Helper()
	p := &Profile{Name: name, Host: name + ".example", User: "u", Folder: folder}
	if err := s.Put(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func wantFolders(t *testing.T, s *Store, want ...string) {
	t.Helper()
	if got := s.Folders(); !slices.Equal(got, want) {
		t.Fatalf("folders %q, want %q", got, want)
	}
}

func TestFoldersCreateAndList(t *testing.T) {
	s := folderStore(t)
	if err := s.CreateFolder(" Müşteriler / ACME "); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateFolder("ev"); err != nil {
		t.Fatal(err)
	}
	put(t, s, "web", "Lab/Test")
	// Sorted name by name ignoring case, parents first.
	wantFolders(t, s, "ev", "Lab", "Lab/Test", "Müşteriler", "Müşteriler/ACME")
	for _, bad := range []string{"", " / ", strings.Repeat("x", MaxFolderName+1)} {
		if err := s.CreateFolder(bad); !errors.Is(err, ErrFolderInvalid) {
			t.Errorf("CreateFolder(%q): %v", bad, err)
		}
	}
	if err := s.Put(&Profile{Name: "x", Host: "h", Folder: strings.Repeat("y", MaxFolderName+1)}); !errors.Is(err, ErrFolderInvalid) {
		t.Errorf("Put with a bad folder: %v", err)
	}

	// Empty folders survive a reload, as do the folders of connections.
	s2, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	wantFolders(t, s2, "ev", "Lab", "Lab/Test", "Müşteriler", "Müşteriler/ACME")
	if p := s2.Profiles[0]; p.Folder != "Lab/Test" {
		t.Fatalf("profile folder after reload: %q", p.Folder)
	}
}

func TestRenameFolder(t *testing.T) {
	s := folderStore(t)
	a := put(t, s, "a", "Customers/ACME")
	b := put(t, s, "b", "Customers/ACME/Web")
	c := put(t, s, "c", "Customers")
	d := put(t, s, "d", "Customers ACME") // shares a prefix, not a parent
	if err := s.CreateFolder("Customers/ACME/Empty"); err != nil {
		t.Fatal(err)
	}

	if err := s.RenameFolder("Customers/ACME", "Clients/Acme Inc"); err != nil {
		t.Fatal(err)
	}
	if a.Folder != "Clients/Acme Inc" || b.Folder != "Clients/Acme Inc/Web" || c.Folder != "Customers" || d.Folder != "Customers ACME" {
		t.Fatalf("after rename: a=%q b=%q c=%q d=%q", a.Folder, b.Folder, c.Folder, d.Folder)
	}
	wantFolders(t, s, "Clients", "Clients/Acme Inc", "Clients/Acme Inc/Empty", "Clients/Acme Inc/Web", "Customers", "Customers ACME")

	// Into itself.
	if err := s.RenameFolder("Clients", "Clients/Acme Inc/Old"); !errors.Is(err, ErrFolderInsideItself) {
		t.Fatalf("move into itself: %v", err)
	}
	// Onto an existing folder: the two merge.
	if err := s.RenameFolder("Clients/Acme Inc", "Customers"); err != nil {
		t.Fatal(err)
	}
	if a.Folder != "Customers" || b.Folder != "Customers/Web" {
		t.Fatalf("after merge: a=%q b=%q", a.Folder, b.Folder)
	}
	wantFolders(t, s, "Clients", "Customers", "Customers/Empty", "Customers/Web", "Customers ACME")

	// Case-only rename.
	if err := s.RenameFolder("Customers", "customers"); err != nil {
		t.Fatal(err)
	}
	wantFolders(t, s, "Clients", "customers", "customers/Empty", "customers/Web", "Customers ACME")

	// Too deep once moved.
	deep := strings.Repeat("d/", MaxFolderDepth-1) + "d" // as deep as allowed
	if err := s.CreateFolder("x/" + "y"); err != nil {
		t.Fatal(err)
	}
	if err := s.RenameFolder("x", deep); !errors.Is(err, ErrFolderInvalid) {
		t.Fatalf("too deep: %v", err)
	}
}

func TestDeleteFolderMovesContentsUp(t *testing.T) {
	s := folderStore(t)
	a := put(t, s, "a", "Customers/ACME")
	b := put(t, s, "b", "Customers/ACME/Web")
	c := put(t, s, "c", "Lab")
	if err := s.CreateFolder("Customers/ACME/Empty"); err != nil {
		t.Fatal(err)
	}

	if err := s.DeleteFolder("Customers/ACME"); err != nil {
		t.Fatal(err)
	}
	if a.Folder != "Customers" || b.Folder != "Customers/Web" || c.Folder != "Lab" {
		t.Fatalf("after delete: a=%q b=%q c=%q", a.Folder, b.Folder, c.Folder)
	}
	wantFolders(t, s, "Customers", "Customers/Empty", "Customers/Web", "Lab")

	// A top-level folder: its contents go to the top level.
	if err := s.DeleteFolder("Customers"); err != nil {
		t.Fatal(err)
	}
	if a.Folder != "" || b.Folder != "Web" {
		t.Fatalf("after deleting the top folder: a=%q b=%q", a.Folder, b.Folder)
	}
	wantFolders(t, s, "Empty", "Lab", "Web")
	if len(s.Profiles) != 3 {
		t.Fatalf("a connection was lost: %d left", len(s.Profiles))
	}
}

func TestMoveProfiles(t *testing.T) {
	s := folderStore(t)
	a := put(t, s, "a", "")
	b := put(t, s, "b", "Old")
	if err := s.MoveProfiles([]string{a.ID, b.ID, "missing"}, " New / Sub "); err != nil {
		t.Fatal(err)
	}
	if a.Folder != "New/Sub" || b.Folder != "New/Sub" {
		t.Fatalf("after move: a=%q b=%q", a.Folder, b.Folder)
	}
	// The folder a connection was filed in is kept, empty.
	wantFolders(t, s, "New", "New/Sub", "Old")
	if err := s.MoveProfiles([]string{a.ID}, ""); err != nil || a.Folder != "" {
		t.Fatalf("move to the top level: %v, %q", err, a.Folder)
	}
	if err := s.MoveProfiles([]string{"missing"}, "New"); err == nil {
		t.Fatal("moving no connection succeeded")
	}
}

func TestFoldersSealed(t *testing.T) {
	fastKDF(t)
	s := folderStore(t)
	put(t, s, "a", "Secret/Customer")
	if err := s.CreateFolder("Empty Folder"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMasterPassword("pw"); err != nil {
		t.Fatal(err)
	}
	s2, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !s2.Locked() || len(s2.Folders()) != 0 {
		t.Fatalf("locked store shows folders: %q", s2.Folders())
	}
	if err := s2.CreateFolder("x"); !errors.Is(err, ErrLocked) {
		t.Fatalf("CreateFolder on a locked store: %v", err)
	}
	if err := s2.Unlock("pw"); err != nil {
		t.Fatal(err)
	}
	wantFolders(t, s2, "Empty Folder", "Secret", "Secret/Customer")
}

func TestRDPProfileConfig(t *testing.T) {
	p := &Profile{Protocol: remote.ProtoRDP, Host: "win", Port: 3389, User: `CORP\alice`, AuthType: remote.AuthKey,
		KeyPath: "/k", RDPResolution: "1920x1080", RDPFastGraphics: true, RDPKeyboard: "0000041F"}
	cfg := p.Config("pw", "pass")
	if cfg.AuthType != remote.AuthPassword || cfg.KeyPath != "" || cfg.Passphrase != "" {
		t.Fatalf("auth %+v", cfg)
	}
	if cfg.RDP.Width != 1920 || cfg.RDP.Height != 1080 || !cfg.RDP.FastGraphics || cfg.RDP.KeyboardLayout != 0x41F {
		t.Fatalf("rdp %+v", cfg.RDP)
	}
	for _, bad := range []string{"1920", "axb", "100x100", "1920x99999", "-1x-1"} {
		if _, _, err := ParseResolution(bad); err == nil {
			t.Errorf("ParseResolution(%q) accepted", bad)
		}
	}
	if w, h, err := ParseResolution(" 1280 × 720 "); err != nil || w != 1280 || h != 720 {
		t.Errorf("ParseResolution: %d %d %v", w, h, err)
	}
	if k, err := ParseKeyboardLayout("0x0001041F"); err != nil || k != 0x1041F {
		t.Errorf("ParseKeyboardLayout: %x %v", k, err)
	}
	for _, bad := range []string{"zz", "0", "123456789"} {
		if _, err := ParseKeyboardLayout(bad); err == nil {
			t.Errorf("ParseKeyboardLayout(%q) accepted", bad)
		}
	}
}
