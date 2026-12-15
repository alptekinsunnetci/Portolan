// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/alptekinsunnetci/macSFTPClient/core/humanize"
	"github.com/alptekinsunnetci/macSFTPClient/core/remote"
)

// pendingPrompt waits for prompt.answer.
type pendingPrompt struct {
	sessionID string
	answer    chan AnswerParams // buffered: answering never blocks
}

func newID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ask sends a prompt event and waits for its answer. It returns false when
// ctx ends first (the session closed or the attempt was canceled); Swift is
// then told to close its dialog.
func (s *session) ask(ctx context.Context, p Prompt) (AnswerParams, bool) {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()
	if ctx.Err() != nil {
		return AnswerParams{}, false
	}
	p.ID = newID()
	p.SessionID = s.id
	pp := &pendingPrompt{sessionID: s.id, answer: make(chan AnswerParams, 1)}
	s.c.mu.Lock()
	s.c.prompts[p.ID] = pp
	s.c.mu.Unlock()
	s.c.emit(Event{Type: EventPrompt, SessionID: s.id, Prompt: &p})

	remove := func() {
		s.c.mu.Lock()
		delete(s.c.prompts, p.ID)
		s.c.mu.Unlock()
	}
	select {
	case a := <-pp.answer:
		remove()
		return a, true
	case <-ctx.Done():
		remove()
		s.c.emit(Event{Type: EventPromptClosed, SessionID: s.id, PromptID: p.ID})
		return AnswerParams{}, false
	}
}

func (c *Core) promptAnswer(p AnswerParams) (any, error) {
	c.mu.Lock()
	pp := c.prompts[p.PromptID]
	delete(c.prompts, p.PromptID)
	c.mu.Unlock()
	if pp == nil {
		return nil, newError(ErrCodeNotFound, T("Bu soru artık geçerli değil."))
	}
	select {
	case pp.answer <- p:
	default:
	}
	return nil, nil
}

// askHostKey asks whether to trust a server key (texts of
// netio.winSftpClient's confirmHostKey).
func (s *session) askHostKey(ctx context.Context, a *connAttempt, info remote.HostKeyInfo) bool {
	p := Prompt{Kind: PromptHostKey, Dangerous: info.Changed}
	if info.Changed {
		p.Title = T("Sunucu anahtarı değişti")
		p.Message = Tf("UYARI: %s sunucusunun anahtarı DEĞİŞMİŞ!\n\n"+
			"Sunucu yeniden kurulmuş olabilir; ancak biri bağlantınızı ele geçirmeye de çalışıyor olabilir (ortadaki adam saldırısı).\n\n"+
			"Yeni anahtar türü: %s\nYeni parmak izi: %s\n\n"+
			"Değişikliğin nedenini bilmiyorsanız bağlanmayın ve sunucu yöneticinize danışın.\n\n"+
			"Yeni anahtara güvenilip kaydedilsin mi?", info.Host, info.KeyType, info.Fingerprint)
	} else {
		p.Title = T("Bilinmeyen sunucu")
		p.Message = Tf("%s sunucusuna ilk kez bağlanıyorsunuz; sunucunun kimliği henüz doğrulanmadı.\n\n"+
			"Anahtar türü: %s\nParmak izi: %s\n\n"+
			"Parmak izini sunucu yöneticinizden doğrulayabilirsiniz.\n\n"+
			"Bu sunucuya güvenip anahtarı kaydetmek istiyor musunuz?", info.Host, info.KeyType, info.Fingerprint)
	}
	ans, ok := s.ask(ctx, p)
	if !ok {
		return false
	}
	if !ans.Accept {
		a.hostKeyRejected.Store(true)
		return false
	}
	s.logf(T("Sunucu anahtarı kaydedildi: %s %s"), info.KeyType, info.Fingerprint)
	return true
}

// askCert asks whether to trust an FTPS certificate the system rejected.
func (s *session) askCert(ctx context.Context, a *connAttempt, info remote.CertInfo) bool {
	details := Tf("Sunucu: %s\nKonu: %s\nVeren: %s\nGeçerlilik sonu: %s\nSHA-256 parmak izi:\n%s",
		info.Host, info.Subject, info.Issuer, humanize.Time(info.NotAfter), info.Fingerprint)
	p := Prompt{Kind: PromptCert, Dangerous: info.Changed}
	if info.Changed {
		p.Title = T("Sunucu sertifikası değişti")
		p.Message = Tf("UYARI: Bu sunucunun TLS sertifikası, daha önce güvendiğiniz sertifikadan FARKLI!\n\n"+
			"Sertifika yenilenmiş olabilir; ancak biri bağlantınızı ele geçirmeye de çalışıyor olabilir.\n\n"+
			"%s\n\n%s\n\nYeni sertifikaya güvenilip kaydedilsin mi?", info.Problem, details)
	} else {
		p.Title = T("Doğrulanamayan sertifika")
		p.Message = Tf("Sunucunun TLS sertifikası macOS tarafından doğrulanamadı.\n\n%s\n\n%s"+
			"\n\nSertifikayı tanıyorsanız (ör. sunucu yöneticisinden aldığınız parmak iziyle aynıysa) güvenebilirsiniz.\n\n"+
			"Bu sertifikaya güvenip kaydetmek istiyor musunuz?", info.Problem, details)
	}
	ans, ok := s.ask(ctx, p)
	if !ok {
		return false
	}
	if !ans.Accept {
		a.certRejected.Store(true)
		return false
	}
	s.logf(T("Sunucu sertifikası kaydedildi: %s"), info.Fingerprint)
	return true
}

// askChallenge answers keyboard-interactive questions that are not a plain
// password prompt (one-time codes and the like).
func (s *session) askChallenge(ctx context.Context, a *connAttempt, name, instruction string, questions []string, echos []bool) ([]string, error) {
	title := strings.TrimSpace(name)
	if title == "" {
		title = Tf("Sunucu doğrulaması — %s", s.title())
	}
	p := Prompt{
		Kind:        PromptKeyboardInteractive,
		Title:       title,
		Message:     strings.TrimSpace(instruction),
		Instruction: strings.TrimSpace(instruction),
		Questions:   make([]Question, len(questions)),
	}
	for i, q := range questions {
		p.Questions[i] = Question{Text: strings.TrimSpace(q), Echo: i < len(echos) && echos[i]}
	}
	ans, ok := s.ask(ctx, p)
	if !ok {
		return nil, context.Canceled
	}
	if !ans.Accept {
		a.declined.Store(true)
		return nil, context.Canceled
	}
	out := make([]string, len(questions))
	copy(out, ans.Answers)
	return out, nil
}
