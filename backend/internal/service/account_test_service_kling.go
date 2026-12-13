package service

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// testKlingAccountConnection probes a Kling relay account via its authenticated
// /v1/models JWT endpoint instead of falling through to the Claude tester.
func (s *AccountTestService) testKlingAccountConnection(c *gin.Context, account *Account) error {
	ctx := c.Request.Context()
	req, err := s.buildKlingUpstreamModelsRequest(ctx, account)
	if err != nil {
		return s.sendErrorAndEnd(c, err.Error())
	}

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.Flush()

	s.sendEvent(c, TestEvent{Type: "test_start", Model: "kling-v4"})

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	resp, err := s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	if err != nil {
		return s.sendErrorAndEnd(c, fmt.Sprintf("Request failed: %s", sanitizeUpstreamErrorMessage(err.Error())))
	}
	defer func() { _ = resp.Body.Close() }()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if readErr != nil {
		return s.sendErrorAndEnd(c, fmt.Sprintf("Failed to read Kling response: %s", readErr.Error()))
	}
	if resp.StatusCode != http.StatusOK {
		errMsg := fmt.Sprintf("API returned %d: %s", resp.StatusCode, truncateString(string(body), typeSafeTestMaxPreviewBytes))
		if (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) && s.accountRepo != nil {
			_ = s.accountRepo.SetError(ctx, account.ID, errMsg)
		}
		return s.sendErrorAndEnd(c, errMsg)
	}

	models, parseErr := extractKlingUpstreamModelIDs(body)
	summary := fmt.Sprintf("Kling relay connected (%s).", account.GetKlingBaseURL())
	if parseErr == nil && len(models) > 0 {
		summary = fmt.Sprintf("Kling relay connected (%d models: %s).", len(models), truncateString(strings.Join(models, ", "), 500))
	}
	s.sendEvent(c, TestEvent{Type: "content", Text: summary})
	s.sendEvent(c, TestEvent{Type: "test_complete", Success: true})
	return nil
}
