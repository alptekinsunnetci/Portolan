// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

// Package config keeps the saved connections in sessions.json in the data
// folder, optionally encrypted as a whole with a master password.
package config

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/alptekinsunnetci/Portolan/core/appinfo"
	"github.com/alptekinsunnetci/Portolan/core/i18n"
	"github.com/alptekinsunnetci/Portolan/core/remote"
	"github.com/alptekinsunnetci/Portolan/core/syncer"
)

// Profile is a saved connection. It never holds a password or key
// passphrase: the app keeps those in the macOS Keychain and passes them in
// when connecting. SavePassword only records that it does.
type Profile struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Protocol     string `json:"protocol,omitempty"` // empty means SFTP
	Host         string `json:"host"`
	Port         int    `json:"port"`
	User         string `json:"user"`
	AuthType     string `json:"authType"`
	SavePassword bool   `json:"savePassword"`
	KeyPath      string `json:"keyPath,omitempty"`
	LocalDir     string `json:"localDir,omitempty"`
	RemoteDir    string `json:"remoteDir,omitempty"`
	// Folder is where the connection is filed in the list: a path of folder
	// names joined with "/" ("Customers/ACME"); empty is the top level.
	Folder string `json:"folder,omitempty"`

	// Remote Desktop options (Protocol "rdp").
	//
	// RDPResolution is the desktop size as "WIDTHxHEIGHT"; empty means the
	// size of the app's window when connecting.
	RDPResolution string `json:"rdpResolution,omitempty"`
	// RDPFastGraphics trades colour depth for speed on slow links.
	RDPFastGraphics bool `json:"rdpFastGraphics,omitempty"`
	// RDPKeyboard is the Windows keyboard layout id as 8 hex digits
	// ("0000041F"); empty means the layout the Mac is using.
	RDPKeyboard string `json:"rdpKeyboard,omitempty"`

	SyncRules []syncer.Rule `json:"syncRules,omitempty"`
}

// Config returns the connection settings with the given secrets.
func (p *Profile) Config(password, passphrase string) remote.Config {
	proto := remote.NormalizeProtocol(p.Protocol)
	auth := p.AuthType
	if !remote.IsSSH(proto) || auth != remote.AuthKey {
		auth = remote.AuthPassword // keys are an SSH feature
	}
	cfg := remote.Config{
		Protocol:   proto,
		Host:       p.Host,
		Port:       p.Port,
		User:       p.User,
		AuthType:   auth,
		Password:   password,
		KeyPath:    p.KeyPath,
		Passphrase: passphrase,
	}
	if proto == remote.ProtoRDP {
		cfg.KeyPath, cfg.Passphrase = "", ""
		cfg.RDP.FastGraphics = p.RDPFastGraphics
		cfg.RDP.Width, cfg.RDP.Height, _ = ParseResolution(p.RDPResolution)
		cfg.RDP.KeyboardLayout, _ = ParseKeyboardLayout(p.RDPKeyboard)
	}
	return cfg
}

// ParseResolution reads a desktop size written "WIDTHxHEIGHT". An empty
// string gives 0, 0 and no error (the window size is used then).
func ParseResolution(s string) (w, h int, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, 0, nil
	}
	ws, hs, ok := strings.Cut(strings.ToLower(strings.ReplaceAll(s, "×", "x")), "x")
	if ok {
		w, err = strconv.Atoi(strings.TrimSpace(ws))
		if err == nil {
			h, err = strconv.Atoi(strings.TrimSpace(hs))
		}
	}
	if !ok || err != nil || w < remote.RDPMinWidth || h < remote.RDPMinHeight || w > remote.RDPMaxSide || h > remote.RDPMaxSide {
		return 0, 0, fmt.Errorf(i18n.T("Geçersiz ekran çözünürlüğü: %s (örnek: 1920x1080)"), s)
	}
	return w, h, nil
}

// ParseKeyboardLayout reads a Windows keyboard layout id written in hex
// ("0000041F" or "41F"). An empty string gives 0 (use the Mac's layout).
func ParseKeyboardLayout(s string) (uint32, error) {
	s = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "0x")
	if s == "" {
		return 0, nil
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil || v == 0 {
		return 0, fmt.Errorf(i18n.T("Geçersiz klavye düzeni: %s"), s)
	}
	return uint32(v), nil
}

// Clone returns a deep copy (the sync rules are not shared).
func (p *Profile) Clone() Profile {
	c := *p
	c.SyncRules = append([]syncer.Rule(nil), p.SyncRules...)
	return c
}

func (p *Profile) DisplayName() string {
	if p.Name != "" {
		return p.Name
	}
	return p.User + "@" + p.Host
}

// Store holds the saved profiles. It is not safe for concurrent use; the
// caller serialises access.
//
// Without a master password sessions.json is plain JSON (it holds no
// secrets). With one, the whole file (host names, user names, folders,
// sync rules) is sealed with AES-256-GCM under a key derived from the
// master password with Argon2id; the store then loads locked and Unlock must
// be called first.
type Store struct {
	path     string
	Profiles []*Profile
	// folders are the folders the user created, kept even while empty
	// (see Folders for every folder in use).
	folders []string

	sealed *sealedData // the encrypted contents while locked
	key    []byte      // master key while unlocked; nil without a master password
	salt   []byte
	kdf    kdfParams
}

type storeFile struct {
	Version   int         `json:"version"`
	Profiles  []*Profile  `json:"sessions,omitempty"`
	Folders   []string    `json:"folders,omitempty"`
	Encrypted *sealedData `json:"encrypted,omitempty"`
}

// FileName is the name of the store in the data folder.
const FileName = "sessions.json"

// Load reads the saved profiles from the data folder. A store protected by
// a master password is returned locked (Locked reports true) with no
// profiles. On a read error the returned store is empty but usable.
func Load() (*Store, error) {
	dir, err := appinfo.DataDir()
	if err != nil {
		return nil, err
	}
	return LoadFrom(filepath.Join(dir, FileName))
}

// LoadFrom reads the store kept at path.
func LoadFrom(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	var f storeFile
	if err := json.Unmarshal(data, &f); err != nil {
		return s, fmt.Errorf(i18n.T("%s okunamadı: %w"), s.path, err)
	}
	if f.Encrypted != nil {
		s.sealed = f.Encrypted
		return s, nil
	}
	s.setProfiles(f.Profiles)
	s.setFolders(f.Folders)
	return s, nil
}

// Path is the file the store is kept in.
func (s *Store) Path() string { return s.path }

func (s *Store) setProfiles(ps []*Profile) {
	kept := ps[:0]
	for _, p := range ps {
		if p == nil {
			continue
		}
		if p.ID == "" {
			p.ID = NewID()
		}
		p.Folder = NormalizeFolder(p.Folder)
		kept = append(kept, p)
	}
	s.Profiles = kept
	s.sort()
}

// Locked reports whether the store waits for its master password.
func (s *Store) Locked() bool { return s.sealed != nil }

// HasMasterPassword reports whether the store is protected by a master password.
func (s *Store) HasMasterPassword() bool { return s.sealed != nil || s.key != nil }

// Unlock decrypts a locked store. It returns ErrWrongPassword when the
// password does not open it.
func (s *Store) Unlock(password string) error {
	if s.sealed == nil {
		return nil
	}
	key, plain, err := s.sealed.open(password)
	if err != nil {
		return err
	}
	var f storeFile
	if err := json.Unmarshal(plain, &f); err != nil {
		return fmt.Errorf(i18n.T("%s okunamadı: %w"), s.path, err)
	}
	s.key, s.salt, s.kdf = key, s.sealed.Salt, s.sealed.params()
	s.sealed = nil
	s.setProfiles(f.Profiles)
	s.setFolders(f.Folders)
	return nil
}

// CheckMasterPassword reports whether password is the current master password.
func (s *Store) CheckMasterPassword(password string) bool {
	if s.key == nil {
		return false
	}
	return subtle.ConstantTimeCompare(deriveKey(password, s.salt, s.kdf), s.key) == 1
}

// SetMasterPassword protects the store with password (replacing an earlier
// one) and saves it.
func (s *Store) SetMasterPassword(password string) error {
	if s.Locked() {
		return ErrLocked
	}
	if password == "" {
		return errors.New(i18n.T("Ana parola boş olamaz."))
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	oldKey, oldSalt, oldKDF := s.key, s.salt, s.kdf
	s.kdf = defaultKDF
	s.salt = salt
	s.key = deriveKey(password, salt, s.kdf)
	if err := s.Save(); err != nil {
		s.key, s.salt, s.kdf = oldKey, oldSalt, oldKDF
		return err
	}
	return nil
}

// RemoveMasterPassword stores the profiles without a master password again.
func (s *Store) RemoveMasterPassword() error {
	if s.Locked() {
		return ErrLocked
	}
	oldKey := s.key
	s.key = nil
	if err := s.Save(); err != nil {
		s.key = oldKey
		return err
	}
	return nil
}

// ResetLocked gives up on a store whose master password is lost: the file
// is renamed to sessions.json.locked-<time> (so it can still be opened if
// the password turns up) and the store starts empty.
func (s *Store) ResetLocked() (string, error) {
	if !s.Locked() {
		return "", nil
	}
	backup := s.path + ".locked-" + time.Now().Format("20060102-150405")
	if err := os.Rename(s.path, backup); err != nil {
		return "", err
	}
	s.sealed, s.key = nil, nil
	s.Profiles = nil
	s.folders = nil
	return backup, nil
}

func (s *Store) sort() {
	sort.SliceStable(s.Profiles, func(i, j int) bool {
		return strings.ToLower(s.Profiles[i].DisplayName()) < strings.ToLower(s.Profiles[j].DisplayName())
	})
}

// ErrLocked is returned when a locked store is changed.
var ErrLocked = i18n.E("Kayıtlı bağlantılar kilitli; önce ana parolayı girin.")

// Save writes the store (mode 0600), sealed when a master password is set.
func (s *Store) Save() error {
	if s.Locked() {
		// Writing now would replace the encrypted profiles with an empty list.
		return ErrLocked
	}
	data, err := json.MarshalIndent(storeFile{Version: 1, Profiles: s.Profiles, Folders: s.folders}, "", "  ")
	if err != nil {
		return err
	}
	if s.key != nil {
		sealed, err := seal(s.key, s.salt, s.kdf, data)
		if err != nil {
			return err
		}
		if data, err = json.MarshalIndent(storeFile{Version: 2, Encrypted: sealed}, "", "  "); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	_ = os.Chmod(tmp, 0o600) // a leftover temporary file may have kept other bits
	if err := os.Rename(tmp, s.path); err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	return nil
}

// Get returns the profile with id, or nil.
func (s *Store) Get(id string) *Profile {
	if id == "" {
		return nil
	}
	for _, p := range s.Profiles {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// Put inserts or replaces a profile (matched by ID) and saves.
func (s *Store) Put(p *Profile) error {
	if s.Locked() {
		return ErrLocked
	}
	if p.ID == "" {
		p.ID = NewID()
	}
	p.Folder = NormalizeFolder(p.Folder)
	if p.Folder != "" {
		if err := checkFolder(p.Folder); err != nil {
			return err
		}
	}
	s.addFolder(p.Folder)
	replaced := false
	for i, old := range s.Profiles {
		if old.ID == p.ID {
			s.Profiles[i] = p
			replaced = true
			break
		}
	}
	if !replaced {
		s.Profiles = append(s.Profiles, p)
	}
	s.sort()
	return s.Save()
}

// Delete removes the profile with id and saves.
func (s *Store) Delete(id string) error {
	if s.Locked() {
		return ErrLocked
	}
	for i, p := range s.Profiles {
		if p.ID == id {
			s.Profiles = append(s.Profiles[:i], s.Profiles[i+1:]...)
			break
		}
	}
	return s.Save()
}

// NewID returns a random identifier for profiles and sync rules.
func NewID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}
