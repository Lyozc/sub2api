package service

import (
	"net/http"
	"strings"

	"github.com/tidwall/gjson"
)

// The image endpoints create paid work. A generic 503 page may have been
// produced by a proxy after acceptance. Rotate only on an explicit capacity
// rejection before any job or output was issued.
func imageRequestRejected(status int, body []byte) bool {
	code := strings.ToLower(gjson.GetBytes(body, "error.code").String() + " " + gjson.GetBytes(body, "error.type").String())
	return isOpenAIImagesContentPolicyRefusal(code+" "+extractUpstreamErrorMessage(body)) ||
		strings.Contains(code, "safety_violation") || strings.Contains(code, "policy_violation") ||
		status >= 500 && (strings.Contains(code, "invalid_request") || strings.Contains(code, "validation_error") || strings.Contains(code, "invalid_parameter"))
}

func imageCapacityRejection(body []byte) bool {
	if !gjson.ValidBytes(body) || !gjson.GetBytes(body, "error").IsObject() || imageRequestRejected(http.StatusServiceUnavailable, body) {
		return false
	}
	for _, k := range []string{"id", "task_id", "job_id", "request_id", "data", "output", "result", "usage", "error.task_id", "error.job_id"} {
		if gjson.GetBytes(body, k).Exists() {
			return false
		}
	}
	if hit, _, _ := detectOpenAICyberPolicy(body); hit {
		return false
	}
	code := strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "error.code").String()))
	message := strings.ToLower(gjson.GetBytes(body, "error.message").String())
	for _, marker := range []string{"timeout", "timed out", "accepted", "processing", "submitted", "disconnect", "超时", "受理", "已提交"} {
		if strings.Contains(message, marker) {
			return false
		}
	}
	switch code {
	case "overloaded", "server_overloaded", "model_overloaded", "overloaded_error", "model_capacity_exceeded", "no_available_accounts", "no_available_channel", "capacity_exceeded":
		return true
	}
	for _, marker := range []string{"no available account", "no available channel", "no available capacity", "model is overloaded", "server is overloaded", "模型过载", "无可用渠道", "暂无可用账号"} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

func (s *OpenAIGatewayService) shouldFailoverImageHTTP(account *Account, status int, msg string, body []byte) bool {
	if imageRequestRejected(status, body) {
		return false
	}
	if status == http.StatusServiceUnavailable {
		return imageCapacityRejection(body)
	}
	return s.shouldFailoverOpenAIUpstreamResponse(account, status, msg, body)
}
