package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/resources"
	"github.com/aaronlin0122/hako/internal/share"
)

// ShareLink is a live share link, without its token.
type ShareLink struct {
	ID          int64      `json:"id"`
	HasPassword bool       `json:"hasPassword"`
	CanDownload bool       `json:"canDownload" doc:"Whether its visitor may save the files; false: they read online only"`
	CreatedAt   time.Time  `json:"createdAt"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty" doc:"Absent when it never expires"`
	Downloads   *int       `json:"downloads,omitempty" doc:"Downloads made through the link (files from their start and ZIPs); absent for links made before they were counted"`
	// When the last download through the link was; absent before the first.
	LastDownloadAt *time.Time `json:"lastDownloadAt,omitempty"`
	Revocable      bool       `json:"revocable" doc:"Whether the viewer may stop the link"`
	Token          string     `json:"token,omitempty" doc:"What follows /s/ in the link, for copying it again; only for its maker and the admin, and absent for a link made before tokens were kept"`
	Public         bool       `json:"public" doc:"The lasting link of a public resource; stopping it makes the resource private"`
	TokenLost      bool       `json:"tokenLost" doc:"Made before links were kept: nobody can be shown it again"`
	Editable       bool       `json:"editable" doc:"Whether the viewer may change its expiry, password or downloads; a public link changes with its series or work"`
}

// ListedShareLink is a live link with what it opens and who made it.
type ListedShareLink struct {
	ShareLink
	Kind      string `json:"kind" enum:"resource,manga,anime" doc:"What it opens: a resource, a manga series or an anime work"`
	TargetID  int64  `json:"targetId" doc:"The resource's, the series' or the work's id"`
	Title     string `json:"title"`
	CreatedBy string `json:"createdBy" doc:"Display name of who made it; empty if the account is gone"`
	Paused    bool   `json:"paused" doc:"Its maker's account is disabled, or no longer let see what it opens: the link opens nothing until the maker is let in again"`
}

type listedSharesOutput struct {
	Body []ListedShareLink
}

func toShareLink(ctx context.Context, l *share.Link, revocable bool) ShareLink {
	out := ShareLink{
		ID: l.ID, HasPassword: l.HasPassword, CanDownload: l.CanDownload, CreatedAt: l.CreatedAt, ExpiresAt: l.ExpiresAt,
		Downloads: l.Downloads, LastDownloadAt: l.LastDownloadAt, Revocable: revocable, Public: l.Public,
		TokenLost: l.Token == "",
	}
	// The link itself goes back to who may change it; whoever else may
	// stop it (the uploader of what it opens) need not hand it out.
	if mayManage(ctx, l) {
		out.Token = l.Token
		out.Editable = !l.Public
	}
	return out
}

// mayManage says whether the viewer may see l's address and change it: its
// maker and the admin at home. A link to an anime or manga work is made on
// an admin page, and like admin pages it is handled only from home; so is
// a public link, which only the admin's choice to make it public made.
func mayManage(ctx context.Context, l *share.Link) bool {
	u := currentUser(ctx)
	if l.Target.Kind != share.KindResource || l.Public {
		return u.Manages()
	}
	return l.CreatedBy == u.ID || u.Manages()
}

// listed adds to links what each opens and who made it.
func (s *server) listed(ctx context.Context, links []share.Link) []ListedShareLink {
	out := make([]ListedShareLink, 0, len(links))
	for i := range links {
		l := &links[i]
		a := ListedShareLink{ShareLink: toShareLink(ctx, l, mayRevoke(ctx, l, nil)), Kind: string(l.Target.Kind), TargetID: l.Target.ID,
			Title: s.shareTitle(ctx, l.Target), Paused: l.Paused}
		if u, err := s.deps.Auth.User(ctx, l.CreatedBy); err == nil {
			a.CreatedBy = u.DisplayName
		}
		out = append(out, a)
	}
	return out
}

// mayRevoke says whether the viewer may stop l, a link to r (nil when they
// cannot share r, or it opens no resource): who may change it, and r's
// uploader, save its public link: whether it is public is the admin's call.
func mayRevoke(ctx context.Context, l *share.Link, r *resources.Resource) bool {
	return mayManage(ctx, l) || (!l.Public && r != nil && r.CreatedBy == currentUser(ctx).ID)
}

// SharedResource is what someone with a share link sees.
type SharedResource struct {
	Title       string         `json:"title"`
	Category    string         `json:"category" enum:"software,book,music,other"`
	Description string         `json:"description"`
	HasCover    bool           `json:"hasCover"`
	SizeBytes   int64          `json:"sizeBytes"`
	CreatorName string         `json:"creatorName" doc:"Display name of who uploaded it"`
	PublishedAt *time.Time     `json:"publishedAt,omitempty"`
	Files       []ResourceFile `json:"files"`
}

type sharesOutput struct {
	Body []ShareLink
}

// ShareDownload is one download made through a share link.
type ShareDownload struct {
	At      time.Time `json:"at"`
	Zip     bool      `json:"zip" doc:"Everything at once, as a ZIP"`
	Subject string    `json:"subject" doc:"What was saved: a title, or a title and a file name after \" / \""`
	Origin  string    `json:"origin" enum:"loopback,lan,tailscale,public"`
	IP      string    `json:"ip,omitempty" doc:"Only for the admin from where admin pages open"`
}

type shareDownloadsOutput struct {
	Body []ShareDownload
}

type createShareInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Expires  string `json:"expires" enum:"1d,7d,30d,never"`
		Password string `json:"password,omitempty" minLength:"4" maxLength:"64" doc:"Left out for no password"`
	}
}

type createWorkShareInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Expires     string `json:"expires" enum:"1d,7d,30d,never"`
		Password    string `json:"password,omitempty" minLength:"4" maxLength:"64" doc:"Left out for no password"`
		CanDownload bool   `json:"canDownload,omitempty" doc:"Let the visitor save the files too, not only read or watch online"`
	}
}

type createShareOutput struct {
	Body struct {
		Token string    `json:"token" doc:"Goes into the link /s/<token>; shown only once"`
		Link  ShareLink `json:"link"`
	}
}

type shareIDInput struct {
	ID int64 `path:"id"`
}

type updateShareInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Expires     *string `json:"expires,omitempty" enum:"1d,7d,30d,never" doc:"A new expiry, counted from now; absent keeps the one it has"`
		Password    *string `json:"password,omitempty" maxLength:"64" doc:"A new password, 4 characters or more; empty takes it away, absent keeps it"`
		CanDownload *bool   `json:"canDownload,omitempty" doc:"Whether a link to a series or a work lets its visitor save the files; absent keeps it"`
	}
}

const shareCookie = "hako_share"

// shareRemembered is how long a browser keeps a link's password once given.
const shareRemembered = 30 * 24 * time.Hour

type shareTokenInput struct {
	Token  string `path:"token" maxLength:"64"`
	Cookie string `header:"Cookie"`
}

type shareFileInput struct {
	Token   string `path:"token" maxLength:"64"`
	Cookie  string `header:"Cookie"`
	FileID  int64  `path:"fileId"`
	View    string `query:"view" enum:"page,thumb,screen,text,traditional" doc:"page: a picture or text file for the page to show; thumb: a picture scaled down for the grid; screen: a picture scaled down for a screen; text: a part of a text file read in charset, as UTF-8; traditional: the same with its Simplified Chinese in Traditional characters. None counts as a download; other files are still saved"`
	Charset string `query:"charset" enum:"utf-8,utf-16le,utf-16be,big5,gbk,shift_jis" default:"utf-8" doc:"What the text file is written in, for view=text and traditional"`
	Part    int    `query:"part" minimum:"0" maximum:"63" doc:"Which megabyte of a text file, from 0, for view=text and traditional; a part holds the characters that start in it"`
}

type openShareOutput struct {
	Body struct {
		Locked    bool            `json:"locked" doc:"A password is needed first"`
		SharedBy  string          `json:"sharedBy,omitempty" doc:"Display name of who made the link; absent while locked"`
		R18       bool            `json:"r18" doc:"What it opens is marked R18: the page asks the visitor to confirm they are an adult before showing it. False while locked"`
		ExpiresAt *time.Time      `json:"expiresAt,omitempty"`
		Resource  *SharedResource `json:"resource,omitempty" doc:"What a link to a resource opens; absent while locked"`
		Manga     *MangaDetail    `json:"manga,omitempty" doc:"What a link to a manga series opens, without anyone's progress; absent while locked"`
		Anime     *WorkDetail     `json:"anime,omitempty" doc:"What a link to an anime work opens, without anyone's progress; absent while locked"`
	}
}

type unlockShareInput struct {
	Token string `path:"token" maxLength:"64"`
	Body  struct {
		Password string `json:"password" maxLength:"64"`
	}
}

type unlockShareOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
}

// shareGrants are the share cookies sent: one set elsewhere for a longer
// path (a page on another part of the site, or over plain HTTP) comes
// first, and must not hide the one this link set.
func shareGrants(cookieHeader string) []string {
	var grants []string
	for _, c := range cookies(cookieHeader) {
		if c.Name == shareCookie {
			grants = append(grants, c.Value)
		}
	}
	return grants
}

// openLink returns the live link for token when it opens kind. A link to
// something else fails like any other dead link.
func (s *server) openLink(ctx context.Context, in *shareTokenInput, kind share.Kind) (*share.Link, error) {
	l, err := s.deps.Shares.Open(ctx, in.Token, shareGrants(in.Cookie)...)
	if err != nil && !errors.Is(err, share.ErrLocked) {
		return nil, err
	}
	if l.Target.Kind != kind {
		return nil, share.ErrInvalid
	}
	return l, err
}

// openShare returns the published resource a share link opens. A deleted or
// unpublished resource fails like any other dead link.
func (s *server) openShare(ctx context.Context, in *shareTokenInput) (*share.Link, *resources.Resource, error) {
	l, err := s.openLink(ctx, in, share.KindResource)
	if err != nil {
		return l, nil, err
	}
	r, err := s.deps.Resources.Published(ctx, l.Target.ID)
	if errors.Is(err, resources.ErrNotFound) {
		return nil, nil, share.ErrInvalid
	}
	return l, r, err
}

// shareTitle names what t opens, for the access log; empty when it is gone.
func (s *server) shareTitle(ctx context.Context, t share.Target) string {
	switch t.Kind {
	case share.KindManga:
		return s.mangaTitle(ctx, t.ID)
	case share.KindAnime:
		return s.animeTitle(ctx, t.ID)
	}
	return s.resourceTitle(ctx, t.ID)
}

// sharedResource loads a resource the viewer may share.
func (s *server) sharedResource(ctx context.Context, id int64) (*resources.Resource, error) {
	r, err := s.deps.Resources.Get(ctx, currentUser(ctx), id)
	if err != nil {
		return nil, err
	}
	if !resources.CanShare(currentUser(ctx), r) {
		return nil, resources.ErrForbidden
	}
	return r, nil
}

// registerWorkShares lets the admin list and make share links to a manga
// series or an anime work, named what in the summaries; title names one for
// the access log, empty when it is gone, and missing is the error then.
func (s *server) registerWorkShares(kind share.Kind, path, name, what string,
	title func(context.Context, int64) string, missing error) {
	admin := huma.Middlewares{s.requireAdmin}

	huma.Register(s.api, huma.Operation{
		OperationID: "list" + name + "Shares",
		Method:      http.MethodGet,
		Path:        path,
		Summary:     "Live share links to a " + what,
		Tags:        []string{"admin"},
		Middlewares: admin,
	}, func(ctx context.Context, in *idInput) (*sharesOutput, error) {
		links, err := s.deps.Shares.List(ctx, share.Filter{Target: &share.Target{Kind: kind, ID: in.ID}})
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &sharesOutput{Body: make([]ShareLink, 0, len(links))}
		for i := range links {
			out.Body = append(out.Body, toShareLink(ctx, &links[i], true))
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "create" + name + "Share",
		Method:        http.MethodPost,
		Path:          path,
		Summary:       "Make a share link that opens this " + what + " without an account",
		Tags:          []string{"admin"},
		Middlewares:   admin,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createWorkShareInput) (*createShareOutput, error) {
		t := title(ctx, in.ID)
		if t == "" {
			return nil, toHTTP(missing)
		}
		token, l, err := s.deps.Shares.Create(ctx, currentUser(ctx).ID, share.Target{Kind: kind, ID: in.ID},
			in.Body.Expires, in.Body.Password, in.Body.CanDownload)
		if err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.ShareCreated, t)
		out := &createShareOutput{}
		out.Body.Token, out.Body.Link = token, toShareLink(ctx, l, true)
		return out, nil
	})

	public := strings.TrimSuffix(path, "/shares") + "/public"
	huma.Register(s.api, huma.Operation{
		OperationID: "get" + name + "Public",
		Method:      http.MethodGet,
		Path:        public,
		Summary:     "Whether this " + what + " is public, and its public link",
		Tags:        []string{"admin"},
		Middlewares: admin,
	}, func(ctx context.Context, in *idInput) (*publicOutput, error) {
		return s.publicState(ctx, share.Target{Kind: kind, ID: in.ID})
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "set" + name + "Public",
		Method:      http.MethodPut,
		Path:        public,
		Summary:     "Make this " + what + " public, with a lasting link anyone with the address opens, or private again",
		Tags:        []string{"admin"},
		Middlewares: admin,
	}, func(ctx context.Context, in *setWorkPublicInput) (*publicOutput, error) {
		t := share.Target{Kind: kind, ID: in.ID}
		if !in.Body.Public {
			if err := s.deps.Shares.MakePrivate(ctx, t); err != nil {
				return nil, toHTTP(err)
			}
			return s.publicState(ctx, t)
		}
		if title(ctx, in.ID) == "" {
			return nil, toHTTP(missing)
		}
		l, err := s.deps.Shares.MakePublic(ctx, currentUser(ctx).ID, t, in.Body.CanDownload)
		if err != nil {
			return nil, toHTTP(err)
		}
		// Already public, it only changes whether its visitors save the files.
		if l.CanDownload != in.Body.CanDownload {
			if err := s.deps.Shares.Update(ctx, l.ID, share.Change{CanDownload: &in.Body.CanDownload}); err != nil {
				return nil, toHTTP(err)
			}
		}
		return s.publicState(ctx, t)
	})
}

// PublicLink is whether a series or a work is public, and how.
type PublicLink struct {
	Public      bool   `json:"public"`
	Token       string `json:"token,omitempty" doc:"What follows /s/ in its public link, while it is public"`
	CanDownload bool   `json:"canDownload" doc:"Its visitors may save the files, not only watch or read"`
}

type publicOutput struct {
	Body PublicLink
}

type setWorkPublicInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Public      bool `json:"public"`
		CanDownload bool `json:"canDownload,omitempty" doc:"Whether its visitors may save the files; online only when false"`
	}
}

func (s *server) publicState(ctx context.Context, t share.Target) (*publicOutput, error) {
	l, err := s.deps.Shares.Public(ctx, t)
	if err != nil {
		return nil, toHTTP(err)
	}
	out := &publicOutput{}
	if l != nil {
		out.Body = PublicLink{Public: true, Token: l.Token, CanDownload: l.CanDownload}
	}
	return out, nil
}

func (s *server) registerShares() {
	user := huma.Middlewares{s.requireUser}
	tags := []string{"shares"}

	huma.Register(s.api, huma.Operation{
		OperationID: "listShares",
		Method:      http.MethodGet,
		Path:        "/resources/{id}/shares",
		Summary:     "Live share links to a resource",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *resourceIDInput) (*sharesOutput, error) {
		r, err := s.sharedResource(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		links, err := s.deps.Shares.List(ctx, share.Filter{Target: &share.Target{Kind: share.KindResource, ID: in.ID}})
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &sharesOutput{Body: make([]ShareLink, 0, len(links))}
		for i := range links {
			out.Body = append(out.Body, toShareLink(ctx, &links[i], mayRevoke(ctx, &links[i], r)))
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "listAllShares",
		Method:      http.MethodGet,
		Path:        "/admin/shares",
		Summary:     "Every live share link",
		Tags:        []string{"admin"},
		Middlewares: huma.Middlewares{s.requireAdmin},
	}, func(ctx context.Context, _ *struct{}) (*listedSharesOutput, error) {
		links, err := s.deps.Shares.List(ctx, share.Filter{})
		if err != nil {
			return nil, toHTTP(err)
		}
		return &listedSharesOutput{Body: s.listed(ctx, links)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "listMyShares",
		Method:      http.MethodGet,
		Path:        "/shares/mine",
		Summary:     "The viewer's own live share links",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, _ *struct{}) (*listedSharesOutput, error) {
		links, err := s.deps.Shares.List(ctx, share.Filter{CreatedBy: currentUser(ctx).ID})
		if err != nil {
			return nil, toHTTP(err)
		}
		return &listedSharesOutput{Body: s.listed(ctx, links)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "createShare",
		Method:        http.MethodPost,
		Path:          "/resources/{id}/shares",
		Summary:       "Make a share link that opens this resource without an account",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createShareInput) (*createShareOutput, error) {
		if _, err := s.sharedResource(ctx, in.ID); err != nil {
			return nil, toHTTP(err)
		}
		token, l, err := s.deps.Shares.Create(ctx, currentUser(ctx).ID,
			share.Target{Kind: share.KindResource, ID: in.ID}, in.Body.Expires, in.Body.Password, true)
		if err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.ShareCreated, s.resourceTitle(ctx, in.ID))
		out := &createShareOutput{}
		out.Body.Token, out.Body.Link = token, toShareLink(ctx, l, true)
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "revokeShare",
		Method:        http.MethodDelete,
		Path:          "/shares/{id}",
		Summary:       "Stop a share link from working",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *shareIDInput) (*struct{}, error) {
		l, err := s.deps.Shares.Get(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		var r *resources.Resource
		if l.Target.Kind == share.KindResource {
			r, _ = s.sharedResource(ctx, l.Target.ID)
		}
		if !mayRevoke(ctx, l, r) {
			return nil, toHTTP(share.ErrLinkNotFound)
		}
		if err := s.deps.Shares.Revoke(ctx, in.ID); err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.ShareRevoked, s.shareTitle(ctx, l.Target))
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "updateShare",
		Method:        http.MethodPatch,
		Path:          "/shares/{id}",
		Summary:       "Change a share link's expiry, password or whether it lets its visitor save the files, keeping its address",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *updateShareInput) (*struct{}, error) {
		l, err := s.deps.Shares.Get(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		if !mayManage(ctx, l) {
			return nil, toHTTP(share.ErrLinkNotFound)
		}
		c := share.Change{Expiry: in.Body.Expires, Password: in.Body.Password}
		// A link to a resource always lets its visitor save the files.
		if l.Target.Kind != share.KindResource {
			c.CanDownload = in.Body.CanDownload
		}
		if err := s.deps.Shares.Update(ctx, l.ID, c); err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.ShareChanged, s.shareTitle(ctx, l.Target))
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "listShareDownloads",
		Method:      http.MethodGet,
		Path:        "/shares/{id}/downloads",
		Summary:     "The latest downloads made through a share link, newest first",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *shareIDInput) (*shareDownloadsOutput, error) {
		l, err := s.deps.Shares.Get(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		var r *resources.Resource
		if l.Target.Kind == share.KindResource {
			r, _ = s.sharedResource(ctx, l.Target.ID)
		}
		// Whoever may stop the link sees what it was used for.
		if !mayRevoke(ctx, l, r) {
			return nil, toHTTP(share.ErrLinkNotFound)
		}
		out := &shareDownloadsOutput{Body: []ShareDownload{}}
		if s.deps.Activity == nil {
			return out, nil
		}
		entries, err := s.deps.Activity.List(ctx, activity.Filter{Share: l.ID, Limit: 200})
		if err != nil {
			return nil, toHTTP(err)
		}
		ip := currentUser(ctx).Manages()
		for _, e := range entries {
			d := ShareDownload{At: e.At, Zip: e.Action == activity.Zip, Subject: e.Subject, Origin: e.Origin}
			if ip {
				d.IP = e.IP
			}
			out.Body = append(out.Body, d)
		}
		return out, nil
	})

	// What follows needs no account: the link is the permission.
	public := []string{"public"}

	huma.Register(s.api, huma.Operation{
		OperationID: "openShare",
		Method:      http.MethodGet,
		Path:        "/s/{token}",
		Summary:     "What a share link opens, or that it needs a password",
		Tags:        public,
	}, func(ctx context.Context, in *shareTokenInput) (*openShareOutput, error) {
		out := &openShareOutput{}
		l, err := s.deps.Shares.Open(ctx, in.Token, shareGrants(in.Cookie)...)
		if errors.Is(err, share.ErrLocked) {
			out.Body.Locked, out.Body.ExpiresAt = true, l.ExpiresAt
			return out, nil
		}
		if err != nil {
			return nil, toHTTP(err)
		}
		out.Body.ExpiresAt = l.ExpiresAt
		if u, err := s.deps.Auth.User(ctx, l.CreatedBy); err == nil {
			out.Body.SharedBy = u.DisplayName
		}
		if l.Target.Kind == share.KindAnime {
			w, err := s.sharedWork(ctx, l)
			if err != nil {
				return nil, toHTTP(err)
			}
			detail := toWorkDetail(w, l.CanDownload)
			out.Body.R18, out.Body.Anime = w.R18, &detail
			return out, nil
		}
		if l.Target.Kind == share.KindManga {
			d, err := s.sharedSeries(ctx, l)
			if err != nil {
				return nil, toHTTP(err)
			}
			detail := toMangaDetail(d, l.CanDownload)
			out.Body.R18, out.Body.Manga = d.R18, &detail
			return out, nil
		}
		_, r, err := s.openShare(ctx, in)
		if err != nil {
			return nil, toHTTP(err)
		}
		out.Body.R18 = r.R18
		out.Body.Resource = &SharedResource{
			Title: r.Title, Category: string(r.Category), Description: r.Description, HasCover: r.HasCover,
			SizeBytes: r.SizeBytes, CreatorName: r.CreatorName, PublishedAt: r.PublishedAt, Files: toResourceFiles(r.Files),
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "unlockShare",
		Method:        http.MethodPost,
		Path:          "/s/{token}/unlock",
		Summary:       "Check a share link's password and remember it in this browser",
		Tags:          public,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *unlockShareInput) (*unlockShareOutput, error) {
		info := reqInfo(ctx)
		g, err := s.deps.Shares.Unlock(ctx, in.Token, in.Body.Password, info.ip)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &unlockShareOutput{SetCookie: http.Cookie{
			Name: shareCookie, Value: g, Path: Prefix + "/s/" + in.Token, HttpOnly: true, Secure: info.tls,
			SameSite: http.SameSiteLaxMode, MaxAge: int(shareRemembered.Seconds()),
		}}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareFile",
		Method:      http.MethodGet,
		Path:        "/s/{token}/files/{fileId}",
		Summary:     "Download one file through a share link, with Range support",
		Tags:        public,
		Responses:   binaryResponse("application/octet-stream"),
	}, func(ctx context.Context, in *shareFileInput) (*huma.StreamResponse, error) {
		l, r, err := s.openShare(ctx, &shareTokenInput{Token: in.Token, Cookie: in.Cookie})
		if err != nil {
			return nil, toHTTP(err)
		}
		return s.downloadFile(ctx, r, l, in.FileID, in.View, in.Charset, in.Part)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareZip",
		Method:      http.MethodGet,
		Path:        "/s/{token}/zip",
		Summary:     "Every file through a share link, in one ZIP",
		Tags:        public,
		Responses:   binaryResponse("application/zip"),
	}, func(ctx context.Context, in *shareTokenInput) (*huma.StreamResponse, error) {
		l, r, err := s.openShare(ctx, in)
		if err != nil {
			return nil, toHTTP(err)
		}
		return s.zipResource(ctx, r, l)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareCover",
		Method:      http.MethodGet,
		Path:        "/s/{token}/cover",
		Summary:     "The cover of the resource or series, or the work's poster, through a share link",
		Tags:        public,
		Responses:   binaryResponse("image/jpeg"),
	}, func(ctx context.Context, in *shareTokenInput) (*huma.StreamResponse, error) {
		if l, err := s.openLink(ctx, in, share.KindAnime); err == nil {
			path, err := s.deps.Anime.PosterFile(ctx, l.Target.ID)
			if err != nil {
				return nil, toHTTP(err)
			}
			return serveFile(path, "image/jpeg", "private, no-cache"), nil
		}
		if l, err := s.openLink(ctx, in, share.KindManga); err == nil {
			path, err := s.deps.Manga.CoverFile(ctx, l.Target.ID)
			if err != nil {
				return nil, toHTTP(err)
			}
			return serveFile(path, "image/jpeg", "private, no-cache"), nil
		}
		_, r, err := s.openShare(ctx, in)
		if err != nil {
			return nil, toHTTP(err)
		}
		return s.cover(r)
	})
}

// recordDownload logs a download or ZIP, and counts it for the share link
// it came through when via is not nil, noting the link in the log. It
// reports whether it was a new download: the same address asking for the
// same thing again soon is not, so other counts follow it.
func (s *server) recordDownload(ctx context.Context, action activity.Action, subject string, via *share.Link) bool {
	var d activity.Detail
	if via != nil {
		d.Share = via.ID
	}
	var user int64
	if u := currentUser(ctx); u != nil {
		user = u.ID
	}
	sender := share.Sender(reqInfo(ctx).ip)
	key := fmt.Sprint(user, "\x00", d.Share, "\x00", action, "\x00", subject)
	if !s.downloads.first(sender, key, time.Now()) {
		return false
	}
	if via != nil {
		s.deps.Shares.CountDownload(ctx, via.ID)
	}
	s.recordWith(ctx, action, subject, d)
	return true
}

// downloadAgain is how long the same address fetching the same thing
// counts as one download: a download manager asks for a file in pieces, and
// one asking over and over must not fill the log and the counts.
const downloadAgain = 10 * time.Minute

// maxDownloadsPerSender bounds the downloads remembered at once for one
// address, and maxDownloadsKept those for all; past either, a download is
// not counted until older ones are forgotten. One address fetching
// thousands of files holds up only its own count, not everyone's.
const (
	maxDownloadsPerSender = 1000
	maxDownloadsKept      = 100000
)

// downloadLog remembers the downloads counted lately.
type downloadLog struct {
	mu        sync.Mutex
	last      map[downloadKey]time.Time
	perSender map[string]int
}

// downloadKey is a download by an address.
type downloadKey struct{ sender, what string }

// first reports whether what, downloaded by sender, was not counted in
// the last downloadAgain, and notes it if so.
func (l *downloadLog) first(sender, what string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last == nil {
		l.last, l.perSender = map[downloadKey]time.Time{}, map[string]int{}
	}
	key := downloadKey{sender, what}
	if at, ok := l.last[key]; ok && now.Sub(at) < downloadAgain {
		return false
	}
	if _, ok := l.last[key]; !ok && (l.perSender[sender] >= maxDownloadsPerSender || len(l.last) >= maxDownloadsKept) {
		for k, at := range l.last {
			if now.Sub(at) >= downloadAgain {
				l.forget(k)
			}
		}
		if l.perSender[sender] >= maxDownloadsPerSender || len(l.last) >= maxDownloadsKept {
			return false
		}
	}
	if _, ok := l.last[key]; !ok {
		l.perSender[sender]++
	}
	l.last[key] = now
	return true
}

// forget drops key.
func (l *downloadLog) forget(key downloadKey) {
	delete(l.last, key)
	if l.perSender[key.sender]--; l.perSender[key.sender] <= 0 {
		delete(l.perSender, key.sender)
	}
}
