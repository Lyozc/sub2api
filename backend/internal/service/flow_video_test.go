//go:build unit

package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestFlowVideoPlan(t *testing.T) {
	for _, tc := range []struct{ body, model string }{
		{`{"model":"veo-3.1-lite","prompt":"Sunrise","duration":4}`, "veo-3.1-lite-4s-landscape"},
		{`{"model":"omni-1.2-flash","prompt":"Sunrise","duration":3,"aspect_ratio":"9:16","resolution":"360p"}`, "omni-1.2-flash-3s-portrait-360p"},
		{`{"model":"veo-3.1-fast","prompt":"Sunrise","duration":8,"source_task_id":"flow_1234567890abcdef1234567890abcdef"}`, "veo-3.1-fast-extend-8s-landscape"},
	} {
		p, err := ParseFlowPlan([]byte(tc.body))
		require.NoError(t, err)
		payload, err := p.Payload("media-1")
		require.NoError(t, err)
		require.Equal(t, tc.model, gjson.GetBytes(payload, "model").Str)
		require.True(t, gjson.GetBytes(payload, "stream").Bool())
		if p.SourceID != "" {
			require.Equal(t, "extend://media-1", gjson.GetBytes(payload, "messages.0.content.1.image_url.url").Str)
		}
	}
	for _, extra := range []string{`"duration":5`, `"duration":8,"resolution":"1080p"`, `"duration":8,"video_mode":"reference"`, `"duration":8,"source_task_id":"media-1"`, `"duration":8,"image":{"url":"https://example.com"}`, `"duration":4,"duration":6`, `"duration":4,"messages":[]`} {
		_, err := ParseFlowPlan([]byte(`{"model":"veo-3.1-quality","prompt":"Sunrise",` + extra + "}"))
		require.Error(t, err)
	}
}

func TestFlowGoogleDelivery(t *testing.T) {
	const path = "/video/12345678-1234-1234-1234-123456789abc"
	const src = "https://flow-content.google" + path + "?a=one&b=two%2Fthree"
	got, err := flowOutputURL("http://example.com/v1", src)
	require.NoError(t, err)
	require.Equal(t, src, got)
	for _, bad := range []string{"http://flow-content.google" + path, "https://flow-content.google:8443" + path, "https://flow-content.google.example" + path, "https://flow-content.google/video/../abc", "https://flow-content.google/other" + path} {
		_, err = flowOutputURL("https://example.com", bad)
		require.Error(t, err)
	}
}

func TestFlowOutput(t *testing.T) {
	src, id, err := readFlowStream(strings.NewReader(`data: {"choices":[{"delta":{"content":"<video src='/tmp/test.mp4' "}}]}
data: {"choices":[{"delta":{"content":"data-media-id='abcd-123' controls></video>"}}]}
data: [DONE]
`))
	require.NoError(t, err)
	require.Equal(t, "abcd-123", id)
	u, err := flowOutputURL("http://example.org:38000/v1", src)
	require.NoError(t, err)
	require.Equal(t, "http://example.org:38000/tmp/test.mp4", u)
	for _, bad := range []string{"http://127.0.0.1/private", "https://untrusted.example/path", "https://storage.googleapis.com.evil.test/file", "/tmp/../foo.mp4"} {
		_, err := flowOutputURL("https://example.com", bad)
		require.Error(t, err)
	}
	_, _, err = readFlowStream(strings.NewReader(`data: {"error":{"message":"failed"}}`))
	require.Error(t, err)
}

func TestFlowStreamAndAuthenticatedDownload(t *testing.T) {
	a := grokMediaContentTestAccount()
	a.Platform = PlatformFlow
	require.False(t, a.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityChatCompletions))
	const output = "https://flow-content.google/video/12345678-1234-1234-1234-123456789abc?sig=test&exp=123"
	up := &grokMediaContentUpstreamStub{response: grokMediaContentStatusResponse(`data: {"choices":[{"delta":{"reasoning_content":"progress"}}]}
data: {"choices":[{"delta":{"content":"<video src='` + output + `' data-media-id='asset-1' controls></video>"},"finish_reason":"stop"}]}
data: [DONE]
`)}
	s := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}
	const content = "0000ftypisom"
	calls := 0
	installGrokPublicVideoTransport(t, func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, output, req.URL.String())
		require.Empty(t, req.Header.Get("Authorization"))
		if calls == 1 {
			require.Equal(t, "bytes=0-31", req.Header.Get("Range"))
		}
		return &http.Response{StatusCode: 200, ContentLength: int64(len(content)), Header: http.Header{"Content-Type": {"video/mp4"}}, Body: io.NopCloser(strings.NewReader(content))}, nil
	})
	p, err := ParseFlowPlan([]byte(`{"model":"omni-1.2-flash","duration":3,"prompt":"paper boat"}`))
	require.NoError(t, err)
	got, id, err := s.GenerateFlow(context.Background(), a, p, "")
	require.NoError(t, err)
	require.Equal(t, "asset-1", id)
	require.Equal(t, output, got)
	require.Equal(t, "https://relay.example/v1/chat/completions", up.request.URL.String())
	require.Equal(t, "Bearer upstream-key", up.request.Header.Get("Authorization"))
	resp, err := FlowDownload(context.Background(), got, "")
	require.NoError(t, err)
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, content, string(b))
	require.Equal(t, 2, calls)
}

func TestFlowPricing(t *testing.T) {
	g := &Group{RateMultiplier: 2, VideoModelPrices: map[string]map[string]float64{"omni-1.2-flash": {"360p": 0.01, "720p": 0.02}}}
	require.Equal(t, map[string]float64{"360p": 0.02, "720p": 0.04}, FlowPrices("omni-1.2-flash", g))
	require.Empty(t, FlowPrices("veo-3.1-fast", g))
	require.Nil(t, FlowCapabilities("veo-3.1-quality")["reference"].References)
	require.False(t, IsFlowModel("veo-3.1-fast-extend"))
}
