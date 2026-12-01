package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"dating-app/services/profile/internal/model"
)

const lockProfileByUserIDQuery = `SELECT id FROM profile WHERE user_id = $1 FOR UPDATE`

const insertPhotoQuery = `INSERT INTO photo (profile_id, storage_key, position) VALUES ($1, $2, $3)`

const deletePhotoQuery = `DELETE FROM photo WHERE id = $1`

const shiftPhotoPositionsQuery = `UPDATE photo SET position = position - 1, updated_at = CURRENT_TIMESTAMP
								  WHERE profile_id = $1 AND position > $2`

const reorderPhotosQuery = `UPDATE photo SET position = o.position, updated_at = CURRENT_TIMESTAMP
							FROM unnest($2::bigint[]) WITH ORDINALITY AS o(id, position)
							WHERE photo.id = o.id AND photo.profile_id = $1 AND photo.position <> o.position`

const selectTagsByNamesQuery = `SELECT id, name FROM tag WHERE name = ANY($1)`

const touchProfileQuery = `UPDATE profile SET updated_at = CURRENT_TIMESTAMP WHERE id = $1`

const selectProfileTagsQuery = `SELECT t.id, t.name FROM tag AS t
							    JOIN profile_tag AS pt ON pt.tag_id = t.id WHERE pt.profile_version_id = $1 ORDER BY t.id`

const selectProfilePhotosQuery = `SELECT id, storage_key, position FROM photo WHERE profile_id = $1 ORDER BY position`

const selectTagsByIDsQuery = `SELECT pt.profile_version_id, t.id, t.name
								  FROM profile_tag AS pt
								  JOIN tag AS t ON t.id = pt.tag_id
								  WHERE pt.profile_version_id = ANY($1::bigint[])
								  ORDER BY pt.profile_version_id, t.id`

const selectPhotosByIDsQuery = `SELECT profile_id, id, storage_key, position
								FROM photo
								WHERE profile_id = ANY($1::bigint[])
								ORDER BY profile_id, position`

const insertProfileTagsQuery = `INSERT INTO profile_tag (profile_version_id, tag_id)
								SELECT $1, tag_id
								FROM unnest($2::bigint[]) AS tags(tag_id)`

const profileSelect = profileSelectFrom + `
			WHERE p.user_id = $1`

// profileSelectFrom - выборка анкеты с актуальными версией, психопрофилем и городом, без условия WHERE.
const profileSelectFrom = `SELECT p.id, p.user_id, p.created_at, p.updated_at,
	       EXISTS (SELECT 1 FROM search_filter WHERE user_id = p.user_id), l.city,
	       v.id, v.recorded_at, v.name, v.birth_date, v.sex, v.dating_goal, v.about_me,
	       v.education, v.work, v.smoking, v.alcohol, v.height,
	       ps.id, ps.recorded_at,
	       ps.openness, ps.conscientiousness, ps.extraversion, ps.agreeableness, ps.neuroticism
		   FROM profile AS p
			LEFT JOIN LATERAL (
				SELECT * FROM profile_version WHERE profile_id = p.id ORDER BY revision DESC LIMIT 1
			) AS v ON true
			LEFT JOIN LATERAL (
				SELECT * FROM profile_psycho WHERE profile_id = p.id ORDER BY revision DESC LIMIT 1
			) AS ps ON true
			LEFT JOIN user_location AS l ON l.user_id = p.user_id`

// profilesByUserIDsQuery - анкеты пользователей из списка с необязательными фильтрами
// по подстроке имени ($2), возрасту ($3, $4 на дату $6) и полу ($5).
const profilesByUserIDsQuery = profileSelectFrom + `
			WHERE p.user_id = ANY($1::bigint[])
			AND ($2::text IS NULL OR v.name ILIKE '%' || $2::text || '%' ESCAPE '\')
			AND ($3::int IS NULL OR date_part('year', age($6::date, v.birth_date)) >= $3::int)
			AND ($4::int IS NULL OR date_part('year', age($6::date, v.birth_date)) <= $4::int)
			AND ($5::text IS NULL OR v.sex = $5::text)`

const feedSelectBase = `SELECT p.id, p.user_id, p.created_at, p.updated_at,
	       EXISTS (SELECT 1 FROM search_filter WHERE user_id = p.user_id), l.city,
	       v.id, v.recorded_at, v.name, v.birth_date, v.sex, v.dating_goal, v.about_me,
	       v.education, v.work, v.smoking, v.alcohol, v.height,
	       ps.id, ps.recorded_at,
	       ps.openness, ps.conscientiousness, ps.extraversion, ps.agreeableness, ps.neuroticism,  EXISTS (
				SELECT 1
				FROM swipe s
				JOIN profile viewer ON viewer.id = s.target_profile_id
				WHERE s.author_id = p.user_id
				AND viewer.user_id = $2
				AND s.action IN ('like', 'super_like')
			) AS liked_me FROM profile AS p
            JOIN public."user" AS candidate_user ON candidate_user.id = p.user_id
			LEFT JOIN LATERAL (
				SELECT * FROM profile_version WHERE profile_id = p.id ORDER BY revision DESC LIMIT 1
			) AS v ON true
			LEFT JOIN LATERAL (
				SELECT * FROM profile_psycho WHERE profile_id = p.id ORDER BY revision DESC LIMIT 1
			) AS ps ON true
			JOIN user_location AS l ON l.user_id = p.user_id
			JOIN user_location AS v_location ON v_location.user_id = $2
            LEFT JOIN user_location AS cursor_location ON cursor_location.user_id = $1
            WHERE p.user_id <> $2
            AND candidate_user.is_disabled = FALSE
			AND v.name IS NOT NULL AND v.birth_date IS NOT NULL AND v.sex IS NOT NULL
			AND v.dating_goal IS NOT NULL
			AND EXISTS (SELECT 1 FROM photo WHERE profile_id = p.id)
			AND EXISTS (SELECT 1 FROM search_filter WHERE user_id = p.user_id)
			AND NOT EXISTS (
				SELECT 1 FROM search_filter AS f WHERE f.user_id = $2
					AND ((f.sex <> 'all' AND f.sex <> v.sex)
					OR date_part('year', age($4::date, v.birth_date)) NOT BETWEEN f.age_from AND f.age_to))
			AND NOT EXISTS (
				SELECT 1 FROM swipe AS my_swipe
				WHERE my_swipe.author_id = $2
				AND my_swipe.target_profile_id = p.id)`

const feedSameCitySQL = feedSelectBase + `
    AND lower(btrim(l.city)) = lower(btrim(v_location.city))
    AND p.user_id > $1
    AND ($1 = 0 OR lower(btrim(cursor_location.city)) = lower(btrim(v_location.city)))
    ORDER BY p.user_id ASC LIMIT $3`

const feedOtherCitiesSQL = feedSelectBase + `
    AND lower(btrim(l.city)) <> lower(btrim(v_location.city))
    AND ($1 = 0 OR lower(btrim(cursor_location.city)) = lower(btrim(v_location.city)) OR p.user_id > $1)
    ORDER BY p.user_id ASC LIMIT $3`

type ProfileRepo struct {
	db *sql.DB
}

func NewProfileRepository(db *sql.DB) *ProfileRepo {
	return &ProfileRepo{db: db}
}

type rowScanner interface {
	Scan(dest ...any) error
}

// scanProfile разбирает строку profileSelect; теги и фото не загружает.
func scanCandidate(row rowScanner) (*model.FeedCandidate, error) {
	var c model.FeedCandidate
	var p model.Profile
	var versionID, psychoID *int64
	var versionRecordedAt, psychoRecordedAt *time.Time
	var psycho model.ProfilePsycho
	f := &p.CurrentVersion.ProfileFields

	err := row.Scan(&p.ID, &p.UserID, &p.CreatedAt, &p.UpdatedAt, &p.HasSearchFilter, &p.City,
		&versionID, &versionRecordedAt, &f.Name, &f.BirthDate, &f.Sex, &f.DatingGoal, &f.AboutMe,
		&f.Education, &f.Work, &f.Smoking, &f.Alcohol, &f.Height,
		&psychoID, &psychoRecordedAt,
		&psycho.Openness, &psycho.Conscientiousness, &psycho.Extraversion, &psycho.Agreeableness, &psycho.Neuroticism, &c.LikedMe,
	)
	if err != nil {
		return nil, err
	}

	if versionID != nil {
		p.CurrentVersion.ID = *versionID
		p.CurrentVersion.ProfileID = p.ID
		p.CurrentVersion.RecordedAt = *versionRecordedAt
	}
	if psychoID != nil {
		psycho.ID, psycho.ProfileID, psycho.RecordedAt = *psychoID, p.ID, *psychoRecordedAt
		p.CurrentPsycho = &psycho
	}

	p.Tags = make([]model.Tag, 0)
	p.Photos = make([]model.Photo, 0)
	c.Profile = p
	return &c, nil
}

func scanProfile(row rowScanner) (*model.Profile, error) {
	var p model.Profile
	var versionID, psychoID *int64
	var versionRecordedAt, psychoRecordedAt *time.Time
	var psycho model.ProfilePsycho
	f := &p.CurrentVersion.ProfileFields

	err := row.Scan(&p.ID, &p.UserID, &p.CreatedAt, &p.UpdatedAt, &p.HasSearchFilter, &p.City,
		&versionID, &versionRecordedAt, &f.Name, &f.BirthDate, &f.Sex, &f.DatingGoal, &f.AboutMe,
		&f.Education, &f.Work, &f.Smoking, &f.Alcohol, &f.Height,
		&psychoID, &psychoRecordedAt,
		&psycho.Openness, &psycho.Conscientiousness, &psycho.Extraversion, &psycho.Agreeableness, &psycho.Neuroticism,
	)
	if err != nil {
		return nil, err
	}

	if versionID != nil {
		p.CurrentVersion.ID = *versionID
		p.CurrentVersion.ProfileID = p.ID
		p.CurrentVersion.RecordedAt = *versionRecordedAt
	}
	if psychoID != nil {
		psycho.ID, psycho.ProfileID, psycho.RecordedAt = *psychoID, p.ID, *psychoRecordedAt
		p.CurrentPsycho = &psycho
	}
	p.Tags = make([]model.Tag, 0)
	p.Photos = make([]model.Photo, 0)
	return &p, nil
}

// GetByUserIDCurrentProfile загружает профиль с версией, психопрофилем, тегами и фото; нет профиля - model.ErrNotFound
func (r *ProfileRepo) GetByUserIDCurrentProfile(ctx context.Context, userID int64) (*model.Profile, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("get profile user_id=%d: begin read: %w", userID, err)
	}
	defer tx.Rollback()

	profile, err := loadProfileByUserID(ctx, tx, userID, false)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("get profile user_id=%d: commit read: %w", userID, err)
	}
	return profile, nil
}

// GetMatchedProfile загружает анкету targetID и id мэтча с viewerID; model.ErrNotFound, если мэтча или анкеты нет
func (r *ProfileRepo) GetMatchedProfile(ctx context.Context, viewerID, targetID int64) (*model.Profile, int64, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, 0, fmt.Errorf("get matched profile: begin read: %w", err)
	}
	defer tx.Rollback()

	var matchID int64
	err = tx.QueryRowContext(ctx, selectMatchedProfileIDQuery,
		viewerID, targetID).Scan(&matchID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, model.ErrNotFound
	}
	if err != nil {
		return nil, 0, fmt.Errorf("get matched profile: find match: %w", err)
	}

	profile, err := loadProfileByUserID(ctx, tx, targetID, false)
	if err != nil {
		return nil, 0, err
	}

	if err := tx.Commit(); err != nil {
		return nil, 0, fmt.Errorf("get matched profile: commit read: %w", err)
	}
	return profile, matchID, nil
}

// loadProfileByUserID читает профиль в транзакции; lock - заблокировать строку профиля
func loadProfileByUserID(ctx context.Context, tx *sql.Tx, userID int64, lock bool) (*model.Profile, error) {
	if lock {
		var id int64
		err := tx.QueryRowContext(ctx, lockProfileByUserIDQuery, userID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("lock profile user_id=%d: %w", userID, err)
		}
	}

	profile, err := scanProfile(tx.QueryRowContext(ctx, profileSelect, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get profile user_id=%d: %w", userID, err)
	}

	if err := loadRelations(ctx, tx, profile); err != nil {
		return nil, fmt.Errorf("get profile user_id=%d: %w", userID, err)
	}
	return profile, nil
}

// PatchProfile сохраняет новую версию анкеты; теги наследуются, если патч их не заменяет
func (r *ProfileRepo) PatchProfile(ctx context.Context, userID int64, patch *model.ProfilePatch) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("patch profile: begin transaction: %w", err)
	}
	defer tx.Rollback()

	current, err := loadProfileByUserID(ctx, tx, userID, true)
	if err != nil {
		return err
	}

	version := model.ProfileVersionInput{ProfileFields: patch.Apply(current.CurrentVersion.ProfileFields), Tags: current.Tags}
	if patch.Tags != nil {
		if version.Tags, err = findTags(ctx, tx, *patch.Tags); err != nil {
			return err
		}
	}

	if _, err := insertProfileVersion(ctx, tx, current.ID, &version); err != nil {
		return err
	}
	if err := touchProfile(ctx, tx, current.ID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("patch profile: commit transaction: %w", err)
	}
	return nil
}

// AddPhoto добавляет фото в конец списка; model.ErrPhotoLimit, если фото уже limit
func (r *ProfileRepo) AddPhoto(ctx context.Context, userID int64, storageKey string, limit int) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("add photo: begin transaction: %w", err)
	}
	defer tx.Rollback()

	profile, err := loadProfileByUserID(ctx, tx, userID, true)
	if err != nil {
		return err
	}
	if len(profile.Photos) >= limit {
		return model.ErrPhotoLimit
	}

	_, err = tx.ExecContext(ctx,
		insertPhotoQuery,
		profile.ID, storageKey, len(profile.Photos)+1)
	if err != nil {
		return fmt.Errorf("add photo profile_id=%d: %w", profile.ID, err)
	}

	if err := touchProfile(ctx, tx, profile.ID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("add photo: commit transaction: %w", err)
	}
	return nil
}

// DeletePhoto удаляет фото, сдвигает следующие и возвращает ключ файла
func (r *ProfileRepo) DeletePhoto(ctx context.Context, userID, photoID int64) (string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("delete photo: begin transaction: %w", err)
	}
	defer tx.Rollback()

	profile, err := loadProfileByUserID(ctx, tx, userID, true)
	if err != nil {
		return "", err
	}

	idx := -1
	for i, photo := range profile.Photos {
		if photo.ID == photoID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return "", model.ErrPhotoNotFound
	}
	if len(profile.Photos) == 1 && len(profile.Missing()) == 0 {
		return "", model.ErrLastPhoto
	}
	photo := profile.Photos[idx]

	if _, err := tx.ExecContext(ctx, deletePhotoQuery, photo.ID); err != nil {
		return "", fmt.Errorf("delete photo id=%d: %w", photo.ID, err)
	}
	_, err = tx.ExecContext(ctx,
		shiftPhotoPositionsQuery, profile.ID, photo.Position)
	if err != nil {
		return "", fmt.Errorf("shift photos profile_id=%d: %w", profile.ID, err)
	}

	if err := touchProfile(ctx, tx, profile.ID); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("delete photo: commit transaction: %w", err)
	}
	return photo.StorageKey, nil
}

// ReorderPhotos переставляет фото в порядке photoIDs; model.ErrPhotoOrderMismatch, если набор id не совпадает
func (r *ProfileRepo) ReorderPhotos(ctx context.Context, userID int64, photoIDs []int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("reorder photos: begin transaction: %w", err)
	}
	defer tx.Rollback()

	profile, err := loadProfileByUserID(ctx, tx, userID, true)
	if err != nil {
		return err
	}
	if len(photoIDs) != len(profile.Photos) {
		return model.ErrPhotoOrderMismatch
	}
	for _, photo := range profile.Photos {
		if !slices.Contains(photoIDs, photo.ID) {
			return model.ErrPhotoOrderMismatch
		}
	}

	_, err = tx.ExecContext(ctx,
		reorderPhotosQuery,
		profile.ID, photoIDs)
	if err != nil {
		return fmt.Errorf("reorder photos profile_id=%d: %w", profile.ID, err)
	}

	if err := touchProfile(ctx, tx, profile.ID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("reorder photos: commit transaction: %w", err)
	}
	return nil
}

// GetCandidatesByCursorAndLimit - страница заполненных анкет под фильтр пользователя; условие заполненности должно совпадать с model.Profile.Missing
func (r *ProfileRepo) GetCandidatesByCursorAndLimit(ctx context.Context, userID int64, limit int, cursor *int64) ([]model.FeedCandidate, *int64, error) {
	afterID := int64(0)
	if cursor != nil {
		afterID = *cursor
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, nil, fmt.Errorf("feed: begin read: %w", err)
	}
	defer tx.Rollback()

	candidates := make([]model.FeedCandidate, 0, limit+1)
	date := time.Now().Format(time.DateOnly)
	for _, query := range []string{feedSameCitySQL, feedOtherCitiesSQL} {
		remaining := limit + 1 - len(candidates)
		if remaining == 0 {
			break
		}
		batch, err := readFeedBatch(ctx, tx, afterID, userID, remaining, date, query)
		if err != nil {
			return nil, nil, err
		}
		candidates = append(candidates, batch...)
	}

	var nextCursor *int64
	if len(candidates) > limit {
		candidates = candidates[:limit]
		id := candidates[len(candidates)-1].Profile.UserID
		nextCursor = &id
	}

	byProfileID := make(map[int64]*model.Profile)
	byVersionID := make(map[int64]*model.Profile)
	for i := range candidates {
		p := &candidates[i].Profile

		byProfileID[p.ID] = p
		if p.CurrentVersion.ID != 0 {
			byVersionID[p.CurrentVersion.ID] = p
		}
	}

	if err := loadCandidateRelations(ctx, tx, byProfileID, byVersionID); err != nil {
		return nil, nil, fmt.Errorf("feed: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("feed: commit read: %w", err)
	}

	return candidates, nextCursor, nil
}

func loadCandidateRelations(ctx context.Context, tx *sql.Tx, byProfileID, byVersionID map[int64]*model.Profile) error {

	if len(byProfileID) == 0 {
		return nil
	}

	versionIDs := make([]int64, 0, len(byVersionID))
	for id := range byVersionID {
		versionIDs = append(versionIDs, id)
	}

	profileIDs := make([]int64, 0, len(byProfileID))
	for id := range byProfileID {
		profileIDs = append(profileIDs, id)
	}

	tagRows, err := tx.QueryContext(ctx, selectTagsByIDsQuery, versionIDs)
	if err != nil {
		return fmt.Errorf("select candidate tags: %w", err)
	}
	defer tagRows.Close()

	for tagRows.Next() {
		var versionID int64
		var tag model.Tag

		if err := tagRows.Scan(&versionID, &tag.ID, &tag.Name); err != nil {
			return fmt.Errorf("scan candidate tag: %w", err)
		}
		p := byVersionID[versionID]
		p.Tags = append(p.Tags, tag)
	}

	if err := tagRows.Err(); err != nil {
		return fmt.Errorf("read candidate tags: %w", err)
	}

	if err := tagRows.Close(); err != nil {
		return fmt.Errorf("close candidate tags: %w", err)
	}

	photoRows, err := tx.QueryContext(ctx, selectPhotosByIDsQuery, profileIDs)

	if err != nil {
		return fmt.Errorf("select candidate photos: %w", err)
	}
	defer photoRows.Close()

	for photoRows.Next() {
		var profileID int64
		var photo model.Photo

		if err := photoRows.Scan(&profileID, &photo.ID, &photo.StorageKey, &photo.Position); err != nil {
			return fmt.Errorf("scan candidate photo: %w", err)
		}

		p := byProfileID[profileID]
		p.Photos = append(p.Photos, photo)
	}

	if err := photoRows.Err(); err != nil {
		return fmt.Errorf("read candidate photos: %w", err)
	}

	if err := photoRows.Close(); err != nil {
		return fmt.Errorf("close candidate photos: %w", err)
	}

	return nil
}

// loadRelations дополняет профиль тегами актуальной версии и фотографиями.
func loadRelations(ctx context.Context, tx *sql.Tx, profile *model.Profile) error {
	if profile.CurrentVersion.ID != 0 {
		tags, err := loadTags(ctx, tx, profile.CurrentVersion.ID)
		if err != nil {
			return fmt.Errorf("load profile id=%d tags: %w", profile.ID, err)
		}
		profile.Tags = tags
	}

	photos, err := loadPhotos(ctx, tx, profile.ID)
	if err != nil {
		return fmt.Errorf("load profile id=%d photos: %w", profile.ID, err)
	}
	profile.Photos = photos
	return nil
}

// insertProfileVersion создаёт следующую ревизию профиля и сохраняет её теги.
func insertProfileVersion(ctx context.Context, tx *sql.Tx, profileID int64, v *model.ProfileVersionInput) (int64, error) {
	const query = `INSERT INTO profile_version (
	    profile_id, revision, name, birth_date, sex, dating_goal, about_me,
	    education, work, smoking, alcohol, height)
	    SELECT $1, COALESCE(MAX(revision), 0) + 1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
	    FROM profile_version WHERE profile_id = $1 RETURNING id`

	var versionID int64
	err := tx.QueryRowContext(ctx, query, profileID, v.Name, v.BirthDate, v.Sex, v.DatingGoal, v.AboutMe,
		v.Education, v.Work, v.Smoking, v.Alcohol, v.Height).Scan(&versionID)
	if err != nil {
		return 0, fmt.Errorf("insert profile version profile_id=%d: %w", profileID, err)
	}

	if len(v.Tags) > 0 {
		tagIDs := make([]int64, 0, len(v.Tags))

		for _, tag := range v.Tags {
			tagIDs = append(tagIDs, tag.ID)
		}

		_, err := tx.ExecContext(ctx, insertProfileTagsQuery, versionID, tagIDs)

		if err != nil {
			return 0, fmt.Errorf("insert profile tags version_id=%d: %w", versionID, err)
		}
	}

	return versionID, nil
}

func nullIfEmpty(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

// findTags возвращает теги в порядке names; model.ErrUnknownTag, если какого-то нет в справочнике
func findTags(ctx context.Context, tx *sql.Tx, names []string) ([]model.Tag, error) {
	tags := make([]model.Tag, 0, len(names))
	if len(names) == 0 {
		return tags, nil
	}

	rows, err := tx.QueryContext(ctx, selectTagsByNamesQuery, names)
	if err != nil {
		return nil, fmt.Errorf("find tags: %w", err)
	}
	defer rows.Close()

	ids := make(map[string]int64, len(names))
	for rows.Next() {
		var tag model.Tag
		if err := rows.Scan(&tag.ID, &tag.Name); err != nil {
			return nil, fmt.Errorf("find tags: %w", err)
		}
		ids[tag.Name] = tag.ID
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("find tags: %w", err)
	}

	for _, name := range names {
		id, ok := ids[name]
		if !ok {
			return nil, fmt.Errorf("find tag %q: %w", name, model.ErrUnknownTag)
		}
		tags = append(tags, model.Tag{ID: id, Name: name})
	}
	return tags, nil
}

func touchProfile(ctx context.Context, tx *sql.Tx, profileID int64) error {
	_, err := tx.ExecContext(ctx, touchProfileQuery, profileID)
	if err != nil {
		return fmt.Errorf("update profile id=%d timestamp: %w", profileID, err)
	}
	return nil
}

func loadTags(ctx context.Context, tx *sql.Tx, versionID int64) ([]model.Tag, error) {
	rows, err := tx.QueryContext(ctx,
		selectProfileTagsQuery, versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tags := make([]model.Tag, 0)
	for rows.Next() {
		var tag model.Tag
		if err := rows.Scan(&tag.ID, &tag.Name); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

func loadPhotos(ctx context.Context, tx *sql.Tx, profileID int64) ([]model.Photo, error) {
	rows, err := tx.QueryContext(ctx,
		selectProfilePhotosQuery, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	photos := make([]model.Photo, 0)
	for rows.Next() {
		var photo model.Photo
		if err := rows.Scan(&photo.ID, &photo.StorageKey, &photo.Position); err != nil {
			return nil, err
		}
		photos = append(photos, photo)
	}
	return photos, rows.Err()
}

const selectMatchedProfileIDQuery = `
		SELECT id FROM match
		WHERE first_user_id = LEAST($1::bigint, $2::bigint) AND second_user_id = GREATEST($1::bigint, $2::bigint)`

func readFeedBatch(ctx context.Context, tx *sql.Tx, afterID, userID int64, limit int, date string, query string) ([]model.FeedCandidate, error) {

	rows, err := tx.QueryContext(ctx, query, afterID, userID, limit, date)
	if err != nil {
		return nil, fmt.Errorf("feed: select profiles: %w", err)
	}
	defer rows.Close()

	candidates := make([]model.FeedCandidate, 0)
	for rows.Next() {
		candidate, err := scanCandidate(rows)
		if err != nil {
			return nil, fmt.Errorf("feed: scan profile: %w", err)
		}
		candidates = append(candidates, *candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("feed: read profiles: %w", err)
	}

	return candidates, nil
}

// likeEscaper экранирует спецсимволы шаблона LIKE, чтобы имя искалось как обычная подстрока.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// GetByUserIDs загружает анкеты пользователей из списка с тегами и фото, отбрасывая не подходящие под filter;
// пользователи без анкеты пропускаются, порядок результата совпадает с порядком userIDs.
func (r *ProfileRepo) GetByUserIDs(ctx context.Context, userIDs []int64, filter *model.ProfilesFilter) ([]model.Profile, error) {
	if len(userIDs) == 0 {
		return []model.Profile{}, nil
	}

	var name sql.NullString
	var ageFrom, ageTo sql.NullInt64
	var sex sql.NullString
	if filter != nil {
		if filter.Name != nil && *filter.Name != "" {
			name = sql.NullString{String: likeEscaper.Replace(*filter.Name), Valid: true}
		}
		if filter.AgeFrom != nil {
			ageFrom = sql.NullInt64{Int64: int64(*filter.AgeFrom), Valid: true}
		}
		if filter.AgeTo != nil {
			ageTo = sql.NullInt64{Int64: int64(*filter.AgeTo), Valid: true}
		}
		if filter.Sex != nil {
			sex = sql.NullString{String: string(*filter.Sex), Valid: true}
		}
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("get profiles batch: begin read: %w", err)
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, profilesByUserIDsQuery,
		userIDs, name, ageFrom, ageTo, sex, time.Now().Format(time.DateOnly))
	if err != nil {
		return nil, fmt.Errorf("get profiles batch: select: %w", err)
	}
	defer rows.Close()

	byUserID := make(map[int64]*model.Profile, len(userIDs))
	for rows.Next() {
		profile, err := scanProfile(rows)
		if err != nil {
			return nil, fmt.Errorf("get profiles batch: scan: %w", err)
		}
		byUserID[profile.UserID] = profile
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get profiles batch: read: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("get profiles batch: close: %w", err)
	}

	byProfileID := make(map[int64]*model.Profile, len(byUserID))
	byVersionID := make(map[int64]*model.Profile, len(byUserID))
	for _, p := range byUserID {
		byProfileID[p.ID] = p
		if p.CurrentVersion.ID != 0 {
			byVersionID[p.CurrentVersion.ID] = p
		}
	}
	if err := loadCandidateRelations(ctx, tx, byProfileID, byVersionID); err != nil {
		return nil, fmt.Errorf("get profiles batch: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("get profiles batch: commit read: %w", err)
	}

	profiles := make([]model.Profile, 0, len(byUserID))
	for _, id := range userIDs {
		if p, ok := byUserID[id]; ok {
			profiles = append(profiles, *p)
			delete(byUserID, id) // повтор ID во входном списке не дублирует анкету
		}
	}
	return profiles, nil
}
