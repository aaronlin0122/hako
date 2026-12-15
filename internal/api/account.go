package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/netpolicy"
)

// client describes the request's sender to the auth service. Logins from
// the internet count towards a lock.
func client(ctx context.Context, userAgent string) auth.Client {
	info := reqInfo(ctx)
	return auth.Client{IP: info.ip, UserAgent: userAgent, Limited: info.origin == netpolicy.Public, Device: info.device}
}

// record adds an access log entry for the logged-in user, or for a guest
// when nobody is logged in.
func (s *server) record(ctx context.Context, action activity.Action, subject string) {
	s.recordWith(ctx, action, subject, activity.Detail{})
}

// recordWith adds an access log entry for the viewer, with detail.
func (s *server) recordWith(ctx context.Context, action activity.Action, subject string, detail activity.Detail) {
	var (
		id    int64
		actor string
	)
	if u := currentUser(ctx); u != nil {
		id, actor = u.ID, u.DisplayName
	}
	s.recordAs(ctx, id, actor, action, subject, detail)
}

// recordAs adds an access log entry for a given account, for requests made
// before anyone is logged in.
func (s *server) recordAs(ctx context.Context, userID int64, actor string, action activity.Action, subject string,
	detail activity.Detail) {
	if s.deps.Activity == nil {
		return
	}
	info := reqInfo(ctx)
	s.deps.Activity.Record(ctx, activity.Entry{UserID: userID, Actor: actor, IP: info.ip,
		Origin: string(info.origin), Action: action, Subject: subject, Detail: detail})
}

// Device is one place a user is logged in.
type Device struct {
	ID         int64     `json:"id"`
	UserAgent  string    `json:"userAgent"`
	IP         string    `json:"ip"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
	Current    bool      `json:"current" doc:"The device this request comes from"`
}

type devicesOutput struct {
	Body []Device
}

type deviceIDInput struct {
	ID int64 `path:"id"`
}

type changePasswordOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
}

type changePasswordInput struct {
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Current        string `json:"current" maxLength:"256"`
		Next           string `json:"next" maxLength:"256"`
		RemovePasskeys bool   `json:"removePasskeys,omitempty" doc:"Also remove every passkey of the account, as one added by whoever had the password still signs in; this device stays signed in"`
	}
}

type blurR18Input struct {
	Body struct {
		Blur bool `json:"blur"`
	}
}

type displayNameInput struct {
	Body struct {
		DisplayName string `json:"displayName" maxLength:"200" doc:"1 to 40 characters once trimmed"`
	}
}

func (s *server) registerAccount() {
	user := huma.Middlewares{s.requireUser}
	tags := []string{"account"}

	huma.Register(s.api, huma.Operation{
		OperationID: "listDevices",
		Method:      http.MethodGet,
		Path:        "/auth/sessions",
		Summary:     "The devices the user is logged in on",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, _ *struct{}) (*devicesOutput, error) {
		list, err := s.deps.Auth.Sessions(ctx, currentUser(ctx).ID, currentSession(ctx))
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &devicesOutput{Body: make([]Device, 0, len(list))}
		for _, d := range list {
			out.Body = append(out.Body, Device{ID: d.ID, UserAgent: d.UserAgent, IP: hostOnly(d.IP),
				CreatedAt: d.CreatedAt, LastSeenAt: d.LastSeenAt, Current: d.Current})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "endDevice",
		Method:        http.MethodDelete,
		Path:          "/auth/sessions/{id}",
		Summary:       "Log one of the user's devices out",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *deviceIDInput) (*struct{}, error) {
		if err := s.deps.Auth.EndSession(ctx, currentUser(ctx).ID, in.ID); err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.SessionEnded, "")
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "endOtherDevices",
		Method:        http.MethodDelete,
		Path:          "/auth/sessions",
		Summary:       "Log out every device but this one",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		if err := s.deps.Auth.EndOtherSessions(ctx, currentUser(ctx).ID, currentSession(ctx)); err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.SessionEnded, "")
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "changePassword",
		Method:        http.MethodPut,
		Path:          "/auth/password",
		Summary:       "Change the password and log out every other device, perhaps removing every passkey too",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *changePasswordInput) (*changePasswordOutput, error) {
		u := currentUser(ctx)
		err := s.deps.Auth.ChangePassword(ctx, u.ID, in.Body.Current, in.Body.Next, in.Body.RemovePasskeys,
			currentSession(ctx), client(ctx, in.UserAgent))
		if err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.PasswordChanged, u.DisplayName)
		if in.Body.RemovePasskeys {
			s.record(ctx, activity.UserPasskeysRemoved, u.DisplayName)
		}
		// The browser's mark is tied to the password: marked again, it is
		// still one of the owner's at the account lock.
		return &changePasswordOutput{SetCookie: s.deviceCookies(ctx, u.ID)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "setBlurR18",
		Method:        http.MethodPut,
		Path:          "/auth/blur-r18",
		Summary:       "Choose whether covers of what is marked R18 are blurred",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *blurR18Input) (*struct{}, error) {
		return nil, toHTTP(s.deps.Auth.SetBlurR18(ctx, currentUser(ctx).ID, in.Body.Blur))
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "setDisplayName",
		Method:        http.MethodPut,
		Path:          "/auth/display-name",
		Summary:       "Change the name others see",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *displayNameInput) (*struct{}, error) {
		u := currentUser(ctx)
		name, err := s.deps.Auth.SetDisplayName(ctx, u.ID, in.Body.DisplayName)
		if err != nil {
			return nil, toHTTP(err)
		}
		if name != u.DisplayName {
			s.record(ctx, activity.DisplayNameChanged, name) // the actor is still the old name
		}
		return nil, nil
	})
}
