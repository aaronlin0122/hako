package resources

import (
	"context"
	"slices"
	"strings"

	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/textfold"
)

// Wall is what the card wall shows.
type Wall struct {
	Resources []Resource
	// Counts holds the number of published resources per category.
	Counts map[Category]int
	// MyPending is how many of the viewer's uploads wait for review.
	MyPending int
}

// List returns published resources the viewer may see in category (all when empty), in
// sort's order, and with q those whose title, description or a file's name
// contains it, as textfold compares them: by title or description first.
func (s *Service) List(ctx context.Context, u *auth.User, category Category, q string, sort Sort) (*Wall, error) {
	if !u.Can(auth.KindResources, auth.AccessView) {
		return nil, ErrCannotUse
	}
	where := `WHERE r.status = 'published' AND ` + shown
	args := []any{u.SeesR18()}
	if category != "" {
		where += ` AND r.category = ?`
		args = append(args, category)
	}
	order, ok := sortOrders[sort]
	if !ok {
		order = sortOrders[SortNewest]
	}
	list, err := s.query(ctx, where+` ORDER BY `+order, args...)
	if err != nil {
		return nil, err
	}
	if list, err = s.matching(ctx, list, q, len(list)); err != nil {
		return nil, err
	}
	w := &Wall{Resources: list, Counts: map[Category]int{}}
	rows, err := s.db.QueryContext(ctx, `SELECT category, COUNT(*) FROM resources r
		WHERE status = 'published' AND `+shown+` GROUP BY category`, u.SeesR18())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			c Category
			n int
		)
		if err := rows.Scan(&c, &n); err != nil {
			return nil, err
		}
		w.Counts[c] = n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resources WHERE created_by = ? AND status = 'pending'`, u.ID).
		Scan(&w.MyPending)
	return w, err
}

// Search finds up to limit published resources whose title, description
// or a file name contains q, newest first, those named for it before those
// holding a file named for it; those marked R18 only if r18.
func (s *Service) Search(ctx context.Context, q string, limit int, r18 bool) ([]Resource, error) {
	list, err := s.query(ctx, `WHERE r.status = 'published' AND `+shown+` ORDER BY r.published_at DESC, r.id DESC`, r18)
	if err != nil {
		return nil, err
	}
	return s.matching(ctx, list, q, limit)
}

// Sort is the order of the card wall.
type Sort string

// Orders of the card wall.
const (
	SortNewest  Sort = "newest"
	SortPopular Sort = "popular"
	SortTitle   Sort = "title"
)

var sortOrders = map[Sort]string{
	SortNewest:  `r.published_at DESC, r.id DESC`,
	SortPopular: `r.downloads DESC, r.published_at DESC, r.id DESC`,
	SortTitle:   `r.title COLLATE NOCASE, r.id`,
}

// matching keeps up to limit published resources whose title, description
// or a file name contains q, as textfold compares them; a blank q keeps
// them all. A song is found by its name inside an album.
func (s *Service) matching(ctx context.Context, list []Resource, q string, limit int) ([]Resource, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return list[:min(limit, len(list))], nil
	}
	// Those named for it first, then those holding a file named for it:
	// "01" or "flac" is in many file names, and should not crowd them out.
	var named, holding []Resource
	for _, r := range list {
		if textfold.Contains(r.Title, q) || textfold.Contains(r.Description, q) {
			named = append(named, r)
		} else {
			holding = append(holding, r)
		}
	}
	if len(named) >= limit || len(holding) == 0 {
		return named[:min(limit, len(named))], nil
	}
	names, err := s.publishedFileNames(ctx)
	if err != nil {
		return nil, err
	}
	out := named
	for _, r := range holding {
		if len(out) == limit {
			break
		}
		for _, name := range names[r.ID] {
			if textfold.Contains(name, q) {
				r.MatchedFile = name
				out = append(out, r)
				break
			}
		}
	}
	return out, nil
}

// publishedFileNames lists the file names of every published resource, in
// list order, by resource.
func (s *Service) publishedFileNames(ctx context.Context) (map[int64][]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT f.resource_id, f.name FROM resource_files f
		JOIN resources r ON r.id = f.resource_id WHERE r.status = 'published'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[int64][]string{}
	for rows.Next() {
		var (
			id   int64
			name string
		)
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		names[id] = append(names[id], name)
	}
	for _, list := range names {
		slices.SortFunc(list, library.NaturalCompare)
	}
	return names, rows.Err()
}
