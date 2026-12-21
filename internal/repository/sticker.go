package repository

import (
	"context"
	"errors"
	"fmt"
	"kvmm/internal/domain"

	"github.com/jackc/pgx/v5"
)

const (
	createStickerPackQuery          = `INSERT INTO sticker_pack(name,cover_position) VALUES($1,$2) RETURNING id,uid::text`
	createStickerQuery              = `INSERT INTO sticker(sticker_pack,sticker_path,position) VALUES($1,$2,$3) RETURNING uid::text,sticker_path`
	listStickerPacksQuery           = `SELECT p.id,p.uid::text,p.name,p.published,p.cover_position,EXISTS(SELECT 1 FROM profile_sticker_pack x WHERE x.sticker_pack_id=p.id AND x.profile_id=$1) FROM sticker_pack p WHERE ($2 OR p.published) AND (NOT $3 OR EXISTS(SELECT 1 FROM profile_sticker_pack x WHERE x.sticker_pack_id=p.id AND x.profile_id=$1)) ORDER BY p.id DESC`
	listStickersByPackIDsQuery      = `SELECT sticker_pack,uid::text,sticker_path,COALESCE(description,'') FROM sticker WHERE sticker_pack=ANY($1::bigint[]) AND deleted_at IS NULL ORDER BY sticker_pack,position,id`
	findPublishedStickerPackIDQuery = `SELECT id FROM sticker_pack WHERE uid=$1::uuid AND published`
	installStickerPackQuery         = `INSERT INTO profile_sticker_pack(profile_id,sticker_pack_id) VALUES($1,$2) ON CONFLICT DO NOTHING`
	uninstallStickerPackQuery       = `DELETE FROM profile_sticker_pack WHERE profile_id=$1 AND sticker_pack_id=(SELECT id FROM sticker_pack WHERE uid=$2::uuid)`
	setStickerPackPublishedQuery    = `UPDATE sticker_pack SET published=$2 WHERE uid=$1::uuid`
	listMessageStickersQuery        = `SELECT ms.message_id,s.uid::text,s.sticker_path,COALESCE(s.description,'') FROM message_sticker ms JOIN sticker s ON s.id=ms.sticker_id WHERE ms.message_id=ANY($1::bigint[]) ORDER BY ms.message_id,s.id`
	readPublishedStickerPackQuery   = `SELECT p.id,p.uid::text,p.name,p.published,p.cover_position,EXISTS(SELECT 1 FROM profile_sticker_pack x WHERE x.sticker_pack_id=p.id AND x.profile_id=$1) FROM sticker_pack p WHERE p.uid=$2::uuid AND p.published`
	listStickersByPackIDQuery       = `SELECT uid::text,sticker_path,COALESCE(description,'') FROM sticker WHERE sticker_pack=$1 AND deleted_at IS NULL ORDER BY position,id`
)

var ErrStickerNotFound = errors.New("sticker pack or sticker not found")
var ErrStickerCommitUncertain = errors.New("sticker pack commit outcome unknown")

type StickerRepository struct{ pool dbPool }

func NewStickerRepository(pool dbPool) *StickerRepository { return &StickerRepository{pool: pool} }

// CreatePack создаёт пак и стикеры в одной транзакции.
func (r *StickerRepository) CreatePack(ctx context.Context, name string, paths []string, cover int) (domain.StickerPack, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.StickerPack{}, err
	}
	defer tx.Rollback(ctx)
	var id int64
	out := domain.StickerPack{Name: name, Published: true, Stickers: make([]domain.Sticker, 0, len(paths))}
	if err = tx.QueryRow(ctx, createStickerPackQuery, name, cover).Scan(&id, &out.UID); err != nil {
		return domain.StickerPack{}, err
	}
	for i, path := range paths {
		var s domain.Sticker
		err = tx.QueryRow(ctx, createStickerQuery, id, path, i).Scan(&s.UID, &s.ImageURL)
		if err != nil {
			return domain.StickerPack{}, err
		}
		out.Stickers = append(out.Stickers, s)
	}
	out.CoverURL = out.Stickers[cover].ImageURL
	if err = tx.Commit(ctx); err != nil {
		return domain.StickerPack{}, fmt.Errorf("%w: %v", ErrStickerCommitUncertain, err)
	}
	return out, nil
}

// Packs возвращает опубликованные или все паки и список стикеров без N+1 запросов.
func (r *StickerRepository) Packs(ctx context.Context, viewer int64, all, onlyInstalled bool) ([]domain.StickerPack, error) {
	rows, err := r.pool.Query(ctx, listStickerPacksQuery, viewer, all, onlyInstalled)
	if err != nil {
		return nil, err
	}
	packs := []domain.StickerPack{}
	ids := []int64{}
	indexes := map[int64]int{}
	covers := map[int64]int{}
	for rows.Next() {
		var id int64
		var p domain.StickerPack
		var cover int
		if err = rows.Scan(&id, &p.UID, &p.Name, &p.Published, &cover, &p.Installed); err != nil {
			rows.Close()
			return nil, err
		}
		p.Stickers = []domain.Sticker{}
		covers[id] = cover
		indexes[id] = len(packs)
		packs = append(packs, p)
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return packs, nil
	}
	rows, err = r.pool.Query(ctx, listStickersByPackIDsQuery, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var s domain.Sticker
		if err = rows.Scan(&id, &s.UID, &s.ImageURL, &s.Description); err != nil {
			return nil, err
		}
		i := indexes[id]
		packs[i].Stickers = append(packs[i].Stickers, s)
		if len(packs[i].Stickers)-1 == covers[id] {
			packs[i].CoverURL = s.ImageURL
		}
	}
	return packs, rows.Err()
}
func (r *StickerRepository) Install(ctx context.Context, profileID int64, uid string) error {
	var id int64
	err := r.pool.QueryRow(ctx, findPublishedStickerPackIDQuery, uid).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrStickerNotFound
	}
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, installStickerPackQuery, profileID, id)
	return err
}
func (r *StickerRepository) Uninstall(ctx context.Context, profileID int64, uid string) error {
	_, err := r.pool.Exec(ctx, uninstallStickerPackQuery, profileID, uid)
	return err
}
func (r *StickerRepository) SetPublished(ctx context.Context, uid string, published bool) error {
	tag, err := r.pool.Exec(ctx, setStickerPackPublishedQuery, uid, published)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrStickerNotFound
	}
	return nil
}

// AttachMessageStickers загружает стикеры для страницы сообщений одним запросом.
func (r *MessageRepository) AttachMessageStickers(ctx context.Context, messages []domain.Message) error {
	if len(messages) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(messages))
	indexes := map[int64][]int{}
	for i := range messages {
		ids = append(ids, messages[i].ID)
		indexes[messages[i].ID] = append(indexes[messages[i].ID], i)
	}
	rows, err := r.pool.Query(ctx, listMessageStickersQuery, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var s domain.Sticker
		if err = rows.Scan(&id, &s.UID, &s.ImageURL, &s.Description); err != nil {
			return err
		}
		for _, i := range indexes[id] {
			value := s
			messages[i].Sticker = &value
		}
	}
	return rows.Err()
}

// Pack возвращает опубликованный пак и его стикеры.
func (r *StickerRepository) Pack(ctx context.Context, viewer int64, uid string) (domain.StickerPack, error) {
	var id int64
	var cover int
	var p domain.StickerPack
	err := r.pool.QueryRow(ctx, readPublishedStickerPackQuery, viewer, uid).Scan(&id, &p.UID, &p.Name, &p.Published, &cover, &p.Installed)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.StickerPack{}, ErrStickerNotFound
	}
	if err != nil {
		return domain.StickerPack{}, err
	}
	rows, err := r.pool.Query(ctx, listStickersByPackIDQuery, id)
	if err != nil {
		return domain.StickerPack{}, err
	}
	defer rows.Close()
	p.Stickers = []domain.Sticker{}
	for rows.Next() {
		var s domain.Sticker
		if err = rows.Scan(&s.UID, &s.ImageURL, &s.Description); err != nil {
			return domain.StickerPack{}, err
		}
		p.Stickers = append(p.Stickers, s)
		if len(p.Stickers)-1 == cover {
			p.CoverURL = s.ImageURL
		}
	}
	return p, rows.Err()
}
