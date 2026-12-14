package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/netpolicy"
)

type loginInput struct {
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
}

// LoginResponse is a finished login, or a request for a verification code.
type LoginResponse struct {
	User      *User  `json:"user,omitempty" doc:"The logged-in user; missing when a code is needed"`
	Challenge string `json:"challenge,omitempty" doc:"Send back with the code to /auth/login/code"`
}

type loginOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
	Body      LoginResponse
}

type loginCodeInput struct {
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Challenge string `json:"challenge" minLength:"1" maxLength:"64"`
		Code      string `json:"code" minLength:"1" maxLength:"20" doc:"6 digits, or a recovery code"`
	}
}

type resetPasswordOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
	Body      struct {
		User *User `json:"user,omitempty" doc:"The logged-in user; missing when the account needs a code, to log in with the new password"`
	}
}

type logoutInput struct {
	Cookie string `header:"Cookie"`
}

type logoutOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
}

type userOutput struct {
	Body User
}

type inviteTokenInput struct {
	Token string `path:"token"`
}

type invitePreviewOutput struct {
	Body struct {
		InvitedBy   string      `json:"invitedBy"`
		Permissions Permissions `json:"permissions"`
		ExpiresAt   time.Time   `json:"expiresAt"`
	}
}

type acceptInviteInput struct {
	Token     string `path:"token"`
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
	}
}

type resetTokenInput struct {
	Token string `path:"token" maxLength:"64"`
}

type passwordResetInfoOutput struct {
	Body struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
	}
}

type resetPasswordInput struct {
	Token     string `path:"token" maxLength:"64"`
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Password string `json:"password"`
	}
}

func (s *server) registerAuth() {
	huma.Register(s.api, huma.Operation{
		OperationID: "login",
		Method:      http.MethodPost,
		Path:        "/auth/login",
		Summary:     "Log in and start a session",
		Tags:        []string{"auth"},
	}, func(ctx context.Context, in *loginInput) (*loginOutput, error) {
		res, err := s.deps.Auth.Login(ctx, in.Body.Username, in.Body.Password, client(ctx, in.UserAgent))
		typed := strings.ToLower(strings.TrimSpace(in.Body.Username))
		if err != nil {
			s.recordLoginFailure(ctx, typed, err, "")
			return nil, toHTTP(err)
		}
		if res.Challenge != "" {
			return &loginOutput{Body: LoginResponse{Challenge: res.Challenge}}, nil
		}
		s.recordAs(ctx, res.User.ID, res.User.DisplayName, activity.Login, "", activity.Detail{})
		u := toUser(res.User)
		return &loginOutput{SetCookie: []http.Cookie{newSessionCookie(res.Token, reqInfo(ctx).tls)},
			Body: LoginResponse{User: &u}}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "loginWithCode",
		Method:      http.MethodPost,
		Path:        "/auth/login/code",
		Summary:     "Finish a login with a code from the authenticator app or a recovery code",
		Tags:        []string{"auth"},
	}, func(ctx context.Context, in *loginCodeInput) (*userWithCookieOutput, error) {
		token, u, err := s.deps.Auth.LoginWithCode(ctx, in.Body.Challenge, in.Body.Code, client(ctx, in.UserAgent))
		if err != nil {
			typed := ""
			if u != nil {
				typed = u.Username
			}
			s.recordLoginFailure(ctx, typed, err, activity.MethodTwoFactor)
			return nil, toHTTP(err)
		}
		s.recordAs(ctx, u.ID, u.DisplayName, activity.Login, "", activity.Detail{Method: activity.MethodTwoFactor})
		return &userWithCookieOutput{SetCookie: newSessionCookie(token, reqInfo(ctx).tls), Body: toUser(u)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "logout",
		Method:        http.MethodPost,
		Path:          "/auth/logout",
		Summary:       "End the current session",
		Tags:          []string{"auth"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *logoutInput) (*logoutOutput, error) {
		u, c, err := s.authenticate(ctx, in.Cookie)
		switch {
		case err == nil:
			s.recordAs(ctx, u.ID, u.DisplayName, activity.Logout, "", activity.Detail{})
			if err := s.deps.Auth.Logout(ctx, c.token); err != nil {
				return nil, toHTTP(err)
			}
		case !errors.Is(err, auth.ErrNotAuthenticated):
			// The session may still be live: say so, rather than clear the
			// cookie and leave it working for whoever has it.
			return nil, toHTTP(err)
		}
		return &logoutOutput{SetCookie: clearedSessionCookies(reqInfo(ctx).tls)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "getMe",
		Method:      http.MethodGet,
		Path:        "/auth/me",
		Summary:     "The logged-in user",
		Tags:        []string{"auth"},
		Middlewares: huma.Middlewares{s.requireUser},
	}, func(ctx context.Context, _ *struct{}) (*userOutput, error) {
		return &userOutput{Body: toUser(currentUser(ctx))}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "getInvite",
		Method:      http.MethodGet,
		Path:        "/invites/{token}",
		Summary:     "What an invite link grants, if it is still usable",
		Tags:        []string{"auth"},
	}, func(ctx context.Context, in *inviteTokenInput) (*invitePreviewOutput, error) {
		inv, err := s.deps.Auth.LookupInvite(ctx, in.Token)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &invitePreviewOutput{}
		out.Body.InvitedBy = inv.CreatedBy
		out.Body.Permissions = toPermissions(inv.Permissions)
		out.Body.ExpiresAt = inv.ExpiresAt
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "acceptInvite",
		Method:      http.MethodPost,
		Path:        "/invites/{token}/accept",
		Summary:     "Create an account from an invite and log in",
		Tags:        []string{"auth"},
	}, func(ctx context.Context, in *acceptInviteInput) (*userWithCookieOutput, error) {
		info := reqInfo(ctx)
		u, err := s.deps.Auth.AcceptInvite(ctx, in.Token, in.Body.Username, in.Body.DisplayName, in.Body.Password)
		if err != nil {
			return nil, toHTTP(err)
		}
		token, err := s.deps.Auth.StartSession(ctx, u.ID, client(ctx, in.UserAgent))
		if err != nil {
			return nil, toHTTP(err)
		}
		s.recordAs(ctx, u.ID, u.DisplayName, activity.InviteAccepted, u.Username, activity.Detail{})
		return &userWithCookieOutput{SetCookie: newSessionCookie(token, info.tls), Body: toUser(u)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "getPasswordReset",
		Method:      http.MethodGet,
		Path:        "/password-resets/{token}",
		Summary:     "Whose password a reset link sets, if it is still usable",
		Tags:        []string{"auth"},
	}, func(ctx context.Context, in *resetTokenInput) (*passwordResetInfoOutput, error) {
		u, err := s.deps.Auth.LookupPasswordReset(ctx, in.Token)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &passwordResetInfoOutput{}
		out.Body.Username, out.Body.DisplayName = u.Username, u.DisplayName
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "resetPassword",
		Method:      http.MethodPost,
		Path:        "/password-resets/{token}",
		Summary:     "Set a new password through a reset link, log out other devices and log in here",
		Tags:        []string{"auth"},
	}, func(ctx context.Context, in *resetPasswordInput) (*resetPasswordOutput, error) {
		info := reqInfo(ctx)
		u, err := s.deps.Auth.ResetPassword(ctx, in.Token, in.Body.Password)
		if err != nil {
			return nil, toHTTP(err)
		}
		if u.Disabled {
			return nil, toHTTP(auth.ErrInvalidCredentials)
		}
		s.recordAs(ctx, u.ID, u.DisplayName, activity.PasswordReset, u.DisplayName, activity.Detail{})
		// A link stands in for the password, not for the code: an account
		// with two-factor logs in as usual with the new password.
		st, err := s.deps.Auth.TwoFactor(ctx, u.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		if st.Enabled {
			return &resetPasswordOutput{}, nil
		}
		token, err := s.deps.Auth.StartSession(ctx, u.ID, client(ctx, in.UserAgent))
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &resetPasswordOutput{SetCookie: []http.Cookie{newSessionCookie(token, info.tls)}}
		user := toUser(u)
		out.Body.User = &user
		return out, nil
	})
}

// recordLoginFailure logs a failed or locked login. typed is the account
// name typed, when known; method says which step failed, "" for the password.
func (s *server) recordLoginFailure(ctx context.Context, typed string, err error, method activity.Method) {
	switch {
	case errors.As(err, new(*auth.LockedError)):
		s.recordFailure(ctx, typed, activity.LoginLocked, method)
	case errors.Is(err, auth.ErrInvalidCredentials), errors.Is(err, auth.ErrWrongCode):
		s.recordFailure(ctx, typed, activity.LoginFailed, method)
	}
}

// recordFailure logs a login that failed, unless this address has already
// filled its share of the log: anyone may try to log in, and each try
// would otherwise add a row that is kept for a year.
func (s *server) recordFailure(ctx context.Context, typed string, action activity.Action, method activity.Method) {
	if s.failures.allow(netpolicy.AddressKey(reqInfo(ctx).ip), time.Now()) {
		s.recordAs(ctx, 0, typed, action, "", activity.Detail{Method: method})
	}
}

// How many failed logins are logged in each window: from one address, and
// from everyone. Past them the lockout still applies; only the log is spared.
const (
	failuresLogged    = 20
	allFailuresLogged = 500
	failureLogWindow  = 10 * time.Minute
)

// failureLog counts the failed logins logged in the current window.
type failureLog struct {
	mu    sync.Mutex
	start time.Time
	all   int
	by    map[string]int
}

// allow counts one failed login from key at now, and reports whether it
// is still to be logged.
func (l *failureLog) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.by == nil || now.Sub(l.start) >= failureLogWindow {
		l.start, l.all, l.by = now, 0, map[string]int{}
	}
	if l.all >= allFailuresLogged || l.by[key] >= failuresLogged {
		return false
	}
	l.all++
	l.by[key]++
	return true
}
