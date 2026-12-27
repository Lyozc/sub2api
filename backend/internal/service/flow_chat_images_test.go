//go:build unit

package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestFlowChatImageBilling(t *testing.T) {
	const picture = "![Generated Image](https://example.invalid/output.png)"
	const inline = "![Generated Image](data:image/jpeg;base64,YWJj)"
	for _, stream := range []bool{false, true} {
		for _, tc := range []struct {
			model, content, tiers string
			want                  map[string]int
			cost                  float64
		}{
			{"nano-banana-3", picture, `["1K"]`, map[string]int{"1K": 1}, 0.5},
			{"nano-banana-pro", inline, `["2K"]`, map[string]int{"2K": 1}, 1},
			{"gemini-3.1-flash-image", picture + "\n\n" + inline, `["4K","4K"]`, map[string]int{"4K": 2}, 3},
			{"nano-banana-2.1", picture + "\n" + inline, `["8K","1K"]`, map[string]int{"8K": 1, "1K": 1}, 3.5},
			{"nano-banana-3", "plain text", `[]`, nil, 0},
			{"nano-banana-3", picture, `null`, nil, 0},
			{"nano-banana-3", picture, `["1K","2K"]`, nil, 0},
		} {
			t.Run(fmt.Sprintf("%s/%v/%s", tc.model, stream, tc.tiers), func(t *testing.T) {
				body := fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":"test"}],"stream":%t,"n":4,"size":"8K"}`, tc.model, stream)
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
				key, ct := "message", "application/json"
				if stream {
					key, ct = "delta", "text/event-stream"
				}
				response := fmt.Sprintf(`{"id":"chatcmpl-test","model":%q,"choices":[{"index":0,%q:{"role":"assistant","content":%q},"finish_reason":"stop"}],"flow2api_image_sizes":%s}`, tc.model, key, tc.content, tc.tiers)
				if stream {
					progress := fmt.Sprintf(`{"model":%q,"choices":[{"index":0,"delta":{"reasoning_content":%q}}]}`, tc.model, picture)
					response = "data: " + progress + "\n\ndata: " + response + "\n\ndata: " + response + "\n\ndata: [DONE]\n\n"
				}
				up := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{ct}}, Body: io.NopCloser(strings.NewReader(response))}}
				account := rawChatCompletionsTestAccount()
				gw := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: up}
				result, err := gw.forwardAsRawChatCompletions(context.Background(), c, account, []byte(body), "")
				require.NoError(t, err)
				require.Contains(t, rec.Body.String(), strings.Split(tc.content, "\n")[0])
				require.Equal(t, tc.model, result.UpstreamResponseModel)
				require.False(t, result.ImageEndpoint)
				require.False(t, result.ImageCountUnmeasured, "Flow only charges for verified deliveries")
				logs, users := &openAIRecordUsageLogRepoStub{inserted: true}, &openAIRecordUsageUserRepoStub{}
				svc := newOpenAIRecordUsageServiceForTest(logs, users, &openAIRecordUsageSubRepoStub{}, nil)
				group := &Group{ID: 16, Platform: PlatformOpenAI, AllowImageGeneration: true, ImageCountBilling: true, RateMultiplier: 0.25, ImageRateIndependent: true, ImageRateMultiplier: 1,
					ImagePrice1K: f64p(0.5), ImagePrice2K: f64p(1), ImagePrice4K: f64p(1.5), ImagePrice8K: f64p(3)}
				svc.resolver = NewModelPricingResolver(nil, svc.billingService)
				if tc.cost == 0 {
					// Upstream charges one unit for unmetered Chat. That fallback
					// must not invent a Flow delivery when fixed pricing is enabled.
					group.ModelPricing = []ChannelModelPricing{{Models: []string{tc.model}, BillingMode: BillingModeImage, PerRequestPrice: f64p(3)}}
				}
				err = svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: result, Account: account, User: &User{ID: 42}, APIKey: &APIKey{ID: 9, GroupID: &group.ID, Group: group}, InboundEndpoint: "/v1/chat/completions", UpstreamEndpoint: "/v1/chat/completions"})
				require.NoError(t, err)
				require.Equal(t, 1, logs.calls)
				row := logs.lastLog
				require.Equal(t, tc.cost, row.ActualCost)
				require.Equal(t, tc.cost, row.TotalCost)
				require.False(t, *row.UpstreamModelMismatch)
				require.Equal(t, tc.want, row.ImageSizeBreakdown)
				if tc.cost == 0 {
					require.Zero(t, row.ImageCount)
					require.Zero(t, users.deductCalls)
					return
				}
				count := 0
				for _, n := range tc.want {
					count += n
				}
				require.Equal(t, count, row.ImageCount)
				require.Equal(t, "image", *row.BillingMode)
				require.Equal(t, ImageSizeSourceOutput, *row.ImageSizeSource)
				require.Equal(t, 1, users.deductCalls)
				require.Equal(t, tc.cost, users.lastAmount)
			})
		}
	}
}

func TestFlowChatImageEvidence(t *testing.T) {
	const model = "nano-banana-3"
	const frame = `{"model":"nano-banana-3","flow2api_image_sizes":["1K","4K"],"choices":[{"message":{"content":"![Generated Image](https://example.invalid/1)"},"finish_reason":"stop"},{"message":{"content":"![Generated Image](https://example.invalid/2)"},"finish_reason":"stop"}]}`
	for _, bridge := range []bool{true, false} {
		var images flowChatImages
		images.observe([]byte(frame), model, false, bridge)
		want := []string{"1K", "4K"}
		if bridge {
			want = want[:1]
		}
		require.Equal(t, want, images.apply(&OpenAIForwardResult{}).ImageOutputSizes)
		require.Zero(t, images.apply(&OpenAIForwardResult{Usage: OpenAIUsage{OutputTokens: 12}}).ImageCount)
		images.observe([]byte(`{"error":{"message":"failed"}}`), model, true, false)
		require.Zero(t, images.apply(&OpenAIForwardResult{}).ImageCount)
	}
	for _, invalid := range []string{
		strings.Replace(frame, "stop", "length", 1), strings.Replace(frame, "1K", "auto", 1),
		strings.Replace(frame, `,"4K"`, "", 1), strings.Replace(frame, "![Generated Image]", "text", 1),
		strings.Replace(frame, "message", "delta", 1), frame[:len(frame)-1],
	} {
		var images flowChatImages
		images.observe([]byte(invalid), model, false, false)
		require.Zero(t, images.apply(&OpenAIForwardResult{}).ImageCount)
	}
	var text flowChatImages
	text.observe([]byte(frame), "gpt-5.4", false, false)
	require.Zero(t, text.apply(&OpenAIForwardResult{}).ImageCount)
}

func TestFlowChatImageBridges(t *testing.T) {
	const m = "nano-banana-3"
	for _, stream := range []bool{true, false} {
		for _, responses := range []bool{true, false} {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
			beginUpstreamResponseModelObservation(c)
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig()}
			body := `{"model":"nano-banana-3","flow2api_image_sizes":["2K"],"choices":[{"index":0,"message":{"role":"assistant","content":"![Generated Image](https://example.invalid/a)"},"finish_reason":"stop"}]}`
			if stream {
				body = "data: " + strings.Replace(body, `"message"`, `"delta"`, 1) + "\n\ndata: [DONE]\n\n"
			}
			resp := &http.Response{Header: http.Header{}, StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}
			account := rawChatCompletionsTestAccount()
			var result *OpenAIForwardResult
			var err error
			switch {
			case stream && responses:
				result, err = svc.streamChatCompletionsAsResponses(c, resp, account, m, nil, nil, false, nil, m, m, nil, nil, time.Now())
			case stream:
				result, err = svc.streamChatCompletionsAsAnthropic(c, resp, account, m, m, m, nil, nil, time.Now())
			case responses:
				result, err = svc.bufferChatCompletionsAsResponses(c, resp, account, m, nil, nil, false, nil, m, m, nil, nil, time.Now())
			default:
				result, err = svc.bufferChatCompletionsAsAnthropic(c, resp, account, m, m, m, nil, nil, time.Now())
			}
			require.NoError(t, err)
			require.False(t, result.ImageCountUnmeasured)
			require.Equal(t, 1, result.ImageCount)
			require.Equal(t, []string{"2K"}, result.ImageOutputSizes)
		}
	}
}
