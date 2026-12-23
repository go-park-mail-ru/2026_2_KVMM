package repository

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"

	"kvmm/internal/domain"
	"kvmm/internal/usecase/attachment"
)

const (
	createAttachmentMediaQuery    = `INSERT INTO media(media_path) VALUES ($1) RETURNING id,uid::text`
	createAttachmentQuery         = `INSERT INTO attachment(media_id,owner_profile_id,file_name,file_size,storage_name) VALUES($1,$2,$3,$4,$5)`
	readAccessibleAttachmentQuery = `SELECT m.uid::text,a.file_name,a.file_size,a.storage_name FROM attachment a JOIN media m ON m.id=a.media_id
 WHERE m.uid=$1::uuid AND m.deleted_at IS NULL AND (
 (a.owner_profile_id=$2 AND NOT a.claimed) OR
 EXISTS (SELECT 1 FROM post_media pm JOIN post p ON p.id=pm.post_id WHERE pm.media_id=m.id AND pm.deleted_at IS NULL AND p.deleted_at IS NULL AND (
 p.suggested_community_id IS NULL OR p.suggestion_status='approved' OR
 (p.suggestion_status='pending' AND (p.author_profile_id=$2 OR EXISTS (SELECT 1 FROM community_member cm JOIN community co ON co.id=cm.community_id WHERE cm.community_id=p.suggested_community_id AND cm.profile_id=$2 AND cm.deleted_at IS NULL AND co.deleted_at IS NULL AND cm.role IN ('owner','admin','moderator')))))) OR
 EXISTS (SELECT 1 FROM comment_media cm JOIN comment c ON c.id=cm.comment_id JOIN post p ON p.id=c.post_id WHERE cm.media_id=m.id AND c.deleted_at IS NULL AND p.deleted_at IS NULL AND (p.suggested_community_id IS NULL OR p.suggestion_status='approved')) OR
 EXISTS (SELECT 1 FROM message_media mm JOIN message msg ON msg.id=mm.message_id JOIN chat_profile cp ON cp.chat_id=msg.chat_id WHERE mm.media_id=m.id AND msg.deleted_at IS NULL AND cp.profile_id=$2 AND cp.deleted_at IS NULL))`
	claimAttachmentQuery        = `UPDATE attachment a SET claimed=true FROM media m WHERE m.id=a.media_id AND m.uid::text=$1 AND a.owner_profile_id=$2 AND NOT a.claimed AND m.deleted_at IS NULL RETURNING m.id,m.uid::text,a.file_name,a.file_size`
	listPostAttachmentsQuery    = `SELECT pm.post_id,m.uid::text,a.file_name,a.file_size FROM post_media pm JOIN media m ON m.id=pm.media_id JOIN attachment a ON a.media_id=m.id WHERE pm.post_id=ANY($1::bigint[]) AND pm.deleted_at IS NULL AND m.deleted_at IS NULL ORDER BY pm.post_id,pm.created_at,m.id`
	listMessageAttachmentsQuery = `SELECT mm.message_id,m.uid::text,a.file_name,a.file_size FROM message_media mm JOIN media m ON m.id=mm.media_id JOIN attachment a ON a.media_id=m.id JOIN message msg ON msg.id=mm.message_id JOIN chat_profile cp ON cp.chat_id=msg.chat_id AND cp.profile_id=$2 AND cp.deleted_at IS NULL WHERE mm.message_id=ANY($1::bigint[]) AND m.deleted_at IS NULL AND msg.deleted_at IS NULL ORDER BY mm.message_id,m.id`
	insertPostMediaQuery        = `INSERT INTO post_media(post_id,media_id) VALUES($1,$2)`
	countPostMediaQuery         = `SELECT count(*) FROM post_media WHERE post_id=$1 AND deleted_at IS NULL`
	insertCommentMediaQuery     = `INSERT INTO comment_media(comment_id,media_id) VALUES($1,$2)`
	countCommentMediaQuery      = `SELECT count(*) FROM comment_media WHERE comment_id=$1`
	insertMessageMediaQuery     = `INSERT INTO message_media(message_id,media_id) VALUES($1,$2)`
	countMessageMediaQuery      = `SELECT count(*) FROM message_media WHERE message_id=$1`
)

const MaxAttachmentSize = domain.MaxAttachmentSize

var ErrInvalidAttachment = domain.ErrInvalidAttachment
var ErrAttachmentNotFound = domain.ErrAttachmentNotFound

type AttachmentRepository struct {
	pool dbPool
	dir  string
}

func NewAttachmentRepository(pool dbPool, dir string) *AttachmentRepository {
	return &AttachmentRepository{pool: pool, dir: dir}
}

func (r *AttachmentRepository) Create(ctx context.Context, owner int64, name string, input io.Reader) (domain.Attachment, error) {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || len(name) > 255 || strings.ContainsAny(name, "\x00\r\n") {
		return domain.Attachment{}, ErrInvalidAttachment
	}
	var random [24]byte
	if _, err := rand.Read(random[:]); err != nil {
		return domain.Attachment{}, err
	}
	storage := hex.EncodeToString(random[:])
	if err := os.MkdirAll(r.dir, 0700); err != nil {
		return domain.Attachment{}, err
	}
	path := filepath.Join(r.dir, storage)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return domain.Attachment{}, err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(path)
		}
	}()
	n, copyErr := io.Copy(f, io.LimitReader(input, MaxAttachmentSize+1))
	closeErr := f.Close()
	if copyErr != nil {
		return domain.Attachment{}, copyErr
	}
	if closeErr != nil {
		return domain.Attachment{}, closeErr
	}
	if n == 0 || n > MaxAttachmentSize {
		return domain.Attachment{}, ErrInvalidAttachment
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Attachment{}, err
	}
	defer tx.Rollback(ctx)
	var id int64
	var uid string
	if err := tx.QueryRow(ctx, createAttachmentMediaQuery, "private/"+storage).Scan(&id, &uid); err != nil {
		return domain.Attachment{}, err
	}
	if _, err := tx.Exec(ctx, createAttachmentQuery, id, owner, name, n, storage); err != nil {
		return domain.Attachment{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Attachment{}, err
	}
	keep = true
	return domain.Attachment{UID: uid, Name: name, Size: n, URL: "/api/attachments/" + uid}, nil
}

// Open открывает файл владельцу до прикрепления, участнику чата или читателю публичной записи.
func (r *AttachmentRepository) Open(ctx context.Context, uid string, viewer int64) (attachment.Content, domain.Attachment, error) {
	var a domain.Attachment
	var storage string
	err := r.pool.QueryRow(ctx, readAccessibleAttachmentQuery, uid, viewer).Scan(&a.UID, &a.Name, &a.Size, &storage)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.Attachment{}, ErrAttachmentNotFound
	}
	if err != nil {
		return nil, domain.Attachment{}, err
	}
	if filepath.Base(storage) != storage {
		return nil, domain.Attachment{}, fmt.Errorf("invalid attachment storage path")
	}
	f, err := os.Open(filepath.Join(r.dir, storage))
	if errors.Is(err, os.ErrNotExist) {
		return nil, domain.Attachment{}, ErrAttachmentNotFound
	}
	if err != nil {
		return nil, domain.Attachment{}, err
	}
	a.URL = "/api/attachments/" + a.UID
	return f, a, nil
}

// claimAttachments в одной транзакции прикрепляет ранее загруженные файлы их владельца.
func claimAttachments(ctx context.Context, tx pgx.Tx, kind string, targetID, ownerID int64, uids []string) ([]domain.Attachment, error) {
	if len(uids) > 5 {
		return nil, ErrInvalidAttachment
	}
	var insert, countQuery string
	switch kind {
	case "post":
		insert = insertPostMediaQuery
		countQuery = countPostMediaQuery
	case "comment":
		insert = insertCommentMediaQuery
		countQuery = countCommentMediaQuery
	case "message":
		insert = insertMessageMediaQuery
		countQuery = countMessageMediaQuery
	default:
		return nil, ErrInvalidAttachment
	}
	var existing int
	if err := tx.QueryRow(ctx, countQuery, targetID).Scan(&existing); err != nil {
		return nil, err
	}
	if existing+len(uids) > 5 {
		return nil, ErrInvalidAttachment
	}
	result := make([]domain.Attachment, 0, len(uids))
	for _, uid := range uids {
		var id int64
		var a domain.Attachment
		err := tx.QueryRow(ctx, claimAttachmentQuery, uid, ownerID).Scan(&id, &a.UID, &a.Name, &a.Size)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidAttachment
		}
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, insert, targetID, id); err != nil {
			return nil, err
		}
		a.URL = "/api/attachments/" + a.UID
		result = append(result, a)
	}
	return result, nil
}

func (r *PostRepository) AttachPostAttachments(ctx context.Context, posts []domain.Post) error {
	if len(posts) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(posts))
	indexes := make(map[int64][]int)
	for i := range posts {
		ids = append(ids, posts[i].ID)
		indexes[posts[i].ID] = append(indexes[posts[i].ID], i)
		posts[i].Attachments = nil
	}
	rows, err := r.pool.Query(ctx, listPostAttachmentsQuery, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var a domain.Attachment
		if err := rows.Scan(&id, &a.UID, &a.Name, &a.Size); err != nil {
			return err
		}
		a.URL = "/api/attachments/" + a.UID
		for _, i := range indexes[id] {
			posts[i].Attachments = append(posts[i].Attachments, a)
			posts[i].MediaCount = int64(len(posts[i].Attachments))
		}
	}
	return rows.Err()
}

func (r *MessageRepository) AttachMessageAttachments(ctx context.Context, messages []domain.Message, viewerID int64) error {
	if len(messages) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(messages))
	indexes := make(map[int64][]int)
	for i := range messages {
		ids = append(ids, messages[i].ID)
		indexes[messages[i].ID] = append(indexes[messages[i].ID], i)
		messages[i].Attachments = nil
	}
	rows, err := r.pool.Query(ctx, listMessageAttachmentsQuery, ids, viewerID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var a domain.Attachment
		if err := rows.Scan(&id, &a.UID, &a.Name, &a.Size); err != nil {
			return err
		}
		a.URL = "/api/attachments/" + a.UID
		for _, i := range indexes[id] {
			messages[i].Attachments = append(messages[i].Attachments, a)
		}
	}
	return rows.Err()
}
