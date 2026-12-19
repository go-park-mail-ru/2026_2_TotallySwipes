package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"dating-app/services/matching/internal/model"
)

type SwipeRepository struct{ db *sql.DB }

func NewSwipeRepository(db *sql.DB) *SwipeRepository {

	return &SwipeRepository{db: db}
}

const lockSwipeOperationQuery = `
    SELECT pg_advisory_xact_lock(hashtextextended(
        'matching-operation:' || $1::bigint::text || ':' || $2::uuid::text, 0
    ))`

const lockSwipeQuery = `
    SELECT pg_advisory_xact_lock(hashtextextended(
        'matching-pair:' || LEAST($1::bigint, $2::bigint)::text || ':' || GREATEST($1::bigint, $2::bigint)::text, 0
    ))`

const getSwipeOperationQuery = `
    SELECT target_user_id, action, match_id, match_created, match_reason,
           balance_after, balance_version
    FROM public.swipe_operation
    WHERE user_id = $1 AND idempotency_key = $2::uuid`

const upsertSwipeQuery = `
    INSERT INTO swipe (target_profile_id, author_id, action)
    VALUES ($1, $2, $3)
    ON CONFLICT (author_id, target_profile_id)
    DO UPDATE SET action = EXCLUDED.action, updated_at = CURRENT_TIMESTAMP`

const selectSwipeMatchQuery = `
    SELECT id, creation_reason FROM public.match
    WHERE first_user_id = LEAST($1::bigint, $2::bigint)
      AND second_user_id = GREATEST($1::bigint, $2::bigint)`

const insertMutualMatchQuery = `
    INSERT INTO match (first_user_id, second_user_id, access_to_message, creation_reason, initiator_user_id)
    SELECT LEAST($1::bigint, $2::bigint), GREATEST($1::bigint, $2::bigint), TRUE, $4::text, $1::bigint
    WHERE EXISTS (
        SELECT 1 FROM swipe
        WHERE author_id = $2 AND target_profile_id = $3 AND action IN ('like', 'super_like')
    )
    ON CONFLICT (first_user_id, second_user_id) DO NOTHING
    RETURNING id`

const createSuperlikeMatchQuery = `
    INSERT INTO match (first_user_id, second_user_id, access_to_message, creation_reason, initiator_user_id)
    VALUES (LEAST($1::bigint, $2::bigint), GREATEST($1::bigint, $2::bigint), TRUE, $3, $1)
    ON CONFLICT (first_user_id, second_user_id) DO NOTHING
    RETURNING id`

const spendSuperlikeQuery = `
    UPDATE public.superlike_wallet
    SET balance = balance - 1, version = version + 1, updated_at = clock_timestamp()
    WHERE user_id = $1 AND balance > 0
    RETURNING balance, version`

const insertSwipeOperationQuery = `
    INSERT INTO public.swipe_operation
        (user_id, idempotency_key, target_user_id, action, match_id, match_created, match_reason,
         balance_after, balance_version)
    VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8, $9)
    RETURNING id`

const insertSuperlikeSpendQuery = `
    INSERT INTO public.superlike_operation
        (user_id, kind, delta, balance_after, balance_version, swipe_operation_id)
    VALUES ($1, 'spend', -1, $2, $3, $4)`

func (r *SwipeRepository) GetSwipeOperation(ctx context.Context, userID int64, key string) (*model.SwipeResult, error) {

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})

	if err != nil {
		return nil, fmt.Errorf("get swipe operation: begin: %w", err)
	}

	defer tx.Rollback()
	result, err := getSwipeOperation(ctx, tx, userID, key)

	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("get swipe operation: commit: %w", err)
	}

	return result, nil
}

func (r *SwipeRepository) SaveSwipeAndMatch(ctx context.Context, swipe *model.Swipe, authorProfileID, targetProfileID int64) (*model.SwipeResult, error) {

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})

	if err != nil {
		return nil, fmt.Errorf("save swipe: begin: %w", err)
	}

	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, lockSwipeOperationQuery, swipe.AuthorID, swipe.IdempotencyKey); err != nil {
		return nil, fmt.Errorf("save swipe: lock operation: %w", err)
	}

	result, err := getSwipeOperation(ctx, tx, swipe.AuthorID, swipe.IdempotencyKey)

	if err != nil {
		return nil, err
	}

	if result != nil {

		if result.TargetID != swipe.TargetID || result.Action != swipe.Action {
			return nil, model.ErrIdempotencyConflict
		}

		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("save swipe: commit repeat: %w", err)
		}

		return result, nil
	}

	if _, err := tx.ExecContext(ctx, lockSwipeQuery, swipe.AuthorID, swipe.TargetID); err != nil {
		return nil, fmt.Errorf("save swipe: lock pair: %w", err)
	}

	result = &model.SwipeResult{TargetID: swipe.TargetID, Action: swipe.Action}

	if swipe.Action != model.SwipeDislike {
		result.Match, err = getSwipeMatch(ctx, tx, swipe.AuthorID, swipe.TargetID)

		if err != nil {
			return nil, err
		}
	}

	if swipe.Action == model.SwipeSuperLike {

		if result.Match != nil {
			return nil, model.ErrMatchAlreadyExists
		}

		err = tx.QueryRowContext(ctx, spendSuperlikeQuery, swipe.AuthorID).Scan(&result.Superlikes.Balance, &result.Superlikes.Version)

		if errors.Is(err, sql.ErrNoRows) {
			balance, readErr := getSwipeBalance(ctx, tx, swipe.AuthorID)

			if readErr != nil {
				return nil, readErr
			}

			return nil, &model.InsufficientSuperlikesError{Balance: balance}
		}

		if err != nil {
			return nil, fmt.Errorf("save swipe: spend superlike: %w", err)
		}
	} else {
		result.Superlikes, err = getSwipeBalance(ctx, tx, swipe.AuthorID)

		if err != nil {
			return nil, err
		}
	}

	if _, err := tx.ExecContext(ctx, upsertSwipeQuery, targetProfileID, swipe.AuthorID, string(swipe.Action)); err != nil {
		return nil, fmt.Errorf("save swipe: upsert: %w", err)
	}

	if swipe.Action == model.SwipeSuperLike {
		matchID, err := createSuperlikeMatch(ctx, tx, swipe.AuthorID, swipe.TargetID)

		if err != nil {
			return nil, err
		}

		result.Match = &model.SwipeMatch{MatchID: matchID, Created: true, Reason: model.MatchCreationReasonSuperLike}
	} else if swipe.Action == model.SwipeLike && result.Match == nil {
		result.Match, err = createMutualSwipeMatch(ctx, tx, swipe.AuthorID, swipe.TargetID, authorProfileID)

		if err != nil {
			return nil, err
		}
	}

	var matchID, reason any
	var created bool

	if result.Match != nil {
		matchID, reason, created = result.Match.MatchID, string(result.Match.Reason), result.Match.Created
	}

	var operationID int64
	err = tx.QueryRowContext(ctx, insertSwipeOperationQuery,
		swipe.AuthorID, swipe.IdempotencyKey, swipe.TargetID, string(swipe.Action), matchID, created, reason,
		result.Superlikes.Balance, result.Superlikes.Version).Scan(&operationID)

	if err != nil {
		return nil, fmt.Errorf("save swipe: insert operation: %w", err)
	}

	if swipe.Action == model.SwipeSuperLike {

		if _, err := tx.ExecContext(ctx, insertSuperlikeSpendQuery,
			swipe.AuthorID, result.Superlikes.Balance, result.Superlikes.Version, operationID); err != nil {
			return nil, fmt.Errorf("save swipe: insert spend operation: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("save swipe: commit: %w", err)
	}

	return result, nil
}

func createSuperlikeMatch(ctx context.Context, tx *sql.Tx, authorID, targetID int64) (int64, error) {

	var matchID int64
	err := tx.QueryRowContext(ctx, createSuperlikeMatchQuery, authorID, targetID, string(model.MatchCreationReasonSuperLike)).Scan(&matchID)

	if errors.Is(err, sql.ErrNoRows) {
		return 0, model.ErrMatchAlreadyExists
	}

	if err != nil {
		return 0, fmt.Errorf("create superlike match: %w", err)
	}

	return matchID, nil
}

func createMutualSwipeMatch(ctx context.Context, tx *sql.Tx, authorID, targetID, authorProfileID int64) (*model.SwipeMatch, error) {

	var matchID int64
	err := tx.QueryRowContext(ctx, insertMutualMatchQuery,
		authorID, targetID, authorProfileID, string(model.MatchCreationReasonMutualLike)).Scan(&matchID)

	if errors.Is(err, sql.ErrNoRows) {
		return getSwipeMatch(ctx, tx, authorID, targetID)
	}

	if err != nil {
		return nil, fmt.Errorf("create mutual match: %w", err)
	}

	return &model.SwipeMatch{MatchID: matchID, Created: true, Reason: model.MatchCreationReasonMutualLike}, nil
}

func getSwipeMatch(ctx context.Context, tx *sql.Tx, authorID, targetID int64) (*model.SwipeMatch, error) {

	var match model.SwipeMatch
	err := tx.QueryRowContext(ctx, selectSwipeMatchQuery, authorID, targetID).Scan(&match.MatchID, &match.Reason)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("get swipe match: %w", err)
	}

	return &match, nil
}

func getSwipeBalance(ctx context.Context, tx *sql.Tx, userID int64) (model.SuperlikesBalance, error) {

	var balance model.SuperlikesBalance
	err := tx.QueryRowContext(ctx, getSuperlikesBalanceQuery, userID).Scan(&balance.Balance, &balance.Version)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return balance, fmt.Errorf("get swipe balance: %w", err)
	}

	return balance, nil
}

func getSwipeOperation(ctx context.Context, tx *sql.Tx, userID int64, key string) (*model.SwipeResult, error) {

	result := model.SwipeResult{Replayed: true}
	var matchID sql.NullInt64
	var reason sql.NullString
	var created bool
	err := tx.QueryRowContext(ctx, getSwipeOperationQuery, userID, key).Scan(
		&result.TargetID, &result.Action, &matchID, &created, &reason, &result.Superlikes.Balance, &result.Superlikes.Version)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("get swipe operation: %w", err)
	}

	if matchID.Valid {
		result.Match = &model.SwipeMatch{MatchID: matchID.Int64, Created: created, Reason: model.MatchCreationReason(reason.String)}
	}

	return &result, nil
}
