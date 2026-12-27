package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// The same PostgreSQL database owns the receipt and the unique debit record.
// An accepted debit remains observable even if the worker dies before it
// acknowledges the completed state. Never let an expired id buy a second job
// with the original debit.
var _ service.FlowTaskStore = (*usageLogRepository)(nil)

func (r *usageLogRepository) BeginFlowReceipt(ctx context.Context, t service.FlowTask, envelope string) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
 WITH expired AS (
   DELETE FROM flow_video_receipts WHERE task_id IN (
     SELECT task_id FROM flow_video_receipts WHERE expires_at <= NOW()
     ORDER BY expires_at LIMIT 100 FOR UPDATE SKIP LOCKED
   )
 )
 INSERT INTO flow_video_receipts (task_id,group_id,user_id,api_key_id,state,envelope,expires_at)
 SELECT $1::text,$2,$3,$4,'processing',$5,NOW()+INTERVAL '24 hours'
 WHERE NOT EXISTS (SELECT 1 FROM usage_billing_dedup WHERE request_id=$6 AND api_key_id=$4)
 AND NOT EXISTS (SELECT 1 FROM usage_billing_dedup_archive WHERE request_id=$6 AND api_key_id=$4)
 ON CONFLICT (task_id) DO NOTHING`, t.ID, t.GroupID, t.UserID, t.APIKeyID, envelope, service.StableGrokVideoBillingRequestID(t.ID))
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (r *usageLogRepository) AdvanceFlowReceipt(ctx context.Context, t service.FlowTask, from, envelope string) error {
	// Retries after an ambiguous commit can acknowledge the same transition.
	// A delayed worker must never turn a settled job back into a pending job.
	result, err := r.db.ExecContext(ctx, `
 UPDATE flow_video_receipts SET state=$5, envelope=$6, expires_at=NOW()+INTERVAL '24 hours'
 WHERE task_id=$1 AND group_id=$2 AND user_id=$3 AND api_key_id=$4
 AND state IN ($7,$5) AND expires_at>NOW()`, t.ID, t.GroupID, t.UserID, t.APIKeyID, t.Status, envelope, from)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return errors.New("flow receipt not found or already finalized")
	}
	return err
}

func (r *usageLogRepository) ReadFlowReceipt(ctx context.Context, gid, uid int64, id string) (envelope string, settled bool, err error) {
	err = r.db.QueryRowContext(ctx, `
 SELECT t.envelope, t.state='settling' AND (
   EXISTS (SELECT 1 FROM usage_billing_dedup d WHERE d.request_id=$4 AND d.api_key_id=t.api_key_id)
   OR EXISTS (SELECT 1 FROM usage_billing_dedup_archive d WHERE d.request_id=$4 AND d.api_key_id=t.api_key_id)
 ) FROM flow_video_receipts t WHERE t.task_id=$1 AND t.group_id=$2 AND t.user_id=$3 AND expires_at>NOW()`, id, gid, uid, service.StableGrokVideoBillingRequestID(id)).Scan(&envelope, &settled)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return
}
