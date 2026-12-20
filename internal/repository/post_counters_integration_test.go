package repository

import (
	"context"
	"os"
	"testing"

	"kvmm/internal/domain"

	"github.com/jackc/pgx/v5"
)

type counterTestCommunityService struct{ id int64 }

func (s counterTestCommunityService) CommunityIDByUID(context.Context, string) (int64, error) {
	return s.id, nil
}
func (s counterTestCommunityService) GetCommunitiesByIDs(_ context.Context, ids []int64) ([]domain.Community, error) {
	result := make([]domain.Community, 0, len(ids))
	for _, id := range ids {
		result = append(result, domain.Community{ID: id, Name: "counter test"})
	}
	return result, nil
}

// TestPostCountersAsApplicationRole использует отдельную мигрированную тестовую базу.
func TestPostCountersAsApplicationRole(t *testing.T) {
	url := os.Getenv("POSTGRES_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	var role string
	if err = conn.QueryRow(ctx, "SELECT current_user").Scan(&role); err != nil {
		t.Fatal(err)
	}
	if role != "kvmm_app" {
		t.Fatalf("expected kvmm_app, got %s", role)
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var author, reader int64
	var uid string
	for _, dst := range []*int64{&author, &reader} {
		if err = tx.QueryRow(ctx, `INSERT INTO profile(nickname,password_hash) VALUES ('counter_' || substring(replace(gen_random_uuid()::text,'-',''),1,20), 'test') RETURNING id`).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.QueryRow(ctx, `INSERT INTO post(author_profile_id,post_text) VALUES ($1,'counter test') RETURNING uid::text`, author).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	repo := NewPostRepository(tx, postTestProfileService{})
	check := func(likes, comments, reposts int64) {
		t.Helper()
		var l, c, r int64
		if err := tx.QueryRow(ctx, `SELECT likes_count,comments_count,reposts_count FROM post WHERE uid=$1::uuid`, uid).Scan(&l, &c, &r); err != nil {
			t.Fatal(err)
		}
		if l != likes || c != comments || r != reposts {
			t.Fatalf("counts=(%d,%d,%d), want=(%d,%d,%d)", l, c, r, likes, comments, reposts)
		}
	}
	check(0, 0, 0)
	if err = repo.LikeByUUID(ctx, reader, uid); err != nil {
		t.Fatal(err)
	}
	if err = repo.LikeByUUID(ctx, reader, uid); err != nil {
		t.Fatal(err)
	}
	check(1, 0, 0)
	if err = repo.UnlikeByUUID(ctx, reader, uid); err != nil {
		t.Fatal(err)
	}
	if err = repo.UnlikeByUUID(ctx, reader, uid); err != nil {
		t.Fatal(err)
	}
	check(0, 0, 0)
	if err = repo.LikeByUUID(ctx, reader, uid); err != nil {
		t.Fatal(err)
	}
	if err = repo.CreateComment(ctx, uid, reader, "."); err != nil {
		t.Fatal(err)
	}
	repost, err := repo.CreateRepostByUUID(ctx, reader, uid)
	if err != nil {
		t.Fatal(err)
	}
	check(1, 1, 1)
	var postID int64
	if err = tx.QueryRow(ctx, `SELECT id FROM post WHERE uid=$1::uuid`, uid).Scan(&postID); err != nil {
		t.Fatal(err)
	}
	single, err := repo.ReadByID(ctx, postID)
	if err != nil || single.LikesCount != 1 || single.CommentsCount != 1 || single.RepostsCount != 1 {
		t.Fatalf("ReadByID: %+v %v", single, err)
	}
	feed, _, _, err := repo.ReadFeedPostsByUUID(ctx, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, post := range feed {
		if post.UID == uid {
			found = true
			if post.LikesCount != 1 || post.CommentsCount != 1 || post.RepostsCount != 1 {
				t.Fatalf("feed counters: %+v", post)
			}
		}
	}
	if !found {
		t.Fatal("post absent from feed")
	}
	profilePosts, _, _, err := repo.ReadProfilePosts(ctx, author, 0, 100)
	if err != nil || len(profilePosts) != 1 || profilePosts[0].LikesCount != 1 || profilePosts[0].CommentsCount != 1 || profilePosts[0].RepostsCount != 1 {
		t.Fatalf("profile counters: %+v %v", profilePosts, err)
	}
	var communityID int64
	var communityUID, communityPostUID string
	if err = tx.QueryRow(ctx, `INSERT INTO community(community_name,bio) VALUES ('counter_' || gen_random_uuid()::text, '') RETURNING id,uid::text`).Scan(&communityID, &communityUID); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, `INSERT INTO post(author_community_id,post_text) VALUES ($1,'community counter test') RETURNING uid::text`, communityID).Scan(&communityPostUID); err != nil {
		t.Fatal(err)
	}
	communityRepo := NewPostRepository(tx, postTestProfileService{}, counterTestCommunityService{id: communityID})
	if err = communityRepo.LikeByUUID(ctx, reader, communityPostUID); err != nil {
		t.Fatal(err)
	}
	if err = communityRepo.CreateComment(ctx, communityPostUID, reader, "."); err != nil {
		t.Fatal(err)
	}
	communityPosts, _, _, err := communityRepo.ReadCommunityPostsByUID(ctx, communityUID, "", 10)
	if err != nil || len(communityPosts) != 1 || communityPosts[0].LikesCount != 1 || communityPosts[0].CommentsCount != 1 {
		t.Fatalf("community counters: %+v %v", communityPosts, err)
	}
	if err = repo.DeleteByUUID(ctx, repost.UID, reader); err != nil {
		t.Fatal(err)
	}
	check(1, 1, 0)
	sp, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = sp.Exec(ctx, `INSERT INTO comment(post_id,author_id,comment_text) SELECT id,$2,'.' FROM post WHERE uid=$1::uuid`, uid, reader); err != nil {
		t.Fatal(err)
	}
	if err = sp.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	check(1, 1, 0)
}
