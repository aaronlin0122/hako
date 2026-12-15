package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/netpolicy"
	"github.com/aaronlin0122/hako/internal/secret"
)

// Site is where a passkey is made or used: the relying party. Browsers allow
// passkeys only on secure pages with a domain name, so for hako that is the
// public HTTPS address or localhost on the PC itself.
type Site struct {
	// RPID is the host name, e.g. "hako.example.com" or "localhost".
	RPID string
	// Origin is the page's origin, e.g. "https://hako.example.com".
	Origin string
}

// Passkey is one passkey of a user.
type Passkey struct {
	ID         int64
	Name       string
	RPID       string
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// Errors of passkeys.
var (
	ErrPasskeyFailed   = apperr.New(apperr.Unauthenticated, "passkey_failed")
	ErrPasskeyNotFound = apperr.New(apperr.NotFound, "passkey_not_found")
	ErrPasskeyName     = apperr.New(apperr.Invalid, "invalid_passkey_name")
	ErrPasskeyBusy     = apperr.New(apperr.Unavailable, "passkey_busy")
)

// A ceremony is a passkey request waiting for the browser's answer. They
// live in memory: one lasts a few minutes, and a restart only means trying
// again.
type ceremony struct {
	session webauthn.SessionData
	site    Site
	// userID is 0 for a login, where the passkey says who it is.
	userID int64
	// ip is the address a login started from, as netpolicy.AddressKey gives it.
	ip      string
	expires time.Time
}

const (
	ceremonyTTL = 5 * time.Minute
	// Login ceremonies start before anyone is logged in, so their number is
	// capped to keep a flood of requests from filling memory; past it, a new
	// one takes the oldest login's place.
	maxCeremonies = 1000
	// One address (an IPv6 /56 counts as one) keeps this many logins open
	// at most: a flood from it pushes out its own oldest, not other people's.
	maxCeremoniesPerAddress = 10
)

type ceremonies struct {
	mu   sync.Mutex
	open map[string]ceremony
}

func (c *ceremonies) put(cer ceremony) (string, error) {
	token, _, err := secret.NewToken()
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.open == nil {
		c.open = map[string]ceremony{}
	}
	for k, v := range c.open {
		if time.Now().After(v.expires) {
			delete(c.open, k)
		}
	}
	if cer.userID == 0 && cer.ip != "" {
		n, oldest := 0, ""
		for k, v := range c.open {
			if v.userID == 0 && v.ip == cer.ip {
				n++
				if oldest == "" || v.expires.Before(c.open[oldest].expires) {
					oldest = k
				}
			}
		}
		if n >= maxCeremoniesPerAddress {
			delete(c.open, oldest)
		}
	}
	if len(c.open) >= maxCeremonies {
		// A flood of logins pushes out the oldest login, not everyone's:
		// one started a moment ago still finishes.
		oldest := ""
		for k, v := range c.open {
			if v.userID == 0 && (oldest == "" || v.expires.Before(c.open[oldest].expires)) {
				oldest = k
			}
		}
		if oldest == "" {
			return "", ErrPasskeyBusy
		}
		delete(c.open, oldest)
	}
	c.open[token] = cer
	return token, nil
}

// take returns and forgets a ceremony; each is answered once.
func (c *ceremonies) take(token string) (ceremony, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cer, ok := c.open[token]
	delete(c.open, token)
	return cer, ok && time.Now().Before(cer.expires)
}

func relyingParty(site Site) (*webauthn.WebAuthn, error) {
	return webauthn.New(&webauthn.Config{
		RPID:          site.RPID,
		RPDisplayName: "hako",
		RPOrigins:     []string{site.Origin},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		},
	})
}

// passkeyUser is an account as go-webauthn sees it, with its passkeys for
// one site.
type passkeyUser struct {
	id     int64
	handle []byte
	name   string
	shown  string
	creds  []webauthn.Credential
}

func (u *passkeyUser) WebAuthnID() []byte                         { return u.handle }
func (u *passkeyUser) WebAuthnName() string                       { return u.name }
func (u *passkeyUser) WebAuthnDisplayName() string                { return u.shown }
func (u *passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

// loadPasskeyUser reads an account and its passkeys for site, giving it a
// handle if it has none yet.
func (s *Service) loadPasskeyUser(ctx context.Context, userID int64, site Site) (*passkeyUser, error) {
	u, err := s.userByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	pu := &passkeyUser{id: u.ID, name: u.Username, shown: u.DisplayName}
	if err := s.db.QueryRowContext(ctx, `SELECT passkey_handle FROM users WHERE id = ?`, userID).
		Scan(&pu.handle); err != nil {
		return nil, err
	}
	if pu.handle == nil {
		pu.handle = make([]byte, 32)
		rand.Read(pu.handle)
		if _, err := s.db.ExecContext(ctx, `UPDATE users SET passkey_handle = ? WHERE id = ?`,
			pu.handle, userID); err != nil {
			return nil, err
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT credential FROM passkeys WHERE user_id = ? AND rp_id = ?`,
		userID, site.RPID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			return nil, err
		}
		pu.creds = append(pu.creds, c)
	}
	return pu, rows.Err()
}

// BeginPasskey starts adding a passkey to the user's account on site, once
// their password, and a code with two-step verification on, show it is them
// and not just someone at their open session: a passkey logs in for good,
// without a code. It returns the options for
// navigator.credentials.create, in WebAuthn's JSON form, and the token
// FinishPasskey needs.
func (s *Service) BeginPasskey(ctx context.Context, userID int64, password, code string, c Client, site Site) (json.RawMessage, string, error) {
	if err := s.confirmIdentity(ctx, userID, password, code, c); err != nil {
		return nil, "", err
	}
	rp, err := relyingParty(site)
	if err != nil {
		return nil, "", err
	}
	u, err := s.loadPasskeyUser(ctx, userID, site)
	if err != nil {
		return nil, "", err
	}
	creation, session, err := rp.BeginRegistration(u,
		webauthn.WithExclusions(webauthn.Credentials(u.creds).CredentialDescriptors()))
	if err != nil {
		return nil, "", err
	}
	options, err := json.Marshal(creation.Response)
	if err != nil {
		return nil, "", err
	}
	token, err := s.passkeyCeremonies.put(ceremony{session: *session, site: site, userID: userID,
		expires: time.Now().Add(ceremonyTTL)})
	return options, token, err
}

// FinishPasskey checks the browser's answer and stores the new passkey.
func (s *Service) FinishPasskey(ctx context.Context, userID int64, token, name string, response []byte) (*Passkey, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 40 {
		return nil, ErrPasskeyName
	}
	cer, ok := s.passkeyCeremonies.take(token)
	if !ok || cer.userID != userID {
		return nil, ErrPasskeyFailed
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return nil, ErrPasskeyFailed
	}
	rp, err := relyingParty(cer.site)
	if err != nil {
		return nil, err
	}
	u, err := s.loadPasskeyUser(ctx, userID, cer.site)
	if err != nil {
		return nil, err
	}
	cred, err := rp.CreateCredential(u, cer.session, parsed)
	if err != nil {
		return nil, ErrPasskeyFailed
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		return nil, err
	}
	now := s.now()
	res, err := s.db.ExecContext(ctx, `INSERT INTO passkeys (user_id, name, rp_id, credential_id, credential, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, userID, name, cer.site.RPID, cred.ID, string(raw), now.Unix())
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &Passkey{ID: id, Name: name, RPID: cer.site.RPID, CreatedAt: time.Unix(now.Unix(), 0)}, nil
}

// Passkeys lists a user's passkeys, newest first.
func (s *Service) Passkeys(ctx context.Context, userID int64) ([]Passkey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, rp_id, created_at, last_used_at FROM passkeys
		WHERE user_id = ? ORDER BY created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Passkey
	for rows.Next() {
		var (
			p        Passkey
			created  int64
			lastUsed sql.NullInt64
		)
		if err := rows.Scan(&p.ID, &p.Name, &p.RPID, &created, &lastUsed); err != nil {
			return nil, err
		}
		p.CreatedAt = time.Unix(created, 0)
		if lastUsed.Valid {
			t := time.Unix(lastUsed.Int64, 0)
			p.LastUsedAt = &t
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// RemovePasskey deletes one of the user's passkeys. The authenticator keeps
// its copy, which no longer works here.
func (s *Service) RemovePasskey(ctx context.Context, userID, id int64) (string, error) {
	var name string
	err := s.db.QueryRowContext(ctx, `DELETE FROM passkeys WHERE id = ? AND user_id = ? RETURNING name`, id, userID).
		Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrPasskeyNotFound
	}
	return name, err
}

// RemovePasskeys deletes all of a user's passkeys, for the admin when the
// account may have been taken over: whoever took it may have added one,
// which a new password does not stop. It returns how many there were.
func (s *Service) RemovePasskeys(ctx context.Context, userID int64) (int64, error) {
	if _, err := s.userByID(ctx, userID); err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM passkeys WHERE user_id = ?`, userID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// BeginPasskeyLogin starts a login where the passkey says who the user is.
// It returns the options for navigator.credentials.get and the token
// FinishPasskeyLogin needs.
func (s *Service) BeginPasskeyLogin(site Site, c Client) (json.RawMessage, string, error) {
	rp, err := relyingParty(site)
	if err != nil {
		return nil, "", err
	}
	assertion, session, err := rp.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, "", err
	}
	options, err := json.Marshal(assertion.Response)
	if err != nil {
		return nil, "", err
	}
	token, err := s.passkeyCeremonies.put(ceremony{session: *session, site: site, ip: netpolicy.AddressKey(c.IP),
		expires: time.Now().Add(ceremonyTTL)})
	return options, token, err
}

// FinishPasskeyLogin checks the browser's answer and starts a session. A
// passkey proves both who the user is and that they are there, so it
// stands in for the password and the two-step code together.
func (s *Service) FinishPasskeyLogin(ctx context.Context, token string, response []byte, c Client) (string, *User, error) {
	cer, ok := s.passkeyCeremonies.take(token)
	if !ok || cer.userID != 0 {
		return "", nil, ErrPasskeyFailed
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return "", nil, ErrPasskeyFailed
	}
	rp, err := relyingParty(cer.site)
	if err != nil {
		return "", nil, err
	}
	var found *passkeyUser
	handler := func(_, handle []byte) (webauthn.User, error) {
		var (
			id       int64
			disabled sql.NullInt64
		)
		err := s.db.QueryRowContext(ctx, `SELECT id, disabled_at FROM users WHERE passkey_handle = ?`, handle).
			Scan(&id, &disabled)
		if err != nil || disabled.Valid {
			return nil, ErrPasskeyFailed
		}
		u, err := s.loadPasskeyUser(ctx, id, cer.site)
		found = u
		return u, err
	}
	_, cred, err := rp.ValidatePasskeyLogin(handler, cer.session, parsed)
	if err != nil || found == nil || cred.Authenticator.CloneWarning {
		return "", nil, ErrPasskeyFailed
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		return "", nil, err
	}
	// The count the login was checked against must still be the stored
	// one: two logins at once with one key, as a copy of it next to the
	// real one, would otherwise both pass, and the count could go back.
	var checked uint32
	for _, c := range found.creds {
		if bytes.Equal(c.ID, cred.ID) {
			checked = c.Authenticator.SignCount
		}
	}
	res, err := s.db.ExecContext(ctx, `UPDATE passkeys SET credential = ?, last_used_at = ?
		WHERE credential_id = ? AND IFNULL(json_extract(credential, '$.authenticator.signCount'), 0) = ?`,
		string(raw), s.now().Unix(), cred.ID, checked)
	if err != nil {
		return "", nil, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return "", nil, err
	} else if n == 0 {
		return "", nil, ErrPasskeyFailed
	}
	// Only while the passkey is still the account's: one removed as the
	// login was checked must not sign in.
	session, err := s.startSession(ctx, found.id, c, cred.ID,
		"EXISTS (SELECT 1 FROM passkeys WHERE user_id = users.id AND credential_id = ?)", cred.ID)
	if err != nil {
		return "", nil, err
	}
	u, err := s.userByID(ctx, found.id)
	return session, u, err
}
