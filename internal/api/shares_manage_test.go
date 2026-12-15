package api

import (
	"context"
	"testing"

	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/share"
)

// A resource's public link is the admin's choice, and like the admin's
// other choices is changed only from home, even by the admin who made it.
func TestPublicLinkManagedFromHome(t *testing.T) {
	admin := &auth.User{ID: 1, Role: auth.RoleAdmin}
	link := &share.Link{CreatedBy: 1, Public: true, Target: share.Target{Kind: share.KindResource, ID: 5}}
	as := func(u *auth.User) context.Context { return context.WithValue(context.Background(), userKey, u) }
	if !mayManage(as(admin), link) {
		t.Error("admin at home may not manage the public link")
	}
	away := *admin
	away.Away = true
	if mayManage(as(&away), link) {
		t.Error("admin away may manage the public link")
	}
	link.Public = false
	if !mayManage(as(&away), link) {
		t.Error("maker away may not manage their own link")
	}
}
