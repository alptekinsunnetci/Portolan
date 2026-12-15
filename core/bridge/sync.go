// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"encoding/json"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/alptekinsunnetci/macSFTPClient/core/config"
	"github.com/alptekinsunnetci/macSFTPClient/core/humanize"
	"github.com/alptekinsunnetci/macSFTPClient/core/syncer"
)

// syncInterval is how often running rules are checked for a new status.
const syncInterval = 500 * time.Millisecond

func (s *session) wakeSync() {
	select {
	case s.syncWake <- struct{}{}:
	default:
	}
}

// syncLoop sends the status of the session's rules whenever it changes,
// at most every syncInterval while rules run.
func (s *session) syncLoop() {
	tick := time.NewTicker(syncInterval)
	defer tick.Stop()
	var last []byte
	var lastSent time.Time
	sent := map[string]int64{}
	for {
		var tickC <-chan time.Time
		if s.anySyncerAlive() {
			tickC = tick.C
		}
		select {
		case <-s.ctx.Done():
			return
		case <-s.syncWake:
		case <-tickC:
		}
		if wait := transferInterval - time.Since(lastSent); wait > 0 {
			t := time.NewTimer(wait)
			select {
			case <-s.ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
		}
		s.announceSyncChanges(sent)
		rules := s.ruleStatuses()
		key, _ := json.Marshal(rules)
		if string(key) == string(last) {
			continue
		}
		last = key
		lastSent = time.Now()
		s.c.emit(Event{Type: EventSync, SessionID: s.id, Rules: rules})
	}
}

// announceSyncChanges sends remoteChanged with the remote folder of every
// rule that sent or deleted something since the last call, so that the app
// can refresh a remote listing showing that folder or one below it. seen
// holds the counts of the last call by rule ID.
func (s *session) announceSyncChanges(seen map[string]int64) {
	for _, r := range s.rules() {
		s.syncMu.Lock()
		sy := s.syncers[r.ID]
		s.syncMu.Unlock()
		if sy == nil {
			continue
		}
		st := sy.Status()
		n := st.Files + st.Deleted
		if n > seen[r.ID] {
			s.c.emit(Event{Type: EventRemoteChanged, SessionID: s.id, Path: s.remotePath(r.RemoteDir)})
		}
		seen[r.ID] = n
	}
}

func (s *session) anySyncerAlive() bool {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	for _, sy := range s.syncers {
		select {
		case <-sy.Done():
		default:
			return true
		}
	}
	return false
}

func (s *session) rules() []syncer.Rule {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]syncer.Rule(nil), s.profile.SyncRules...)
}

func (s *session) rule(id string) (syncer.Rule, bool) {
	for _, r := range s.rules() {
		if r.ID == id {
			return r, true
		}
	}
	return syncer.Rule{}, false
}

func (s *session) ruleStatuses() []RuleStatus {
	rules := s.rules()
	out := make([]RuleStatus, 0, len(rules))
	for _, r := range rules {
		out = append(out, s.ruleStatus(r))
	}
	return out
}

func (s *session) ruleStatus(r syncer.Rule) RuleStatus {
	s.syncMu.Lock()
	sy := s.syncers[r.ID]
	s.syncMu.Unlock()
	var st syncer.Status
	running := false
	if sy != nil {
		st, running = sy.Status(), sy.Running()
	}
	return ruleStatusOf(r, st, running)
}

func displayRemote(dir string) string {
	if strings.TrimSpace(dir) == "" || dir == "." {
		return T("(giriş klasörü)")
	}
	return dir
}

// ruleStatusOf builds the texts of netio.winSftpClient's sync table.
func ruleStatusOf(r syncer.Rule, st syncer.Status, running bool) RuleStatus {
	out := RuleStatus{Rule: ruleOut(r), Running: running, Detail: ""}
	if !running {
		if st.State == syncer.StateError {
			out.State, out.StateText = SyncError, T("Hata")
		} else {
			out.State, out.StateText = SyncStopped, T("Durduruldu")
		}
	} else {
		switch st.State {
		case syncer.StateWaiting:
			out.State, out.StateText = SyncWaiting, T("Bağlantı bekleniyor")
		case syncer.StateScanning:
			out.State, out.StateText = SyncScanning, T("Karşılaştırılıyor")
		case syncer.StateBusy:
			out.State, out.StateText = SyncBusy, T("Gönderiliyor")
		case syncer.StateIdle:
			out.State, out.StateText = SyncIdle, T("Güncel · izleniyor")
			if st.Pending > 0 {
				out.StateText = T("İzleniyor (bekleyen var)")
			}
		case syncer.StateError:
			out.State, out.StateText = SyncError, T("Hata")
		default:
			out.State, out.StateText = SyncScanning, T("Başlatılıyor")
		}
	}
	if r.DeleteRemote {
		out.DeletionsText = T("Sunucuda da silinir")
	} else {
		out.DeletionsText = T("Sunucuda kalır")
	}
	out.LastSyncText = "—"
	if !st.LastSync.IsZero() {
		out.LastSyncText = st.LastSync.Format("15:04:05")
	}
	switch {
	case st.Files == 0 && st.Deleted == 0:
		out.SentText = "—"
	case st.Deleted > 0:
		out.SentText = Tf("%d dosya · %s · %d silindi", st.Files, humanize.Size(st.Bytes), st.Deleted)
	default:
		out.SentText = Tf("%d dosya · %s", st.Files, humanize.Size(st.Bytes))
	}
	switch {
	case !running && st.State != syncer.StateError:
		if r.AutoStart {
			out.Detail = T("Bağlantı açılınca kendiliğinden başlar")
		} else {
			out.Detail = T("Başlatmak için \"Başlat\"a tıklayın")
		}
	case st.State == syncer.StateBusy:
		out.Detail = Tf("Gönderiliyor: %s", st.Detail)
	case st.State == syncer.StateScanning, st.State == syncer.StateError:
		out.Detail = st.Detail
	case st.State == syncer.StateWaiting:
		out.Detail = T("Bağlantı kurulunca kaldığı yerden devam eder")
	default:
		var parts []string
		if st.Pending > 0 {
			parts = append(parts, Tf("%d öğe yeniden denenecek", st.Pending))
		}
		if st.Errors > 0 {
			parts = append(parts, Tf("%d hata (ayrıntılar Günlük sekmesinde)", st.Errors))
		}
		if !r.AutoStart {
			parts = append(parts, T("elle başlatılır"))
		}
		out.Detail = strings.Join(parts, " · ")
	}
	return out
}

// ---------------------------------------------------------------- running

func (s *session) startAutoSyncs() {
	for _, r := range s.rules() {
		if r.AutoStart {
			if err := s.startSync(r.ID); err != nil {
				s.logf("%s %s", r.LogTag(), err.Error())
			}
		}
	}
}

// startSync runs rule id of this session.
func (s *session) startSync(id string) error {
	r, ok := s.rule(id)
	if !ok {
		return newError(ErrCodeNotFound, T("Eşitleme kuralı bulunamadı."))
	}
	s.syncMu.Lock()
	if sy := s.syncers[id]; sy != nil && sy.Running() {
		s.syncMu.Unlock()
		return nil
	}
	s.syncMu.Unlock()
	if other := s.c.sessionSyncing(id); other != nil && other != s {
		return newError(ErrCodeGeneric, Tf("Bu eşitleme kuralı \"%s\" sekmesinde zaten çalışıyor.", other.title()))
	}
	s.logf(T("%s Başlatıldı: %s → %s"), r.LogTag(), r.LocalDir, displayRemote(r.RemoteDir))
	sy := syncer.New(r, s.remote, s.logf)
	s.syncMu.Lock()
	if s.ctx.Err() != nil {
		s.syncMu.Unlock()
		return errCanceled()
	}
	s.syncers[id] = sy
	s.syncMu.Unlock()
	sy.Start()
	s.wakeSync()
	return nil
}

func (s *session) stopSync(id string) {
	s.syncMu.Lock()
	sy := s.syncers[id]
	s.syncMu.Unlock()
	if sy != nil && sy.Running() {
		sy.Stop()
		s.logf(T("%s Durduruldu"), sy.Rule.LogTag())
	}
	s.wakeSync()
}

func (s *session) stopAllSyncers() {
	s.syncMu.Lock()
	all := s.syncers
	s.syncers = map[string]*syncer.Syncer{}
	s.syncMu.Unlock()
	for _, sy := range all {
		sy.Stop()
	}
}

func (s *session) kickSyncers() {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	for _, sy := range s.syncers {
		sy.Kick(false)
	}
}

func (s *session) syncRunning(id string) bool {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	sy := s.syncers[id]
	return sy != nil && sy.Running()
}

// setRules replaces the session's rules (after the profile was saved):
// running rules that were removed stop, changed ones restart.
func (s *session) setRules(rules []syncer.Rule) {
	s.mu.Lock()
	s.profile.SyncRules = append([]syncer.Rule(nil), rules...)
	s.mu.Unlock()
	s.syncMu.Lock()
	var restart []string
	for id, sy := range s.syncers {
		i := slices.IndexFunc(rules, func(r syncer.Rule) bool { return r.ID == id })
		switch {
		case i < 0:
			sy.Stop()
			delete(s.syncers, id)
		case rules[i] != sy.Rule:
			if sy.Running() {
				restart = append(restart, id)
			}
			sy.Stop()
			delete(s.syncers, id)
		}
	}
	s.syncMu.Unlock()
	for _, id := range restart {
		if err := s.startSync(id); err != nil {
			s.logf("%s", err.Error())
		}
	}
	s.wakeSync()
}

// sessionSyncing returns the session that runs rule id, if any.
func (c *Core) sessionSyncing(id string) *session {
	for _, s := range c.allSessions() {
		if s.syncRunning(id) {
			return s
		}
	}
	return nil
}

// ---------------------------------------------------------------- methods

// checkRule validates a rule like the rule dialog of netio.winSftpClient.
func checkRule(r syncer.Rule) error {
	if st, err := os.Stat(r.LocalDir); r.LocalDir == "" || err != nil || !st.IsDir() {
		return newError(ErrCodeInvalid, T("Bilgisayarda var olan bir klasör seçin."))
	}
	if r.RemoteDir == "" {
		return newError(ErrCodeInvalid, T("Sunucudaki klasörü yazın (ör. /var/www/site). Klasör yoksa oluşturulur."))
	}
	if r.DeleteRemote && (path.Clean(r.RemoteDir) == "/" || r.RemoteDir == "." || r.RemoteDir == "~") {
		return newError(ErrCodeInvalid, T("Silmeleri de yansıtan bir eşitleme, sunucunun kök ya da giriş klasörüne yapılamaz: oradaki başka her şey silinirdi.\n\nBir alt klasör yazın."))
	}
	return nil
}

// ruleTarget finds the profile (and the session, if given) a rule method
// works on.
func (c *Core) ruleTarget(profileID, sessionID string) (string, *session, error) {
	var s *session
	if sessionID != "" {
		var err error
		if s, err = c.session(sessionID); err != nil {
			return "", nil, err
		}
		if profileID == "" {
			profileID = s.profileID()
		}
	}
	if profileID == "" {
		return "", nil, newError(ErrCodeInvalid, Tf("Geçersiz parametreler: %v", "profileId"))
	}
	return profileID, s, nil
}

// updateStoredRules changes the rules of a saved profile. It reports false
// when there is no such profile.
func (c *Core) updateStoredRules(profileID string, change func([]syncer.Rule) []syncer.Rule) (bool, error) {
	c.storeMu.Lock()
	defer c.storeMu.Unlock()
	if c.store.Locked() {
		return false, errLocked()
	}
	p := c.store.Get(profileID)
	if p == nil {
		return false, nil
	}
	old := p.SyncRules
	p.SyncRules = change(append([]syncer.Rule(nil), old...))
	if err := c.store.Save(); err != nil {
		p.SyncRules = old
		return true, storeError(err)
	}
	return true, nil
}

func upsertRule(rules []syncer.Rule, r syncer.Rule) []syncer.Rule {
	if i := slices.IndexFunc(rules, func(x syncer.Rule) bool { return x.ID == r.ID }); i >= 0 {
		rules[i] = r
		return rules
	}
	return append(rules, r)
}

func removeRule(rules []syncer.Rule, id string) []syncer.Rule {
	return slices.DeleteFunc(rules, func(x syncer.Rule) bool { return x.ID == id })
}

func (c *Core) syncList(p SessionParams) (any, error) {
	s, err := c.session(p.SessionID)
	if err != nil {
		return nil, err
	}
	return s.ruleStatuses(), nil
}

func (c *Core) syncSave(p SyncSaveParams) (any, error) {
	profileID, s, err := c.ruleTarget(p.ProfileID, p.SessionID)
	if err != nil {
		return nil, err
	}
	r := ruleIn(p.Rule)
	if err := checkRule(r); err != nil {
		return nil, err
	}
	if r.ID == "" {
		r.ID = config.NewID()
	}
	stored, err := c.updateStoredRules(profileID, func(rules []syncer.Rule) []syncer.Rule { return upsertRule(rules, r) })
	if err != nil {
		return nil, err
	}
	if !stored {
		if s == nil {
			return nil, newError(ErrCodeNotFound, T("Kayıtlı bağlantı bulunamadı."))
		}
		s.logf("%s", T("Not: Bu bağlantı kayıtlı olmadığından eşitleme kuralları yalnızca bu oturum boyunca geçerli."))
	}
	// Every open session of the profile gets the new rule; where it runs,
	// it restarts with the new settings.
	for _, x := range c.allSessions() {
		if x.profileID() == profileID {
			x.setRules(upsertRule(x.rules(), r))
		}
	}
	if p.Start {
		if s == nil {
			return nil, newError(ErrCodeInvalid, Tf("Geçersiz parametreler: %v", "sessionId"))
		}
		if err := s.startSync(r.ID); err != nil {
			return nil, err
		}
	}
	if s != nil {
		return s.ruleStatus(r), nil
	}
	return ruleStatusOf(r, syncer.Status{}, false), nil
}

func (c *Core) syncRemove(p SyncRuleParams) (any, error) {
	profileID, s, err := c.ruleTarget(p.ProfileID, p.SessionID)
	if err != nil {
		return nil, err
	}
	stored, err := c.updateStoredRules(profileID, func(rules []syncer.Rule) []syncer.Rule { return removeRule(rules, p.RuleID) })
	if err != nil {
		return nil, err
	}
	found := stored
	for _, x := range c.allSessions() {
		if x.profileID() == profileID {
			if _, ok := x.rule(p.RuleID); ok {
				found = true
			}
			x.setRules(removeRule(x.rules(), p.RuleID))
		}
	}
	if !found && s == nil {
		return nil, newError(ErrCodeNotFound, T("Kayıtlı bağlantı bulunamadı."))
	}
	return nil, nil
}

func (c *Core) syncStart(p SyncRuleParams) (any, error) {
	s, err := c.session(p.SessionID)
	if err != nil {
		return nil, err
	}
	return nil, s.startSync(p.RuleID)
}

func (c *Core) syncStop(p SyncRuleParams) (any, error) {
	if p.SessionID == "" {
		for _, s := range c.allSessions() {
			s.stopSync(p.RuleID)
		}
		return nil, nil
	}
	s, err := c.session(p.SessionID)
	if err != nil {
		return nil, err
	}
	if _, ok := s.rule(p.RuleID); !ok {
		return nil, newError(ErrCodeNotFound, T("Eşitleme kuralı bulunamadı."))
	}
	s.stopSync(p.RuleID)
	return nil, nil
}

func (c *Core) syncNow(p SyncRuleParams) (any, error) {
	s, err := c.session(p.SessionID)
	if err != nil {
		return nil, err
	}
	r, ok := s.rule(p.RuleID)
	if !ok {
		return nil, newError(ErrCodeNotFound, T("Eşitleme kuralı bulunamadı."))
	}
	s.syncMu.Lock()
	sy := s.syncers[r.ID]
	s.syncMu.Unlock()
	if sy != nil && sy.Running() {
		sy.Kick(true)
		s.logf(T("%s Baştan karşılaştırma istendi"), r.LogTag())
		return nil, nil
	}
	return nil, s.startSync(r.ID)
}
