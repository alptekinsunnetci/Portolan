// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package config

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/alptekinsunnetci/macSFTPClient/core/appinfo"
	"github.com/alptekinsunnetci/macSFTPClient/core/remote"
	"github.com/alptekinsunnetci/macSFTPClient/core/syncer"
)

func useDataDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data")
	if err := appinfo.SetDataDir(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestStoreRoundTripWithoutSecrets(t *testing.T) {
	useDataDir(t)
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	p := &Profile{Name: "prod", Host: "h", Port: 22, User: "u", AuthType: remote.AuthPassword, SavePassword: true,
		SyncRules: []syncer.Rule{{ID: "r1", LocalDir: "/Users/u/site", RemoteDir: "/var/www", AutoStart: true}}}
	if err := s.Put(p); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(&Profile{Name: "nosave", Host: "h2", User: "u"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(s.Path())
	if bytes.Contains(raw, []byte(`"password":`)) || bytes.Contains(raw, []byte(`"passphrase":`)) {
		t.Fatalf("secret fields on disk:\n%s", raw)
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(s.Path()); st.Mode().Perm() != 0o600 {
			t.Fatalf("file mode %v, want 0600", st.Mode().Perm())
		}
	}
	s2, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.Profiles) != 2 || s2.Profiles[0].Name != "nosave" || s2.Profiles[1].Name != "prod" {
		t.Fatalf("profiles: %+v", s2.Profiles)
	}
	prod := s2.Get(p.ID)
	if prod == nil || !prod.SavePassword || len(prod.SyncRules) != 1 || prod.SyncRules[0].RemoteDir != "/var/www" {
		t.Fatalf("profile after reload: %+v", prod)
	}
	cfg := prod.Config("pw", "")
	if cfg.Password != "pw" || cfg.Protocol != remote.ProtoSFTP || cfg.AuthType != remote.AuthPassword {
		t.Fatalf("config %+v", cfg)
	}
	if err := s2.Delete(p.ID); err != nil || len(s2.Profiles) != 1 {
		t.Fatalf("delete: %v, %d left", err, len(s2.Profiles))
	}
}

// fastKDF keeps the tests quick; the format does not depend on the cost.
func fastKDF(t *testing.T) {
	old := defaultKDF
	defaultKDF = kdfParams{Time: 1, Memory: 8 * 1024, Threads: 1}
	t.Cleanup(func() { defaultKDF = old })
}

func TestMasterPassword(t *testing.T) {
	fastKDF(t)
	useDataDir(t)
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(&Profile{Name: "üretim-sunucusu", Host: "gizli.example.com", User: "deploy", SavePassword: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMasterPassword("Ana-Parola-İı"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(s.Path())
	for _, leak := range []string{"gizli.example.com", "deploy", "üretim"} {
		if bytes.Contains(raw, []byte(leak)) {
			t.Fatalf("%q readable in the encrypted file:\n%s", leak, raw)
		}
	}

	// Saving again keeps the file encrypted.
	if err := s.Put(&Profile{Name: "ikinci", Host: "h2", User: "u"}); err != nil {
		t.Fatal(err)
	}

	locked, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !locked.Locked() || !locked.HasMasterPassword() || len(locked.Profiles) != 0 {
		t.Fatalf("store not locked: locked=%v profiles=%d", locked.Locked(), len(locked.Profiles))
	}
	if err := locked.Save(); err == nil {
		t.Fatal("a locked store was saved (would wipe the profiles)")
	}
	if err := locked.Put(&Profile{Name: "x"}); !errors.Is(err, ErrLocked) {
		t.Fatalf("put on a locked store: %v", err)
	}
	if err := locked.Unlock("ana-parola-iı"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong password: err=%v", err)
	}
	if err := locked.Unlock("Ana-Parola-İı"); err != nil {
		t.Fatal(err)
	}
	if len(locked.Profiles) != 2 {
		t.Fatalf("profiles after unlock: %d", len(locked.Profiles))
	}
	var prod *Profile
	for _, p := range locked.Profiles {
		if p.Name == "üretim-sunucusu" {
			prod = p
		}
	}
	if prod == nil || prod.Host != "gizli.example.com" || !prod.SavePassword {
		t.Fatalf("profile after unlock: %+v", prod)
	}
	if !locked.CheckMasterPassword("Ana-Parola-İı") || locked.CheckMasterPassword("x") {
		t.Fatal("CheckMasterPassword")
	}

	// Changing the KDF settings in the file must not pass.
	raw, _ = os.ReadFile(s.Path())
	tampered := bytes.Replace(raw, []byte(`"time": 1`), []byte(`"time": 2`), 1)
	os.WriteFile(s.Path(), tampered, 0o600)
	t2, _ := Load()
	if err := t2.Unlock("Ana-Parola-İı"); err == nil {
		t.Fatal("tampered KDF settings accepted")
	}
	os.WriteFile(s.Path(), raw, 0o600)

	// Removing the master password writes the plain format again.
	if err := locked.RemoveMasterPassword(); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(s.Path())
	if !bytes.Contains(raw, []byte("gizli.example.com")) {
		t.Fatalf("unexpected plain file:\n%s", raw)
	}
	plain, _ := Load()
	if plain.Locked() || len(plain.Profiles) != 2 {
		t.Fatalf("plain store: locked=%v profiles=%d", plain.Locked(), len(plain.Profiles))
	}
}

func TestResetLocked(t *testing.T) {
	fastKDF(t)
	useDataDir(t)
	s, _ := Load()
	s.Put(&Profile{Name: "a", Host: "h", User: "u"})
	if err := s.SetMasterPassword("unutulan"); err != nil {
		t.Fatal(err)
	}
	locked, _ := Load()
	backup, err := locked.ResetLocked()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	if locked.Locked() || len(locked.Profiles) != 0 {
		t.Fatal("store still locked after reset")
	}
	if err := locked.Put(&Profile{Name: "yeni", Host: "h", User: "u"}); err != nil {
		t.Fatal(err)
	}
	// The old file can still be opened with the password.
	old, err := LoadFrom(backup)
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Unlock("unutulan"); err != nil || len(old.Profiles) != 1 {
		t.Fatalf("backup unlock: %v, %d profiles", err, len(old.Profiles))
	}
}

func TestDamagedFile(t *testing.T) {
	dir := useDataDir(t)
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("{bozuk"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load()
	if err == nil || s == nil || s.Locked() || len(s.Profiles) != 0 {
		t.Fatalf("damaged file: store=%v err=%v", s, err)
	}
}
