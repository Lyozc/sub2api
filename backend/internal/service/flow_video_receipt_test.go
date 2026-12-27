//go:build unit

package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type flowReceiptStub struct {
	openAIRecordUsageLogRepoStub
	envelope, state string
	paid            bool
	fail            string
}

func (r *flowReceiptStub) BeginFlowReceipt(_ context.Context, t FlowTask, e string) (bool, error) {
	if r.state != "" {
		return false, nil
	}
	r.envelope, r.state = e, t.Status
	return true, nil
}
func (r *flowReceiptStub) AdvanceFlowReceipt(_ context.Context, t FlowTask, from, e string) error {
	if r.state != from || t.Status == r.fail {
		return errors.New("write failure")
	}
	r.envelope, r.state = e, t.Status
	return nil
}
func (r *flowReceiptStub) ReadFlowReceipt(context.Context, int64, int64, string) (string, bool, error) {
	return r.envelope, r.paid, nil
}

func TestFlowReceiptsSurviveRestartAndSettlementFailures(t *testing.T) {
	ctx := context.Background()
	store := &flowReceiptStub{}
	debit := &openAIRecordUsageBillingRepoStub{}
	account := &Account{ID: 91, Type: AccountTypeAPIKey, Platform: PlatformFlow}
	gateway := func() *OpenAIGatewayService {
		s := newOpenAIRecordUsageServiceWithBillingRepoForTest(store, debit, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
		s.cfg.JWT.Secret = "test-only"
		s.accountRepo = &openAIRecordUsageAccountRepoStub{account: account}
		return s
	}
	s := gateway()
	group := &Group{ID: 4, Platform: PlatformFlow, RateMultiplier: 1}
	key := &APIKey{ID: 5, UserID: 6, Group: group, GroupID: &group.ID, User: &User{ID: 6}}
	task := FlowTask{ID: "flow_" + strings.Repeat("a", 32), Status: "processing", UserID: 6, GroupID: 4, APIKeyID: 5, AccountID: 91, Model: "veo-3.1-fast", Duration: 4, Resolution: "720p", CreatedAt: time.Now().Add(-time.Minute), UpstreamModel: "veo-3.1-fast-4s-landscape", Hash: "hash", TotalCost: 40, ActualCost: 37}
	ok, err := s.BeginFlowTask(ctx, task)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = s.BeginFlowTask(ctx, task)
	require.NoError(t, err)
	require.False(t, ok)
	task.Status, task.URL, task.GeneratedAt = "settling", "https://example.invalid/file?signed=private", time.Now()
	store.fail = "settling"
	require.Error(t, s.SaveFlowTask(ctx, task))
	require.Zero(t, debit.calls)
	require.Equal(t, "processing", store.state)
	store.fail = ""
	require.NoError(t, s.SaveFlowTask(ctx, task))
	require.NotContains(t, store.envelope, "signed=private")
	s = gateway()
	restored, found, err := s.LoadFlowTask(ctx, 4, 6, task.ID)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "settling", restored.Status)
	require.Equal(t, task.URL, restored.URL)
	_, _, err = s.LoadFlowTask(ctx, 4, 9, task.ID)
	require.Error(t, err, "even a misplaced encrypted receipt must not cross users")
	wrongKey := *key
	wrongKey.ID++
	_, err = s.RecoverFlowTask(ctx, restored, &wrongKey, nil)
	require.Error(t, err)
	require.Zero(t, debit.calls)
	debit.err = errors.New("billing unavailable")
	_, err = s.RecoverFlowTask(ctx, restored, key, nil)
	require.Error(t, err)
	require.Zero(t, store.calls)
	require.Equal(t, "settling", store.state)
	first := debit.lastCmd
	require.NotNil(t, first)
	require.Equal(t, StableGrokVideoBillingRequestID(task.ID), first.RequestID)
	require.Equal(t, task.ActualCost, first.BalanceCost)
	debit.err = nil
	store.fail = "completed"
	_, err = s.RecoverFlowTask(ctx, restored, key, nil)
	require.Error(t, err)
	require.Equal(t, first.RequestFingerprint, debit.lastCmd.RequestFingerprint)
	require.Equal(t, task.ActualCost, store.lastLog.ActualCost)
	store.paid = true
	recovered, found, err := gateway().LoadFlowTask(ctx, 4, 6, task.ID)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "completed", recovered.Status)
	require.Equal(t, task.URL, recovered.URL)
	_, err = s.RecoverFlowTask(ctx, recovered, key, nil)
	require.Error(t, err)
	require.Equal(t, 2, debit.calls)
}
