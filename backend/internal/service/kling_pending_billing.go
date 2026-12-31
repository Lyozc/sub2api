package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// KlingPendingBilling is the usage of a submission whose outcome video2api
// could not confirm (submission_unknown). Kling may or may not have accepted
// it, so it is billed only when a later status query shows that it succeeded.
type KlingPendingBilling struct {
	Model string            `json:"model"`
	Usage KlingRequestUsage `json:"usage"`
}

// The snapshot belongs to the submitting API key, so only that key's status
// queries can bill it.
func klingPendingBillingKey(taskID string, userID, apiKeyID int64) string {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" || userID <= 0 || apiKeyID <= 0 {
		return ""
	}
	return fmt.Sprintf("kling-unknown:%d:%d:%s", userID, apiKeyID, taskID)
}

// StoreKlingPendingBilling keeps the usage of an unconfirmed submission for
// as long as the relay keeps task bindings.
func (s *OpenAIGatewayService) StoreKlingPendingBilling(ctx context.Context, taskID string, userID, apiKeyID int64, pending KlingPendingBilling) error {
	if s == nil || s.cache == nil {
		return errors.New("kling pending billing cache is unavailable")
	}
	key := klingPendingBillingKey(taskID, userID, apiKeyID)
	if key == "" {
		return errors.New("kling pending billing key is invalid")
	}
	payload, err := json.Marshal(pending)
	if err != nil {
		return err
	}
	return s.cache.SetGrokVideoPendingBilling(ctx, key, payload, grokVideoPendingBillingTTL(s.cfg))
}

// ClaimKlingPendingBilling returns the stored usage of an unconfirmed
// submission once. It returns nil for tasks without a snapshot and for
// snapshots that were already claimed.
func (s *OpenAIGatewayService) ClaimKlingPendingBilling(ctx context.Context, taskID string, userID, apiKeyID int64) (*KlingPendingBilling, error) {
	if s == nil || s.cache == nil {
		return nil, errors.New("kling pending billing cache is unavailable")
	}
	key := klingPendingBillingKey(taskID, userID, apiKeyID)
	if key == "" {
		return nil, nil
	}
	payload, err := s.cache.GetGrokVideoPendingBilling(ctx, key)
	if err != nil || len(payload) == 0 {
		return nil, err
	}
	var pending KlingPendingBilling
	if err := json.Unmarshal(payload, &pending); err != nil {
		return nil, err
	}
	claimed, err := s.cache.ClaimGrokVideoBilled(ctx, key, grokVideoBilledClaimTTL(s.cfg))
	if err != nil || !claimed {
		return nil, err
	}
	return &pending, nil
}
