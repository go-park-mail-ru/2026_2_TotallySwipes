// Package onlineconf - клиент OnlineConf и вычислитель флагов, общий для сервисов и админки
package onlineconf

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"slices"
	"strconv"
)

const (
	ReasonGloballyDisabled = "globally_disabled"
	ReasonExcluded         = "excluded"
	ReasonIncluded         = "included"
	ReasonRollout          = "rollout"
	ReasonOutsideRollout   = "outside_rollout"
	ReasonAnonymous        = "anonymous"
)

// BucketCount - число корзин раскатки, процент p включает корзины [0, p*100)
const BucketCount = 10000

type Flag struct {
	Scope          string
	Name           string
	Enabled        bool
	RolloutPercent int
	RolloutSalt    string
	Include        []int64 // отсортирован по возрастанию
	Exclude        []int64 // отсортирован по возрастанию
}

type Result struct {
	Enabled   bool
	Reason    string
	Bucket    *int // только для rollout / outside_rollout
	Threshold *int // только для rollout / outside_rollout
}

// Bucket - стабильная корзина пользователя: uint32_be(sha256(["scope","name","salt","user_id"])[:4]) % 10000
func Bucket(scope, name, salt string, userID int64) int {
	input, _ := json.Marshal([]string{scope, name, salt, strconv.FormatInt(userID, 10)})
	sum := sha256.Sum256(input)
	return int(binary.BigEndian.Uint32(sum[:4]) % BucketCount)
}

// Evaluate считает флаг: глобальное выключение, исключение, включение, процент; userID <= 0 - гость
func Evaluate(f Flag, userID int64) Result {
	if !f.Enabled {
		return Result{Enabled: false, Reason: ReasonGloballyDisabled}
	}
	if userID <= 0 {
		return Result{Enabled: false, Reason: ReasonAnonymous}
	}
	if _, ok := slices.BinarySearch(f.Exclude, userID); ok {
		return Result{Enabled: false, Reason: ReasonExcluded}
	}
	if _, ok := slices.BinarySearch(f.Include, userID); ok {
		return Result{Enabled: true, Reason: ReasonIncluded}
	}

	bucket := Bucket(f.Scope, f.Name, f.RolloutSalt, userID)
	threshold := f.RolloutPercent * (BucketCount / 100)
	if bucket < threshold {
		return Result{Enabled: true, Reason: ReasonRollout, Bucket: &bucket, Threshold: &threshold}
	}
	return Result{Enabled: false, Reason: ReasonOutsideRollout, Bucket: &bucket, Threshold: &threshold}
}
