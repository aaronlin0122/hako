package api

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
)

// ActivityEntry is one line of the access log.
type ActivityEntry struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	UserID int64     `json:"userId" doc:"0 for a guest or a failed login"`
	Actor  string    `json:"actor" doc:"Display name at the time, the name typed at a failed login, or empty for a guest"`
	IP     string    `json:"ip"`
	Origin string    `json:"origin" enum:"loopback,lan,tailscale,public"`
	Action logAction `json:"action"`
	// Subject says what the entry is about: a title, a name.
	Subject string         `json:"subject"`
	Detail  ActivityDetail `json:"detail"`
}

// ActivityDetail is what an entry says beyond its subject, for the client
// to put into words.
type ActivityDetail struct {
	Method     string `json:"method,omitempty" enum:"passkey,two_factor" doc:"How a login was made, or which step failed; absent for the password"`
	Episode    string `json:"episode,omitempty" doc:"The episode number watched"`
	FriendDays int    `json:"friendDays,omitempty"`
	AdminDays  int    `json:"adminDays,omitempty"`
}

// logAction is an access log action; its schema lists every action the
// activity package knows.
type logAction string

func (logAction) Schema(huma.Registry) *huma.Schema {
	s := &huma.Schema{Type: huma.TypeString}
	for _, a := range activity.Actions() {
		s.Enum = append(s.Enum, string(a))
	}
	return s
}

type activityInput struct {
	User   int64  `query:"user" minimum:"0" doc:"Only this account; 0 for everyone"`
	Group  string `query:"group" enum:"logins,accounts,media,resources" doc:"Only this kind of entry"`
	Before int64  `query:"before" minimum:"0" doc:"Entries older than this id, to page back"`
}

type activityOutput struct {
	Body []ActivityEntry
}

// LoginLock is an address or account name that may not log in right now.
type LoginLock struct {
	Kind  string    `json:"kind" enum:"ip,user"`
	Value string    `json:"value"`
	Until time.Time `json:"until"`
}

type locksOutput struct {
	Body []LoginLock
}

type unlockInput struct {
	Body LoginLockKey
}

// LoginLockKey names a lock to lift.
type LoginLockKey struct {
	Kind  string `json:"kind" enum:"ip,user"`
	Value string `json:"value" maxLength:"64"`
}

// pageSize is how many log entries one request returns.
const pageSize = 100

func (s *server) registerActivity() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "listActivity",
		Method:      http.MethodGet,
		Path:        "/admin/activity",
		Summary:     "The access log, newest first, 100 entries at a time",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *activityInput) (*activityOutput, error) {
		list, err := s.deps.Activity.List(ctx, activity.Filter{
			UserID: in.User, Group: activity.Group(in.Group), Before: in.Before, Limit: pageSize,
		})
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &activityOutput{Body: make([]ActivityEntry, 0, len(list))}
		for _, e := range list {
			out.Body = append(out.Body, ActivityEntry{ID: e.ID, At: e.At, UserID: e.UserID, Actor: e.Actor,
				IP: e.IP, Origin: e.Origin, Action: logAction(e.Action), Subject: e.Subject,
				Detail: ActivityDetail{Method: string(e.Detail.Method), Episode: e.Detail.Episode,
					FriendDays: e.Detail.FriendDays, AdminDays: e.Detail.AdminDays}})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "listLoginLocks",
		Method:      http.MethodGet,
		Path:        "/admin/login-locks",
		Summary:     "Addresses and account names locked after too many failed logins",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*locksOutput, error) {
		locks, err := s.deps.Auth.Locks(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &locksOutput{Body: make([]LoginLock, 0, len(locks))}
		for _, l := range locks {
			out.Body = append(out.Body, LoginLock{Kind: l.Kind, Value: l.Value, Until: l.Until})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "liftLoginLock",
		Method:        http.MethodPost,
		Path:          "/admin/login-locks/lift",
		Summary:       "Let an address or account name log in again",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *unlockInput) (*struct{}, error) {
		if err := s.deps.Auth.Unlock(ctx, in.Body.Kind, in.Body.Value); err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.LockLifted, in.Body.Value)
		return nil, nil
	})
}

// hostOnly drops the port from an address, if it has one.
func hostOnly(addr string) string {
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return addr
}
