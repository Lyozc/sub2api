package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// FlowTaskStore is implemented by the SQL usage repository. Redis-only
// deployments can read jobs accepted before upgrade but cannot start a new
// job without a durable place to put its result.
type FlowTaskStore interface {
	BeginFlowReceipt(context.Context, FlowTask, string) (bool, error)
	AdvanceFlowReceipt(context.Context, FlowTask, string, string) error
	ReadFlowReceipt(context.Context, int64, int64, string) (envelope string, settled bool, err error)
}

var errFlowStorage = errors.New("flow receipt storage unavailable")

func (s *OpenAIGatewayService) encodeFlowReceipt(t FlowTask) (FlowTaskStore, string, error) {
	repo, ok := s.usageLogRepo.(FlowTaskStore)
	cipher := newGatewayEnvelopeCipher(s.cfg, "flow-video")
	if !ok || cipher == nil || !flowID.MatchString(t.ID) || t.GroupID <= 0 || t.UserID <= 0 || t.APIKeyID <= 0 || t.AccountID <= 0 {
		return nil, "", errFlowStorage
	}
	raw, err := json.Marshal(t)
	if err != nil {
		return nil, "", err
	}
	encrypted, err := cipher.Encrypt(string(raw))
	return repo, encrypted, err
}

func (s *OpenAIGatewayService) BeginFlowTask(ctx context.Context, t FlowTask) (bool, error) {
	if t.Status != "processing" || t.URL != "" {
		return false, errFlowStorage
	}
	repo, envelope, err := s.encodeFlowReceipt(t)
	if err != nil {
		return false, err
	}
	return repo.BeginFlowReceipt(ctx, t, envelope)
}

func (s *OpenAIGatewayService) SaveFlowTask(ctx context.Context, t FlowTask) error {
	from := "processing"
	switch t.Status {
	case "completed":
		from = "settling"
	case "settling":
		if t.URL == "" || t.GeneratedAt.IsZero() {
			return errFlowStorage
		}
	case "failed":
	default:
		return errFlowStorage
	}
	repo, envelope, err := s.encodeFlowReceipt(t)
	if err != nil {
		return err
	}
	return repo.AdvanceFlowReceipt(ctx, t, from, envelope)
}

func (s *OpenAIGatewayService) LoadFlowTask(ctx context.Context, gid, uid int64, id string) (FlowTask, bool, error) {
	var t FlowTask
	if !flowID.MatchString(id) {
		return t, false, nil
	}
	if store, ok := s.usageLogRepo.(FlowTaskStore); ok {
		envelope, paid, err := store.ReadFlowReceipt(ctx, gid, uid, id)
		if err != nil {
			return t, false, err
		}
		if envelope != "" {
			cipher := newGatewayEnvelopeCipher(s.cfg, "flow-video")
			if cipher == nil {
				return t, false, errFlowStorage
			}
			plain, err := cipher.Decrypt(envelope)
			if err != nil || json.Unmarshal([]byte(plain), &t) != nil || t.GroupID != gid || t.UserID != uid || t.ID != id || t.APIKeyID <= 0 {
				return FlowTask{}, false, errFlowStorage
			}
			if paid && t.Status == "settling" {
				t.Status = "completed"
			}
		}
	}
	if t.ID == "" {
		// Jobs accepted by the previous version live for at most 24 hours.
		if s.cache == nil {
			return t, false, errFlowStorage
		}
		raw, err := s.cache.GetGrokVideoPendingBilling(ctx, fmt.Sprintf("flow:%d:%d:%s", gid, uid, id))
		if err != nil || len(raw) == 0 {
			return t, false, err
		}
		if err = json.Unmarshal(raw, &t); err != nil {
			return t, false, err
		}
		if t.Status == "settling" || t.APIKeyID != 0 {
			return FlowTask{}, false, errFlowStorage
		}
	}
	if t.Status == "processing" && time.Since(t.CreatedAt) > 20*time.Minute {
		t.Status = "failed"
	}
	return t, t.ID == id, nil
}

func (t FlowTask) AccessibleBy(key *APIKey) bool {
	return key != nil && key.GroupID != nil && (t.APIKeyID == 0 || (t.APIKeyID == key.ID && t.GroupID == *key.GroupID && t.UserID == key.UserID))
}

// A recovery request may only settle the original account, subscription and
// quote. A status lookup never re-submits the generation or uses its HTTP ID
// as a new billing key.
func (s *OpenAIGatewayService) RecoverFlowTask(ctx context.Context, t FlowTask, key *APIKey, updater APIKeyQuotaUpdater) (FlowTask, error) {
	if t.Status != "settling" || !t.AccessibleBy(key) || t.APIKeyID == 0 || key.User == nil || key.User.ID != t.UserID || key.Group == nil || key.Group.IsSubscriptionType() != (t.SubscriptionID > 0) {
		return t, errFlowStorage
	}
	account, err := s.accountRepo.GetByID(ctx, t.AccountID)
	if err != nil || account == nil || account.ID != t.AccountID || account.Platform != PlatformFlow {
		return t, errFlowStorage
	}
	var sub *UserSubscription
	if t.SubscriptionID > 0 {
		sub, err = s.userSubRepo.GetByID(ctx, t.SubscriptionID)
		if err != nil || sub == nil || sub.ID != t.SubscriptionID || sub.UserID != t.UserID || sub.GroupID != t.GroupID {
			return t, errFlowStorage
		}
	}
	usage := &OpenAIRecordUsageInput{APIKey: key, Account: account, User: key.User, Subscription: sub, APIKeyService: updater}
	return s.SettleFlowTask(ctx, t, usage)
}

func (s *OpenAIGatewayService) SettleFlowTask(ctx context.Context, t FlowTask, usage *OpenAIRecordUsageInput) (FlowTask, error) {
	if t.Status != "settling" || t.URL == "" || t.APIKeyID <= 0 || usage == nil || !t.AccessibleBy(usage.APIKey) || usage.Account == nil || usage.Account.ID != t.AccountID || s.usageBillingRepo == nil {
		return t, errFlowStorage
	}
	// Isolate client request IDs. The SQL debit and usage log are both unique
	// by the server-generated task ID and original API key.
	billing, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cost := &CostBreakdown{TotalCost: t.TotalCost, ActualCost: t.ActualCost, BillingMode: string(BillingModeVideo)}
	usage.InboundEndpoint = t.InboundEndpoint
	usage.UpstreamEndpoint = "/v1/chat/completions"
	usage.RequestPayloadHash = t.Hash
	usage.QuotaPlatform = PlatformFlow
	usage.PricingAt = t.CreatedAt
	usage.retryableSettlement = true
	usage.Result = &OpenAIForwardResult{Model: t.Model, BillingModel: t.Model, UpstreamModel: t.UpstreamModel, RequestID: t.ID, ResponseID: t.ID, Duration: t.GeneratedAt.Sub(t.CreatedAt), VideoCount: 1, VideoResolution: t.Resolution, VideoDurationSeconds: t.Duration, DreaminaQuoteCost: cost}
	if err := s.RecordUsage(billing, usage); err != nil {
		return t, err
	}
	completed := t
	completed.Status = "completed"
	if err := s.SaveFlowTask(ctx, completed); err != nil {
		return t, err
	}
	return completed, nil
}
