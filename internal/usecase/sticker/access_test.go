package sticker

import (
	"context"
	"errors"
	"testing"

	"kvmm/internal/domain"
	"kvmm/internal/usecase/session"
)

type testSession struct{}

func (testSession) Read(token string) (int64, string, error) {
	if token != "valid" {
		return 0, "", errors.New("invalid")
	}
	return 7, "csrf", nil
}
func (testSession) ValidateCSRF(_, csrf string) error {
	if csrf != "csrf" {
		return errors.New("csrf")
	}
	return nil
}

type catalogStub struct {
	calls     int
	viewer    int64
	installed bool
	published bool
}

func (r *catalogStub) Packs(_ context.Context, id int64, all, mine bool) ([]domain.StickerPack, error) {
	r.calls++
	r.viewer = id
	r.installed = mine
	return []domain.StickerPack{}, nil
}
func (r *catalogStub) Pack(_ context.Context, id int64, uid string) (domain.StickerPack, error) {
	r.calls++
	r.viewer = id
	return domain.StickerPack{UID: uid}, nil
}
func (r *catalogStub) Install(_ context.Context, id int64, _ string) error {
	r.calls++
	r.viewer = id
	r.installed = true
	return nil
}
func (r *catalogStub) Uninstall(_ context.Context, id int64, _ string) error {
	r.calls++
	r.viewer = id
	r.installed = false
	return nil
}
func (r *catalogStub) SetPublished(_ context.Context, _ string, published bool) error {
	r.calls++
	r.published = published
	return nil
}

type accessStub struct{ err error }

func (a accessStub) CheckAccess(context.Context, string) error                   { return a.err }
func (a accessStub) AuthorizeStickerWrite(context.Context, string, string) error { return a.err }

type creatorStub struct{ called bool }

func (c *creatorStub) Create(_ context.Context, name string, files [][]byte, cover int) (domain.StickerPack, error) {
	c.called = true
	return domain.StickerPack{Name: name}, nil
}
func TestUserStickerAccess(t *testing.T) {
	ctx := context.Background()
	repo := &catalogStub{}
	u := NewUser(repo, session.New(testSession{}))
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	if _, err := u.List(ctx, "", false); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("auth=%v", err)
	}
	if err := u.Change(ctx, "valid", "bad", uid, true); !errors.Is(err, ErrInvalidCSRF) {
		t.Fatalf("csrf=%v", err)
	}
	if err := u.Change(ctx, "valid", "csrf", "bad", true); !errors.Is(err, ErrInvalidUID) {
		t.Fatalf("uid=%v", err)
	}
	if repo.calls != 0 {
		t.Fatal("unauthorized request reached repository")
	}
	if _, err := u.List(ctx, "valid", true); err != nil || !repo.installed || repo.viewer != 7 {
		t.Fatalf("list=%+v err=%v", repo, err)
	}
	if err := u.Change(ctx, "valid", "csrf", uid, true); err != nil || !repo.installed {
		t.Fatalf("install=%v", err)
	}
	if err := u.Change(ctx, "valid", "csrf", uid, false); err != nil || repo.installed {
		t.Fatalf("uninstall=%v", err)
	}
	if got, err := u.Detail(ctx, "valid", uid); err != nil || got.UID != uid {
		t.Fatalf("detail=%+v err=%v", got, err)
	}
}
func TestAdministrationAuthorizesBeforeReading(t *testing.T) {
	ctx := context.Background()
	repo := &catalogStub{}
	creator := &creatorStub{}
	denied := errors.New("denied")
	called := 0
	read := func() (string, [][]byte, int, error) { called++; return "pack", [][]byte{{1}}, 0, nil }
	a := NewAdministration(accessStub{err: denied}, creator, repo)
	if _, err := a.Create(ctx, "s", "csrf", read); !errors.Is(err, denied) {
		t.Fatalf("auth=%v", err)
	}
	if called != 0 || creator.called {
		t.Fatal("unauthorized upload was read")
	}
	a = NewAdministration(accessStub{}, creator, repo)
	got, err := a.Create(ctx, "s", "csrf", read)
	if err != nil || got.Name != "pack" || !creator.called {
		t.Fatalf("create=%+v err=%v", got, err)
	}
	parsed := false
	parse := func() (bool, error) { parsed = true; return true, nil }
	if err = a.SetPublished(ctx, "s", "csrf", "bad", parse); !errors.Is(err, ErrInvalidUID) || parsed {
		t.Fatalf("invalid uid=%v parsed=%v", err, parsed)
	}
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	if err = a.SetPublished(ctx, "s", "csrf", uid, parse); err != nil || !parsed || !repo.published {
		t.Fatalf("publish=%v repo=%+v", err, repo)
	}
}
