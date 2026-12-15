package activity

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/db"
)

func TestRecordListPrune(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Exec(`INSERT INTO users (id, username, display_name, password_hash, role, created_at)
		VALUES (1, 'aaron', 'Aaron', 'x', 'admin', 0), (2, 'mei', 'Mei', 'x', 'friend', 0)`); err != nil {
		t.Fatal(err)
	}
	s := NewService(conn)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	ctx := context.Background()

	s.Record(ctx, Entry{Actor: "mallory", IP: "203.0.113.9", Origin: "public", Action: LoginFailed})
	now = now.Add(time.Minute)
	s.Record(ctx, Entry{UserID: 2, Actor: "Mei", IP: "203.0.113.5", Origin: "public", Action: Login})
	s.Record(ctx, Entry{UserID: 2, Actor: "Mei", Origin: "public", Action: Watch,
		Subject: strings.Repeat("芙", 200)})
	s.Record(ctx, Entry{Origin: "public", Action: Download, Subject: "Tools / setup.exe"})

	all, err := s.List(ctx, Filter{})
	if err != nil || len(all) != 4 || all[0].Action != Download || all[3].Action != LoginFailed {
		t.Fatalf("all = %+v, %v", all, err)
	}
	if n := len(all[1].Subject); n > 300 {
		t.Errorf("subject kept %d bytes", n)
	}

	logins, _ := s.List(ctx, Filter{Group: GroupLogins})
	if len(logins) != 2 {
		t.Fatalf("logins = %+v", logins)
	}
	mei, _ := s.List(ctx, Filter{UserID: 2})
	if len(mei) != 2 || mei[0].Action != Watch {
		t.Fatalf("mei = %+v", mei)
	}
	page, _ := s.List(ctx, Filter{Before: all[1].ID, Limit: 1})
	if len(page) != 1 || page[0].ID != all[2].ID {
		t.Fatalf("page = %+v", page)
	}

	// After 30 days the failed sign-in is gone, what was typed with it.
	now = now.Add(failedRetention)
	if err := s.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if left, _ := s.List(ctx, Filter{}); len(left) != 3 || left[2].Action != Login {
		t.Fatalf("after 30 days: %+v", left)
	}
	// After a year only the later entries are left.
	s.Record(ctx, Entry{Origin: "public", Action: Download, Subject: "Tools / setup.exe"})
	now = now.Add(retention - failedRetention + time.Second)
	if err := s.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if left, _ := s.List(ctx, Filter{}); len(left) != 1 {
		t.Fatalf("after prune: %+v", left)
	}
}
