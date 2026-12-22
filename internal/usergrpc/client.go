package usergrpc

import (
	"context"
	"time"

	userv1 "kvmm/api/gen/user/v1"
	"kvmm/internal/domain"
	"kvmm/internal/repository"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

type Client struct {
	conn   *grpc.ClientConn
	client userv1.UserServiceClient
}

func Dial(target string) (*Client, error) {
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &Client{conn: conn, client: userv1.NewUserServiceClient(conn)}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) GetProfileIDByUID(ctx context.Context, uid string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	resolved, err := c.client.ResolveProfileID(ctx, &userv1.ResolveProfileIDRequest{Uid: uid})

	if err != nil {
		if status.Code(err) == codes.NotFound {
			return 0, repository.ErrProfileNotFound
		}
		return 0, err
	}
	return resolved.GetProfileId(), nil
}

func (c *Client) GetProfilesByIDs(ctx context.Context, ids []int64) ([]domain.Profile, error) {
	if len(ids) == 0 {
		return []domain.Profile{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	response, err := c.client.GetProfilesByID(ctx, &userv1.GetProfilesByIDRequest{ProfileIds: ids})
	if err != nil {
		return nil, err
	}
	profiles := make([]domain.Profile, 0, len(response.GetProfiles()))
	for _, item := range response.GetProfiles() {
		profile := domain.Profile{ID: item.GetProfileId(), UID: item.GetUid(), Nickname: item.GetNickname()}
		if item.GetProfileName() != "" {
			profile.ProfileName = stringPointer(item.GetProfileName())
		}
		if item.GetSurname() != "" {
			profile.Surname = stringPointer(item.GetSurname())
		}
		if item.GetPatronymic() != "" {
			profile.Patronymic = stringPointer(item.GetPatronymic())
		}
		if item.GetAvatarUrl() != "" {
			profile.AvatarURLs = []string{item.GetAvatarUrl()}
		}
		profiles = append(profiles, profile)
	}
	return profiles, nil
}

// GetVisibleProfilesByIDs запрашивает публичные данные для указанного зрителя.
// При отсутствии нового метода ошибка не маскируется, чтобы не выдать закрытые данные.
func (c *Client) GetVisibleProfilesByIDs(ctx context.Context, ids []int64, viewerID int64, preview string) ([]domain.VisibleProfile, error) {
	if len(ids) == 0 {
		return []domain.VisibleProfile{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	response, err := c.client.GetVisibleProfilesByID(ctx, &userv1.GetVisibleProfilesByIDRequest{ProfileIds: ids, ViewerId: viewerID, Preview: preview})
	if err != nil {
		return nil, err
	}
	out := make([]domain.VisibleProfile, 0, len(response.GetProfiles()))
	for _, visible := range response.GetProfiles() {
		item := visible.GetProfile()
		profile := domain.Profile{ID: item.GetProfileId(), UID: item.GetUid(), Nickname: item.GetNickname()}
		if item.GetProfileName() != "" {
			profile.ProfileName = stringPointer(item.GetProfileName())
		}
		if item.GetSurname() != "" {
			profile.Surname = stringPointer(item.GetSurname())
		}
		if item.GetPatronymic() != "" {
			profile.Patronymic = stringPointer(item.GetPatronymic())
		}
		if item.GetAvatarUrl() != "" {
			profile.AvatarURLs = []string{item.GetAvatarUrl()}
		}
		out = append(out, domain.VisibleProfile{Profile: profile, InteractionDisabled: visible.GetInteractionDisabled(), BlockedByMe: visible.GetBlockedByMe(), ProfileNameHidden: visible.GetProfileNameHidden(), SurnameHidden: visible.GetSurnameHidden()})
	}
	return out, nil
}

func stringPointer(value string) *string { return &value }
