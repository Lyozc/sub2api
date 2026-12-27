//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func museTestAccount() *Account {
	a := grokMediaContentTestAccount()
	a.Platform = PlatformMuse
	return a
}

func TestMuseCatalogAndChat(t *testing.T) {
	a := museTestAccount()
	require.NoError(t, validateMediaRelayAccount(a))
	require.True(t, a.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityGrokMediaGeneration))
	require.True(t, a.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityChatCompletions))
	require.True(t, a.IsModelSupported("muse-spark"))
	require.False(t, a.IsModelSupported("gpt-4o"))
	up := &grokMediaContentUpstreamStub{response: grokMediaContentStatusResponse(`{"data":[{"id":"muse-image"},{"id":"gpt-4o"},{"id":"muse-spark"}]}`)}
	cfg := &config.Config{}
	g := &GatewayService{cfg: cfg, httpUpstream: up}
	require.ElementsMatch(t, []string{"muse-image", "muse-spark"}, g.museModels(context.Background(), a))
	require.Equal(t, "https://relay.example/v1/models", up.request.URL.String())
	up.response = grokMediaContentStatusResponse(`{"id":"a","model":"muse-spark","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":0,"completion_tokens":0}}`)
	svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: up}
	c, w := grokMediaContentTestContext(http.MethodPost, "https://api.example/v1/chat/completions", nil)
	_, err := svc.ForwardAsChatCompletions(context.Background(), c, a, []byte(`{"model":"muse-spark","messages":[{"role":"user","content":"hi"}]}`), "", "")
	require.NoError(t, err)
	require.Equal(t, "https://relay.example/v1/chat/completions", up.request.URL.String())
	require.Equal(t, "Bearer upstream-key", up.request.Header.Get("Authorization"))
	require.Contains(t, w.Body.String(), "ok")
	delete(a.Credentials, "base_url")
	require.Error(t, validateMediaRelayAccount(a))
	_, err = svc.openAIChatCompletionsTargetURL(a)
	require.Error(t, err)
}

func TestMuseVideoLifecycle(t *testing.T) {
	up := &grokMediaContentUpstreamStub{responses: []*http.Response{
		grokMediaContentStatusResponse(`{"id":"task_1","status":"queued"}`),
		grokMediaContentStatusResponse(`{"id":"task_1","status":"completed","account":"private","result":{"url":"/v1/media/private.mp4"}}`),
		{StatusCode: 206, Header: http.Header{"Content-Type": {"video/mp4"}, "Content-Range": {"bytes 0-4/100"}}, ContentLength: 5, Body: io.NopCloser(strings.NewReader("video"))},
	}}
	s := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}
	a := museTestAccount()
	c, w := grokMediaContentTestContext("POST", "https://api.example/v1/videos", nil)
	body := []byte(`{"model":"muse-video","prompt":"test","duration":7,"aspect_ratio":"9:16","resolution":"1080p"}`)
	result, err := s.ForwardMuseMedia(context.Background(), c, a, GrokMediaEndpointVideosGenerations, "", ParseGrokMediaRequest("application/json", body), body)
	require.NoError(t, err)
	require.Empty(t, w.Body.String())
	require.Equal(t, "muse_task_1", result.ResponseID)
	require.Equal(t, "1080p", result.VideoResolution)
	require.Equal(t, 7, result.VideoDurationSeconds)
	require.Zero(t, result.VideoCount)
	require.Equal(t, "/v1/videos", up.request.URL.Path)
	c, w = grokMediaContentTestContext("GET", "https://api.example/v1/videos/muse_task_1", nil)
	status, err := s.ForwardMuseMedia(context.Background(), c, a, GrokMediaEndpointVideoStatus, result.ResponseID, GrokMediaRequestInfo{}, nil)
	require.NoError(t, err)
	require.Equal(t, 1, status.VideoCount)
	require.Equal(t, "/v1/videos/task_1", up.request.URL.Path)
	require.Equal(t, "/v1/videos/muse_task_1/content", gjson.Get(w.Body.String(), "video.url").String())
	require.NotContains(t, w.Body.String(), "private")
	c, w = grokMediaContentTestContext("GET", "https://api.example/v1/videos/muse_task_1/content", map[string]string{"Range": "bytes=0-4"})
	download, err := s.ForwardMuseMedia(context.Background(), c, a, GrokMediaEndpointVideoContent, result.ResponseID, GrokMediaRequestInfo{}, nil)
	require.NoError(t, err)
	require.Equal(t, 1, download.VideoCount)
	require.Equal(t, status.ResponseID, download.ResponseID)
	require.Equal(t, "/v1/videos/task_1/content", up.request.URL.Path)
	require.Equal(t, "bytes=0-4", up.request.Header.Get("Range"))
	require.Equal(t, "video", w.Body.String())
	for _, raw := range []string{`{"status":"queued"}`, `{"status":"failed","url":"hidden"}`, `{"status":"completed"}`, `{"id":"other","status":"completed","url":"a"}`} {
		_, done, _ := museVideoStatus([]byte(raw), result.ResponseID, "proxy")
		require.False(t, done)
	}
}

func TestMuseImageAndInputs(t *testing.T) {
	up := &grokMediaContentUpstreamStub{response: grokMediaContentStatusResponse(`{"data":[{"b64_json":"aW1hZ2U=","url":"private"}]}`)}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}
	c, w := grokMediaContentTestContext("POST", "https://api.example/v1/images/edits", nil)
	body := []byte(`{"model":"muse-image","prompt":"edit","image":{"url":"data:image/png;base64,AAAA"}}`)
	result, err := svc.ForwardMuseMedia(context.Background(), c, museTestAccount(), GrokMediaEndpointImagesEdits, "", ParseGrokMediaRequest("application/json", body), body)
	require.NoError(t, err)
	require.Equal(t, 1, result.ImageCount)
	require.NotContains(t, w.Body.String(), "private")
	data, err := io.ReadAll(up.request.Body)
	require.NoError(t, err)
	require.Equal(t, "b64_json", gjson.GetBytes(data, "response_format").String())
	require.Equal(t, "data:image/png;base64,AAAA", gjson.GetBytes(data, "images.0").String())
	for _, raw := range []string{`{"model":"muse-video","prompt":"test","duration":31}`, `{"model":"muse-video","prompt":"ok","image_url":"https://external.example/1.png"}`, `{"model":"muse-spark","prompt":"oops","duration":5}`} {
		info := ParseGrokMediaRequest("application/json", []byte(raw))
		_, _, err := musePayload(GrokMediaEndpointVideosGenerations, info.Model, info, []byte(raw))
		require.Error(t, err)
	}
}
