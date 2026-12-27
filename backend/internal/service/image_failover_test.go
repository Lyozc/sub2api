package service

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestImageFailoverBeforeAcceptanceOnly(t *testing.T) {
	svc := &OpenAIGatewayService{}
	for _, tc := range []struct {
		body   string
		rotate bool
	}{
		{`{"error":{"code":"server_overloaded","message":"capacity unavailable"}}`, true},
		{`{"error":{"message":"No available channel for model"}}`, true},
		{`{"error":{"code":"content_policy_violation","message":"server is overloaded"}}`, false},
		{`{"error":{"type":"invalid_request_error","code":"overloaded"}}`, false},
		{`{"error":{"code":"overloaded","message":"generation timed out"}}`, false},
		{`{"task_id":"existing","error":{"code":"overloaded"}}`, false},
		{`{"data":[{"url":"output"}],"error":{"code":"overloaded"}}`, false},
		{`{"error":{"message":"unknown response"}}`, false},
		{`<!DOCTYPE html><html>503</html>`, false},
	} {
		require.Equal(t, tc.rotate, svc.shouldFailoverImageHTTP(&Account{}, http.StatusServiceUnavailable, "", []byte(tc.body)), tc.body)
	}
}
