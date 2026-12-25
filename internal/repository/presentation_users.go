package repository

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"kvmm/internal/domain"
)

func (r *PostRepository) presentationUsers(ctx context.Context, tx pgx.Tx, page domain.PresentationPage, cursor string, limit int) (domain.PresentationPage, error) {
	rows, err := tx.Query(ctx, `SELECT p.id, CASE WHEN coalesce(v.bio,'all')='all' THEN coalesce(p.bio,'') ELSE '' END
 FROM profile p LEFT JOIN profile_privacy v ON v.profile_id=p.id
 WHERE p.deleted_at IS NULL AND p.id<$1
 AND EXISTS (SELECT FROM post WHERE author_profile_id=p.id AND deleted_at IS NULL
 AND (suggested_community_id IS NULL OR suggestion_status='approved'))
 AND NOT EXISTS (SELECT FROM presentation_block WHERE author=p.id)
 ORDER BY p.id DESC LIMIT $2`, presentationCursor(cursor), limit+1)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	ids := make([]int64, 0, limit)
	bios := map[int64]string{}
	for rows.Next() {
		if len(ids) == limit {
			page.More = true
			break
		}
		var id int64
		var bio string
		if err = rows.Scan(&id, &bio); err != nil {
			return page, err
		}
		ids = append(ids, id)
		bios[id] = bio
		page.Next = strconv.FormatInt(id, 10)
	}
	rows.Close()
	if err = rows.Err(); err != nil || len(ids) == 0 {
		return page, err
	}
	profiles, err := r.profiles.GetVisibleProfilesByIDs(ctx, ids, 0, "")
	if err != nil {
		return page, err
	}
	byID := map[int64]domain.PresentationUser{}
	for _, visible := range profiles {
		p := visible.Profile
		name := strings.TrimSpace(derefString(p.ProfileName) + " " + derefString(p.Surname))
		if name == "" || visible.ProfileNameHidden || visible.SurnameHidden {
			name = p.Nickname
		}
		user := domain.PresentationUser{UID: p.UID, Name: name, Bio: bios[p.ID]}
		if len(p.AvatarURLs) > 0 {
			user.Avatar = p.AvatarURLs[0]
		}
		byID[p.ID] = user
	}
	for _, id := range ids {
		if user, ok := byID[id]; ok {
			page.Users = append(page.Users, user)
		}
	}
	return page, nil
}
