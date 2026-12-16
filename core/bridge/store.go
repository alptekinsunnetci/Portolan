// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/alptekinsunnetci/Portolan/core/config"
	"github.com/alptekinsunnetci/Portolan/core/remote"
	"github.com/alptekinsunnetci/Portolan/core/syncer"
)

// ---------------------------------------------------------------- store

func (c *Core) storeStatus() StoreStatus {
	c.storeMu.Lock()
	defer c.storeMu.Unlock()
	return StoreStatus{Locked: c.store.Locked(), HasMasterPassword: c.store.HasMasterPassword()}
}

func (c *Core) storeStatusMethod(noParams) (any, error) { return c.storeStatus(), nil }

func errLocked() *Error { return newError(ErrCodeLocked, config.ErrLocked.Error()) }

// storeError maps errors of the config package.
func storeError(err error) error {
	switch {
	case errors.Is(err, config.ErrLocked):
		return errLocked()
	case errors.Is(err, config.ErrWrongPassword):
		return newError(ErrCodeWrongPassword, err.Error())
	case errors.Is(err, config.ErrFolderInvalid), errors.Is(err, config.ErrFolderInsideItself):
		return newError(ErrCodeInvalid, err.Error())
	}
	return err
}

func (c *Core) storeUnlock(p UnlockParams) (any, error) {
	c.storeMu.Lock()
	err := c.store.Unlock(p.Password)
	c.storeMu.Unlock()
	if err != nil {
		return nil, storeError(err)
	}
	return c.storeStatus(), nil
}

func (c *Core) storeResetLocked(noParams) (any, error) {
	c.storeMu.Lock()
	backup, err := c.store.ResetLocked()
	c.storeMu.Unlock()
	if err != nil {
		return nil, storeError(err)
	}
	return ResetResult{BackupPath: backup}, nil
}

func checkNewMaster(pw string) error {
	if utf8.RuneCountInString(pw) < MinMasterPassword {
		return newError(ErrCodeInvalid, Tf("Ana parola en az %d karakter olmalı.", MinMasterPassword))
	}
	return nil
}

func (c *Core) storeSetMaster(p MasterPasswordParams) (any, error) {
	if err := checkNewMaster(p.New); err != nil {
		return nil, err
	}
	c.storeMu.Lock()
	var err error
	switch {
	case c.store.Locked():
		err = errLocked()
	case c.store.HasMasterPassword():
		// Replacing it needs the current one: store.changeMasterPassword.
		err = newError(ErrCodeInvalid, T("Ana parola zaten belirlenmiş; değiştirmek için geçerli ana parolayı girin."))
	default:
		err = storeError(c.store.SetMasterPassword(p.New))
	}
	c.storeMu.Unlock()
	if err != nil {
		return nil, err
	}
	return c.storeStatus(), nil
}

func (c *Core) storeChangeMaster(p MasterPasswordParams) (any, error) {
	if err := checkNewMaster(p.New); err != nil {
		return nil, err
	}
	c.storeMu.Lock()
	var err error
	switch {
	case c.store.Locked():
		err = errLocked()
	case !c.store.CheckMasterPassword(p.Current):
		err = newError(ErrCodeWrongPassword, T("Geçerli ana parola yanlış."))
	default:
		err = storeError(c.store.SetMasterPassword(p.New))
	}
	c.storeMu.Unlock()
	if err != nil {
		return nil, err
	}
	return c.storeStatus(), nil
}

func (c *Core) storeRemoveMaster(p MasterPasswordParams) (any, error) {
	c.storeMu.Lock()
	var err error
	switch {
	case c.store.Locked():
		err = errLocked()
	case !c.store.HasMasterPassword():
	case !c.store.CheckMasterPassword(p.Current):
		err = newError(ErrCodeWrongPassword, T("Geçerli ana parola yanlış."))
	default:
		err = storeError(c.store.RemoveMasterPassword())
	}
	c.storeMu.Unlock()
	if err != nil {
		return nil, err
	}
	return c.storeStatus(), nil
}

// ---------------------------------------------------------------- profiles

func protocolOf(p *config.Profile) string { return remote.NormalizeProtocol(p.Protocol) }

func rulesOut(rules []syncer.Rule) []SyncRule {
	out := make([]SyncRule, 0, len(rules))
	for _, r := range rules {
		out = append(out, ruleOut(r))
	}
	return out
}

func ruleOut(r syncer.Rule) SyncRule {
	return SyncRule{ID: r.ID, LocalDir: r.LocalDir, RemoteDir: r.RemoteDir, DeleteRemote: r.DeleteRemote,
		Excludes: r.Excludes, AutoStart: r.AutoStart}
}

func ruleIn(r SyncRule) syncer.Rule {
	return syncer.Rule{ID: r.ID, LocalDir: strings.TrimSpace(r.LocalDir), RemoteDir: strings.TrimSpace(r.RemoteDir),
		DeleteRemote: r.DeleteRemote, Excludes: strings.TrimSpace(r.Excludes), AutoStart: r.AutoStart}
}

// profileOut converts a saved profile for Swift, with the label and the
// subtitle filled in.
func profileOut(p *config.Profile) Profile {
	proto := protocolOf(p)
	auth := AuthPassword
	if remote.IsSSH(proto) && p.AuthType == AuthKey {
		auth = AuthKey
	}
	sub := p.User + "@" + p.Host
	if p.Port != 0 && p.Port != remote.DefaultPort(proto) {
		sub = p.User + "@" + net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	}
	if n := len(p.SyncRules); n > 0 {
		sub += "  ·  " + Tf("%d eşitleme", n)
	}
	return Profile{
		ID:           p.ID,
		Name:         p.DisplayName(),
		Protocol:     proto,
		Host:         p.Host,
		Port:         p.Port,
		User:         p.User,
		AuthType:     auth,
		KeyPath:      p.KeyPath,
		SavePassword: p.SavePassword,
		LocalDir:     p.LocalDir,
		RemoteDir:    p.RemoteDir,
		SyncRules:    rulesOut(p.SyncRules),
		Folder:       p.Folder,

		RDPResolution:   p.RDPResolution,
		RDPFastGraphics: p.RDPFastGraphics,
		RDPKeyboard:     p.RDPKeyboard,

		ProtocolLabel: remote.ProtocolLabel(proto),
		Subtitle:      sub,
	}
}

// profileIn checks and normalises a profile from Swift, the way the
// connection dialog of netio.winSftpClient does.
func profileIn(in Profile) (config.Profile, error) {
	proto := remote.NormalizeProtocol(in.Protocol)
	host := strings.TrimSpace(in.Host)
	port := in.Port
	// Accept "host:port" and URLs such as ftp://user@host:21/path.
	if i := strings.Index(host, "://"); i >= 0 {
		host = host[i+3:]
		if j := strings.IndexAny(host, "/?"); j >= 0 {
			host = host[:j]
		}
		if k := strings.LastIndex(host, "@"); k >= 0 {
			host = host[k+1:]
		}
	}
	if h, pt, err := net.SplitHostPort(host); err == nil {
		if n, err := strconv.Atoi(pt); err == nil && n > 0 && n < 65536 {
			host, port = h, n
		}
	}
	host = strings.Trim(host, "[]")
	user := strings.TrimSpace(in.User)
	isKey := remote.IsSSH(proto) && in.AuthType == AuthKey
	keyPath := strings.TrimSpace(in.KeyPath)
	switch {
	case host == "":
		return config.Profile{}, newError(ErrCodeInvalid, T("Sunucu adresi girin."))
	case user == "" && proto == remote.ProtoRDP:
		return config.Profile{}, newError(ErrCodeInvalid, T("Kullanıcı adı girin (bir etki alanı hesabı için: ETKİALANI\\kullanıcı)."))
	case user == "":
		return config.Profile{}, newError(ErrCodeInvalid, T("Kullanıcı adı girin (anonim FTP için: anonymous)."))
	case isKey && keyPath == "":
		return config.Profile{}, newError(ErrCodeInvalid, T("Özel anahtar dosyasını seçin."))
	case port < 0 || port > 65535:
		return config.Profile{}, newError(ErrCodeInvalid, T("Port 1 ile 65535 arasında olmalı."))
	}
	auth := remote.AuthPassword
	if isKey {
		auth = remote.AuthKey
	} else {
		keyPath = ""
	}
	if port == remote.DefaultPort(proto) {
		port = 0
	}
	p := config.Profile{
		ID:           strings.TrimSpace(in.ID),
		Name:         strings.TrimSpace(in.Name),
		Protocol:     proto,
		Host:         host,
		Port:         port,
		User:         user,
		AuthType:     auth,
		SavePassword: in.SavePassword,
		KeyPath:      keyPath,
		LocalDir:     strings.TrimSpace(in.LocalDir),
		RemoteDir:    strings.TrimSpace(in.RemoteDir),
		Folder:       config.NormalizeFolder(in.Folder),
	}
	if p.Folder != "" && !config.ValidFolder(p.Folder) {
		return config.Profile{}, newError(ErrCodeInvalid, config.ErrFolderInvalid.Error())
	}
	if proto == remote.ProtoRDP {
		if _, _, err := config.ParseResolution(in.RDPResolution); err != nil {
			return config.Profile{}, newError(ErrCodeInvalid, err.Error())
		}
		klid, err := config.ParseKeyboardLayout(in.RDPKeyboard)
		if err != nil {
			return config.Profile{}, newError(ErrCodeInvalid, err.Error())
		}
		p.RDPResolution = strings.ReplaceAll(strings.ToLower(strings.Join(strings.Fields(in.RDPResolution), "")), "×", "x")
		p.RDPFastGraphics = in.RDPFastGraphics
		if klid != 0 {
			p.RDPKeyboard = fmt.Sprintf("%08X", klid)
		}
	}
	if proto == remote.ProtoSSH || proto == remote.ProtoRDP {
		// A terminal or desktop connection has no file panes and nothing to sync.
		p.LocalDir, p.RemoteDir = "", ""
		p.SyncRules = nil
	} else if in.SyncRules != nil {
		p.SyncRules = make([]syncer.Rule, 0, len(in.SyncRules))
		for _, r := range in.SyncRules {
			rule := ruleIn(r)
			if rule.ID == "" {
				rule.ID = config.NewID()
			}
			p.SyncRules = append(p.SyncRules, rule)
		}
	}
	return p, nil
}

func (c *Core) profilesList(noParams) (any, error) {
	c.storeMu.Lock()
	defer c.storeMu.Unlock()
	if c.store.Locked() {
		return nil, errLocked()
	}
	out := make([]Profile, 0, len(c.store.Profiles))
	for _, p := range c.store.Profiles {
		out = append(out, profileOut(p))
	}
	return out, nil
}

// profile returns a copy of the saved profile id.
func (c *Core) profile(id string) (config.Profile, error) {
	c.storeMu.Lock()
	defer c.storeMu.Unlock()
	if c.store.Locked() {
		return config.Profile{}, errLocked()
	}
	p := c.store.Get(id)
	if p == nil {
		return config.Profile{}, newError(ErrCodeNotFound, T("Kayıtlı bağlantı bulunamadı."))
	}
	return p.Clone(), nil
}

func (c *Core) profilesSave(params ProfileParams) (any, error) {
	p, err := profileIn(params.Profile)
	if err != nil {
		return nil, err
	}
	c.storeMu.Lock()
	if c.store.Locked() {
		c.storeMu.Unlock()
		return nil, errLocked()
	}
	if old := c.store.Get(p.ID); old != nil && params.Profile.SyncRules == nil && remote.HasFiles(p.Protocol) {
		p.SyncRules = append([]syncer.Rule(nil), old.SyncRules...)
	}
	stored := p.Clone()
	if err := c.store.Put(&stored); err != nil {
		c.storeMu.Unlock()
		return nil, storeError(err)
	}
	out := profileOut(&stored)
	saved := stored.Clone()
	c.storeMu.Unlock()

	// Open sessions of this profile follow the new sync rules.
	for _, s := range c.allSessions() {
		if s.profileID() == saved.ID {
			s.setRules(saved.SyncRules)
		}
	}
	return out, nil
}

func (c *Core) profilesDelete(p IDParams) (any, error) {
	c.storeMu.Lock()
	defer c.storeMu.Unlock()
	if c.store.Locked() {
		return nil, errLocked()
	}
	if c.store.Get(p.ID) == nil {
		return nil, newError(ErrCodeNotFound, T("Kayıtlı bağlantı bulunamadı."))
	}
	// Open sessions keep running with their copy of the profile.
	if err := c.store.Delete(p.ID); err != nil {
		return nil, storeError(err)
	}
	return nil, nil
}

func (c *Core) profilesMove(p MoveProfilesParams) (any, error) {
	c.storeMu.Lock()
	defer c.storeMu.Unlock()
	if c.store.Locked() {
		return nil, errLocked()
	}
	if err := c.store.MoveProfiles(p.IDs, p.Folder); err != nil {
		if errors.Is(err, config.ErrProfileNotFound) {
			return nil, newError(ErrCodeNotFound, err.Error())
		}
		return nil, storeError(err)
	}
	return nil, nil
}

// ---------------------------------------------------------------- folders

func (c *Core) foldersList(noParams) (any, error) {
	c.storeMu.Lock()
	defer c.storeMu.Unlock()
	if c.store.Locked() {
		return nil, errLocked()
	}
	return c.store.Folders(), nil
}

func (c *Core) folderCreate(p FolderParams) (any, error) {
	c.storeMu.Lock()
	defer c.storeMu.Unlock()
	return nil, storeError(c.store.CreateFolder(p.Path))
}

func (c *Core) folderRename(p FolderRenameParams) (any, error) {
	c.storeMu.Lock()
	defer c.storeMu.Unlock()
	if c.store.Locked() {
		return nil, errLocked()
	}
	if !slices.Contains(c.store.Folders(), config.NormalizeFolder(p.From)) {
		return nil, newError(ErrCodeNotFound, T("Klasör bulunamadı."))
	}
	return nil, storeError(c.store.RenameFolder(p.From, p.To))
}

func (c *Core) folderDelete(p FolderParams) (any, error) {
	c.storeMu.Lock()
	defer c.storeMu.Unlock()
	if c.store.Locked() {
		return nil, errLocked()
	}
	if !slices.Contains(c.store.Folders(), config.NormalizeFolder(p.Path)) {
		return nil, newError(ErrCodeNotFound, T("Klasör bulunamadı."))
	}
	return nil, storeError(c.store.DeleteFolder(p.Path))
}
