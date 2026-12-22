package attachment

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"kvmm/internal/domain"
	"kvmm/internal/usecase/session"
)

type testSessions struct{}

func (testSessions) Read(token string) (int64, string, error) {
	if token != "valid" {
		return 0, "", errors.New("invalid")
	}
	return 7, "csrf", nil
}
func (testSessions) ValidateCSRF(_, csrf string) error {
	if csrf != "csrf" {
		return errors.New("csrf")
	}
	return nil
}

type testRepository struct {
	owner, viewer  int64
	name, contents string
	calls          int
}

func (r *testRepository) Create(_ context.Context, id int64, name string, reader io.Reader) (domain.Attachment, error) {
	b, _ := io.ReadAll(reader)
	r.owner = id
	r.name = name
	r.contents = string(b)
	r.calls++
	return domain.Attachment{UID: "uid"}, nil
}
func (r *testRepository) Open(_ context.Context, _ string, viewer int64) (*os.File, domain.Attachment, error) {
	r.viewer = viewer
	return nil, domain.Attachment{}, ErrNotFound
}
func TestUploadAuthorizesBeforeReading(t *testing.T) {
	repo := &testRepository{}
	u := New(repo, session.New(testSessions{}))
	called := 0
	open := func() (io.ReadCloser, string, error) {
		called++
		return io.NopCloser(strings.NewReader("hello")), "note.txt", nil
	}
	if _, err := u.Upload(context.Background(), "", "", open); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("auth=%v", err)
	}
	if _, err := u.Upload(context.Background(), "valid", "bad", open); !errors.Is(err, ErrInvalidCSRF) {
		t.Fatalf("csrf=%v", err)
	}
	if called != 0 || repo.calls != 0 {
		t.Fatal("unauthorized upload read a file")
	}
	got, err := u.Upload(context.Background(), "valid", "csrf", open)
	if err != nil || got.UID != "uid" || repo.owner != 7 || repo.name != "note.txt" || repo.contents != "hello" {
		t.Fatalf("result=%+v repo=%+v err=%v", got, repo, err)
	}
	_, err = u.Upload(context.Background(), "valid", "csrf", func() (io.ReadCloser, string, error) { return nil, "", errors.New("multipart") })
	if !errors.Is(err, ErrInvalidFile) {
		t.Fatalf("invalid file=%v", err)
	}
}
func TestDownloadUsesOptionalSession(t *testing.T) {
	repo := &testRepository{}
	u := New(repo, session.New(testSessions{}))
	for _, tc := range []struct {
		token  string
		viewer int64
	}{{"", 0}, {"invalid", 0}, {"valid", 7}} {
		_, _, err := u.Download(context.Background(), tc.token, "uid")
		if !errors.Is(err, ErrNotFound) || repo.viewer != tc.viewer {
			t.Fatalf("token=%q viewer=%d err=%v", tc.token, repo.viewer, err)
		}
	}
}
