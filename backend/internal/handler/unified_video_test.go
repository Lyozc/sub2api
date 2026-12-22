//go:build unit

package handler

import (
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUnifiedVideoDreaminaPlan(t *testing.T) {
	body, err := unifiedDreaminaPlan([]byte(`{"model":"seedance_2.0","prompt":"moving light","aspect_ratio":"9:16","resolution":"720p","duration":5}`))
	require.NoError(t, err)
	require.JSONEq(t, `{"model":"seedance_2.0","mode":"t2v","content":[{"type":"text","text":"moving light"}],"ratio":"9:16","duration":5,"resolution":"720p"}`, string(body))
	for _, extra := range []string{`"approved_credit_ceiling":100`, `"content":[]`, `"image":{"url":"x"}`} {
		_, err = unifiedDreaminaPlan([]byte(`{"model":"seedance_2.0","prompt":"x","duration":5,"resolution":"720p",` + extra + `}`))
		require.Error(t, err)
	}
}
func TestUnifiedVideoReceipt(t *testing.T) {
	const id = "c89556f6-683f-49fd-8574-7282f40ad0f0"
	credits := 9
	price := 0.2
	task := dreaminaStudioTaskResponse{&service.DreaminaVideoTask{ID: id, Status: "pending", Relay: service.DreaminaRelayState{Phase: "awaiting_approval", MaxCredits: &credits}}, &price}
	raw, _ := json.Marshal(task)
	var replay any
	require.NoError(t, json.Unmarshal(raw, &replay))
	for _, v := range []any{task, replay} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set(unifiedDreaminaKey, true)
		writeDreaminaTask(c, v)
		require.JSONEq(t, `{"id":"dreamina:`+id+`","provider":"dreamina","status":"awaiting_approval","model":"","price_estimate":0.2,"max_credits":9}`, w.Body.String())
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	writeDreaminaTask(c, task)
	require.JSONEq(t, string(raw), w.Body.String())
	for in, out := range map[string]string{"succeeded": "completed", "failed": "failed", "running": "processing", "pending": "queued"} {
		task.Status = in
		task.Relay.Phase = ""
		w = httptest.NewRecorder()
		c, _ = gin.CreateTestContext(w)
		c.Set(unifiedDreaminaKey, true)
		writeDreaminaTask(c, task)
		require.Equal(t, out, gjson.Get(w.Body.String(), "status").String())
	}
}
func TestUnifiedVideoInvalidInputs(t *testing.T) {
	h := &OpenAIGatewayHandler{}
	for _, input := range []string{`{}`, `{"model":"kling-v3","model_name":"kling-v4"}`, `{"model":"kling-v3","duration":99,"prompt":"x"}`, `{"model":"seedance_2.0","prompt":"x","approved_credit_ceiling":999}`} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(input))
		h.UnifiedKlingVideo(c)
		require.Equal(t, 400, w.Code)
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "request_id", Value: "muse_task"}}
	h.UnifiedVideoApprove(c)
	require.Equal(t, 404, w.Code)
}
