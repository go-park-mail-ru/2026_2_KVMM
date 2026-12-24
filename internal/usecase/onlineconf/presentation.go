package onlineconf

import (
	"context"
	"kvmm/internal/domain"
)

func (u *AdminUseCase) AuthorizePresentation(ctx context.Context, token, csrf string) error {
	_, err := u.authorizeWrite(ctx, token, csrf)
	return err
}

func (u *AdminUseCase) CheckScreen(ctx context.Context, token string) error {
	id, _, err := u.sessions.Read(token)
	if err != nil {
		return err
	}
	snapshot, err := u.Snapshot(ctx, domain.OnlineConfScopeFrontend)
	if err != nil {
		return err
	}
	flag := snapshot.Flags["demo_feed"]
	if flag.Rollout != 0 || len(flag.IncludeIDs) != 1 || flag.IncludeIDs[0] != id {
		return ErrForbidden
	}
	return nil
}
