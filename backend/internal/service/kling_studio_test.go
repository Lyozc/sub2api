package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type klingRoundTripFunc func(*http.Request) (*http.Response, error)

func (f klingRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestBuildKlingStudioRequest(t *testing.T) {
	for _, tt := range []struct {
		name, body, duration, aspect string
		endpoint                     KlingEndpoint
	}{
		{"custom seconds", `{"model":"kling-v4","prompt":"cat","duration":7}`, "7", "16:9", KlingEndpointText2Video},
		{"custom string seconds", `{"model":"kling-v4","prompt":"cat","duration":"30"}`, "30", "16:9", KlingEndpointText2Video},
		{"custom 4.0 seconds", `{"model":"kling-4.0","prompt":"cat","duration":23}`, "23", "16:9", KlingEndpointKling4Text},
		{"ultrawide", `{"model":"kling-v4","prompt":"cat","aspect_ratio":"21:9"}`, "5", "21:9", KlingEndpointText2Video},
		{"ultrawide 4.0", `{"model":"kling-4.0","prompt":"cat","aspect_ratio":"21:9"}`, "5", "21:9", KlingEndpointKling4Text},
		{"defaults", `{"model":"kling-v3","prompt":"cat"}`, "5", "16:9", KlingEndpointText2Video},
		{"ui parameters", `{"model":"kling-v2-6","prompt":"cat","duration":10,"aspect_ratio":"9:16","resolution":"720p"}`, "10", "9:16", KlingEndpointText2Video},
		{"unsupported aspect defaults", `{"model":"kling-v3","prompt":"cat","aspect_ratio":"7:4"}`, "5", "16:9", KlingEndpointText2Video},
		{"image", `{"model":"kling-v3","prompt":"cat","image":{"url":"https://example.com/cat.png"}}`, "5", "", KlingEndpointImage2Video},
		{"4.0", `{"model":"kling-4.0","prompt":"cat","duration":10,"aspect_ratio":"1:1"}`, "10", "1:1", KlingEndpointKling4Text},
		{"4.0 image", `{"model":"kling-4.0","prompt":"cat","image":{"url":"https://example.com/cat.png"}}`, "5", "", KlingEndpointKling4Image},
	} {
		t.Run(tt.name, func(t *testing.T) {
			endpoint, body, model, err := BuildKlingStudioRequest([]byte(tt.body))
			require.NoError(t, err)
			require.Equal(t, tt.endpoint, endpoint)
			require.Equal(t, gjson.Get(tt.body, "model").String(), model)
			require.Equal(t, "cat", gjson.GetBytes(body, "prompt").String())
			prefix := ""
			if strings.Contains(string(endpoint), "kling4") {
				prefix = "settings."
				require.False(t, gjson.GetBytes(body, "model_name").Exists())
				require.False(t, gjson.GetBytes(body, "mode").Exists())
			} else {
				require.Equal(t, model, gjson.GetBytes(body, "model_name").String())
				require.Equal(t, "std", gjson.GetBytes(body, "mode").String())
			}
			require.Equal(t, tt.duration, gjson.GetBytes(body, prefix+"duration").String())
			require.Equal(t, tt.aspect, gjson.GetBytes(body, prefix+"aspect_ratio").String())
			expectedResolution := gjson.Get(tt.body, "resolution").String()
			if expectedResolution == "" {
				generationMode := "t2v"
				if endpoint == KlingEndpointImage2Video || endpoint == KlingEndpointKling4Image {
					generationMode = "i2v"
				}
				expectedResolution = VideoStudioCapabilities(model)[generationMode].DefaultResolution
			}
			require.Equal(t, expectedResolution, gjson.GetBytes(body, prefix+"resolution").String())
			if endpoint == KlingEndpointKling4Image {
				require.Equal(t, "first_frame", gjson.GetBytes(body, "contents.0.type").String())
				require.Equal(t, "https://example.com/cat.png", gjson.GetBytes(body, "contents.0.url").String())
			}
		})
	}
	for _, body := range []string{`[]`, `{`, `{"model":"kolors","prompt":"x"}`, `{"model":"kling-image","prompt":"x"}`, `{"model":"kling-v3"}`} {
		_, _, _, err := BuildKlingStudioRequest([]byte(body))
		require.Error(t, err, body)
	}
}

func TestBuildKlingStudioRequestParameters(t *testing.T) {
	_, body, _, err := BuildKlingStudioRequest([]byte(`{"model":"kling-v2-6","prompt":"cat","duration":10,"mode":"pro","sound":"on","negative_prompt":"blur","cfg_scale":0,"resolution":"1080p"}`))
	require.NoError(t, err)
	require.Equal(t, "pro", gjson.GetBytes(body, "mode").String())
	require.Equal(t, "on", gjson.GetBytes(body, "sound").String())
	require.Equal(t, "blur", gjson.GetBytes(body, "negative_prompt").String())
	require.True(t, gjson.GetBytes(body, "cfg_scale").Exists())
	require.Equal(t, float64(0), gjson.GetBytes(body, "cfg_scale").Float())
	require.Equal(t, "1080p", gjson.GetBytes(body, "resolution").String())
	for _, model := range []string{"kling-v4", "kling-4.0"} {
		_, body, _, err := BuildKlingStudioRequest([]byte(`{"model":"` + model + `","prompt":"cat","duration":5,"resolution":"4k"}`))
		require.NoError(t, err)
		path := "resolution"
		if model == "kling-4.0" {
			path = "settings.resolution"
		}
		require.Equal(t, "4k", gjson.GetBytes(body, path).String())
	}
	for _, fields := range []string{`"duration":0`, `"duration":true`, `"duration":[]`, `"duration":"1e1"`, `"duration":9007199254740992`, `"duration":null`, `"duration":-5`, `"duration":5.5`, `"mode":"ultra"`, `"sound":true`, `"resolution":"480p"`, `"cfg_scale":-0.1`, `"cfg_scale":1.1`, `"cfg_scale":"0.5"`, `"negative_prompt":23`} {
		_, _, _, err := BuildKlingStudioRequest([]byte(`{"model":"kling-v3","prompt":"cat",` + fields + `}`))
		require.Error(t, err, fields)
	}
	// Sound moves 4.0 to the legacy route instead, see TestKlingStudioAcceptsSoundForKling40.
	for _, field := range []string{`"mode":"pro"`, `"cfg_scale":0.5`, `"negative_prompt":"blur"`} {
		_, _, _, err := BuildKlingStudioRequest([]byte(`{"model":"kling-4.0","prompt":"cat",` + field + `}`))
		require.Error(t, err, field)
	}
}

func TestKlingStudioTaskStatus(t *testing.T) {
	for upstream, want := range map[string]string{"submitted": "pending", "processing": "processing", "succeed": "completed", "succeeded": "completed", "failed": "failed", "submission_unknown": "submission_unknown"} {
		got := KlingStudioResponse(KlingEndpointQueryVideo, &KlingTaskResult{TaskID: "123", Status: upstream, Message: "reason"})
		require.Equal(t, want, got["status"])
		if want == "failed" || want == "submission_unknown" {
			errResponse, ok := got["error"].(gin.H)
			require.True(t, ok)
			require.Equal(t, "reason", errResponse["message"])
		}
	}
	for submit, query := range map[KlingEndpoint]KlingEndpoint{
		KlingEndpointText2Video:  KlingEndpointQueryVideo,
		KlingEndpointImage2Video: KlingEndpointQueryImage,
		KlingEndpointKling4Text:  KlingEndpointQueryKling4,
		KlingEndpointKling4Image: KlingEndpointQueryKling4,
	} {
		endpoint, id, err := ParseKlingStudioTaskID(KlingStudioTaskID(submit, "123"))
		require.NoError(t, err)
		require.Equal(t, query, endpoint)
		require.Equal(t, "123", id)
	}
	for _, id := range []string{"", "../tasks", "kling4:", "foo?task_ids=other", "kling4:1&other=2"} {
		_, _, err := ParseKlingStudioTaskID(id)
		require.Error(t, err)
	}
}

func TestForwardKlingStudioSubmitAndQuery(t *testing.T) {
	for _, model := range []string{"kling-v3", "kling-4.0"} {
		t.Run(model, func(t *testing.T) {
			calls := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				require.True(t, strings.HasPrefix(r.Header.Get("Authorization"), "Bearer "))
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodPost {
					body, err := io.ReadAll(r.Body)
					require.NoError(t, err)
					require.Equal(t, "cat", gjson.GetBytes(body, "prompt").String())
					if model == "kling-4.0" {
						require.Equal(t, "/text-to-video/kling-4.0", r.URL.Path)
						_, _ = w.Write([]byte(`{"code":0,"data":{"id":"123","status":"submitted"}}`))
					} else {
						require.Equal(t, "/v1/videos/text2video", r.URL.Path)
						_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"123","task_status":"submitted"}}`))
					}
					return
				}
				if model == "kling-4.0" {
					require.Equal(t, "/tasks?task_ids=123", r.URL.String())
					_, _ = w.Write([]byte(`{"code":0,"data":[{"id":"123","status":"succeeded","outputs":[{"type":"video","url":"https://v15-kling.klingai.com/result.mp4","duration":10}]}]}`))
				} else {
					require.Equal(t, "/v1/videos/text2video/123", r.URL.Path)
					_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"123","task_status":"succeed","task_result":{"videos":[{"url":"https://s15-kling.klingai.com/result.mp4","duration":"10"}]}}}`))
				}
			}))
			defer upstream.Close()
			account := &Account{Platform: PlatformKling, Credentials: map[string]any{"base_url": upstream.URL, "api_key": "ak|sk"}}
			svc := &OpenAIGatewayService{}
			endpoint, body, _, err := BuildKlingStudioRequest([]byte(`{"model":"` + model + `","prompt":"cat","duration":10}`))
			require.NoError(t, err)
			result, err := svc.ForwardKling(context.Background(), nil, account, endpoint, "", body)
			require.NoError(t, err)
			query, id, err := ParseKlingStudioTaskID(KlingStudioTaskID(endpoint, result.TaskID))
			require.NoError(t, err)
			result, err = svc.ForwardKling(context.Background(), nil, account, query, id, nil)
			require.NoError(t, err)
			require.Equal(t, "completed", KlingStudioResponse(query, result)["status"])
			require.Equal(t, 10, result.DurationSeconds)
			require.Equal(t, 2, calls)
		})
	}
}

func TestForwardKlingStudioContent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, contentType := range []string{"video/mp4", "image/png"} {
		t.Run(contentType, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.Empty(t, r.Header.Get("Authorization"))
				require.Empty(t, r.Header.Get("Cookie"))
				require.Equal(t, "bytes=0-4", r.Header.Get("Range"))
				w.Header().Set("Content-Type", contentType)
				w.Header().Set("Content-Range", "bytes 0-4/10")
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write([]byte("media"))
			}))
			defer upstream.Close()
			old := klingMediaContentClient
			t.Cleanup(func() { klingMediaContentClient = old })
			klingMediaContentClient = &http.Client{Transport: klingRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				require.Equal(t, "s15-kling.klingai.com", req.URL.Hostname())
				copy := req.Clone(req.Context())
				copy.URL, _ = url.Parse(upstream.URL + req.URL.RequestURI())
				return http.DefaultTransport.RoundTrip(copy)
			})}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/tasks/123/content", nil)
			c.Request.Header.Set("Range", "bytes=0-4")
			c.Request.Header.Set("Authorization", "Bearer user-secret")
			c.Request.Header.Set("Cookie", "session=secret")
			err := (&OpenAIGatewayService{}).ForwardKlingStudioContent(context.Background(), c, &KlingTaskResult{TaskID: "123", Status: "succeed", URL: "https://s15-kling.klingai.com/result"})
			if contentType == "image/png" {
				require.Error(t, err)
				require.Empty(t, w.Body.Bytes())
				return
			}
			require.NoError(t, err)
			require.Equal(t, http.StatusPartialContent, w.Code)
			require.Equal(t, contentType, w.Header().Get("Content-Type"))
			require.Equal(t, "bytes 0-4/10", w.Header().Get("Content-Range"))
			require.Equal(t, "media", w.Body.String())
		})
	}
}

func TestForwardKlingStudioContentRejectsPendingAndUnsafeURLs(t *testing.T) {
	for _, result := range []*KlingTaskResult{
		{Status: "processing", URL: "https://s15-kling.klingai.com/result"},
		{Status: "succeed", URL: "http://169.254.169.254/metadata"},
		{Status: "succeed", URL: "https://127.0.0.1/result"},
		{Status: "succeed", URL: "https://user:secret@example.com/result"},
	} {
		err := (&OpenAIGatewayService{}).ForwardKlingStudioContent(context.Background(), nil, result)
		require.Error(t, err)
	}
}

func TestBuildKlingStudioRequestKling45(t *testing.T) {
	build := func(request string) (KlingEndpoint, []byte) {
		t.Helper()
		endpoint, body, model, err := BuildKlingStudioRequest([]byte(request))
		require.NoError(t, err, request)
		require.Equal(t, "kling-v4-5-preview", model)
		return endpoint, body
	}
	endpoint, body := build(`{"model":"kling-v4-5-preview","prompt":"cat","aspect_ratio":"auto","video_count":3}`)
	require.Equal(t, KlingEndpointText2Video, endpoint)
	require.Equal(t, "auto", gjson.GetBytes(body, "aspect_ratio").String())
	require.Equal(t, int64(3), gjson.GetBytes(body, "video_count").Int())
	require.Equal(t, "480p", gjson.GetBytes(body, "resolution").String())
	_, body = build(`{"model":"kling-v4-5-preview","prompt":"cat"}`)
	require.Equal(t, "16:9", gjson.GetBytes(body, "aspect_ratio").String())
	require.False(t, gjson.GetBytes(body, "video_count").Exists())
	// The first frame sets the ratio unless the caller chooses one, and the
	// last frame and an empty prompt reach upstream unchanged.
	for ratio, want := range map[string]string{"": "", "9:16": "9:16", "auto": "auto"} {
		request := `{"model":"kling-v4-5-preview","prompt":"","image":{"url":"https://example.com/a.png"},"image_tail":"https://example.com/b.png"`
		if ratio != "" {
			request += `,"aspect_ratio":"` + ratio + `"`
		}
		endpoint, body = build(request + "}")
		require.Equal(t, KlingEndpointImage2Video, endpoint)
		require.True(t, gjson.GetBytes(body, "prompt").Exists())
		require.Empty(t, gjson.GetBytes(body, "prompt").String())
		require.Equal(t, "https://example.com/a.png", gjson.GetBytes(body, "image").String())
		require.Equal(t, "https://example.com/b.png", gjson.GetBytes(body, "image_tail").String())
		require.Equal(t, want != "", gjson.GetBytes(body, "aspect_ratio").Exists(), ratio)
		require.Equal(t, want, gjson.GetBytes(body, "aspect_ratio").String())
	}
	_, body = build(`{"model":"kling-v4-5-preview","prompt":"cat","video_mode":"frames","video_count":2,"reference_images":[{"name":"input","url":"https://example.com/a.png"},{"name":"tail_image","url":"https://example.com/b.png"}]}`)
	require.Equal(t, int64(2), gjson.GetBytes(body, "video_count").Int())
	endpoint, body, _, err := BuildKlingStudioRequest([]byte(`{"model":"kling-4.0","prompt":"cat","image":{"url":"https://example.com/a.png"},"image_tail":{"url":"https://example.com/b.png"}}`))
	require.NoError(t, err)
	require.Equal(t, KlingEndpointKling4Image, endpoint)
	require.Equal(t, "last_frame", gjson.GetBytes(body, "contents.1.type").String())
	require.Equal(t, "https://example.com/b.png", gjson.GetBytes(body, "contents.1.url").String())
	// Models without auto keep the previous fallback, and one output needs no field.
	_, body, _, err = BuildKlingStudioRequest([]byte(`{"model":"kling-v3","prompt":"cat","aspect_ratio":"auto","video_count":1}`))
	require.NoError(t, err)
	require.Equal(t, "16:9", gjson.GetBytes(body, "aspect_ratio").String())
	require.False(t, gjson.GetBytes(body, "video_count").Exists())
	_, body, _, err = BuildKlingStudioRequest([]byte(`{"model":"kling-v3","prompt":"cat","video_count":2}`))
	require.NoError(t, err)
	require.Equal(t, int64(2), gjson.GetBytes(body, "video_count").Int())
	for _, request := range []string{
		`{"model":"kling-v3","prompt":"cat","video_count":5}`,
		`{"model":"kling-v4-5-preview","prompt":"cat","video_count":5}`,
		`{"model":"kling-v4-5-preview","prompt":"cat","video_count":"2"}`,
		`{"model":"kling-v4-5-preview","prompt":"cat","video_count":1.5}`,
		`{"model":"kling-v4-5-preview","prompt":"cat","image_tail":"https://example.com/b.png"}`,
		`{"model":"kling-v4-5-preview","prompt":"cat","image":{"url":"https://example.com/a.png"},"image_tail":{"url":""}}`,
		`{"model":"kling-v3","prompt":"cat","image":{"url":"https://example.com/a.png"},"image_tail":"https://example.com/b.png"}`,
		`{"model":"kling-v4-5-preview","prompt":""}`,
		`{"model":"kling-v4-5-preview","prompt":"","image":{"url":" "}}`,
		`{"model":"kling-v4-5-preview","prompt":"","image":{"url":7}}`,
		`{"model":"kling-v2-6","prompt":"","image":{"url":"https://example.com/a.png"}}`,
	} {
		_, _, _, err := BuildKlingStudioRequest([]byte(request))
		require.Error(t, err, request)
	}
}

func TestKlingStudioResponseWarningsAndOutputs(t *testing.T) {
	legacy := ParseKlingTaskResult([]byte(`{"code":0,"data":{"task_id":"t1","task_status":"succeed","warnings":["Kling produced 1 of 2 requested outputs: busy"," "],"task_result":{"videos":[{"id":"t1-0","url":"https://s15-kling.klingai.com/a.mp4","duration":"5","expires_at":1767225600000}]}}}`), KlingEndpointQueryVideo)
	reply := KlingStudioResponse(KlingEndpointQueryVideo, &legacy)
	require.Equal(t, []string{"Kling produced 1 of 2 requested outputs: busy"}, reply["warnings"])
	require.Equal(t, []gin.H{{"index": 0, "id": "t1-0", "duration": "5", "expires_at": int64(1767225600000)}}, reply["outputs"])
	native := ParseKlingTaskResult([]byte(`{"code":0,"data":[{"id":"t2","status":"succeeded","warnings":["silence cannot be guaranteed"],"outputs":[{"id":"t2-0","type":"video","url":"https://s15-kling.klingai.com/a.mp4","duration":"5"},{"id":"t2-1","type":"video","url":"https://s15-kling.klingai.com/b.mp4","duration":"5"}]}]}`), KlingEndpointQueryKling4)
	reply = KlingStudioResponse(KlingEndpointQueryKling4, &native)
	require.Equal(t, []string{"silence cannot be guaranteed"}, reply["warnings"])
	require.Equal(t, []gin.H{{"index": 0, "id": "t2-0", "duration": "5"}, {"index": 1, "id": "t2-1", "duration": "5"}}, reply["outputs"])
	// A submit receipt carries the relay's warnings before any output exists.
	submitted := ParseKlingTaskResult([]byte(`{"code":0,"data":{"task_id":"t3","task_status":"submitted","warnings":["silence cannot be guaranteed"]}}`), KlingEndpointText2Video)
	reply = KlingStudioResponse(KlingEndpointText2Video, &submitted)
	require.Equal(t, []string{"silence cannot be guaranteed"}, reply["warnings"])
	require.NotContains(t, reply, "outputs")
	plain := KlingStudioResponse(KlingEndpointQueryVideo, &KlingTaskResult{TaskID: "t4", Status: "succeed"})
	require.NotContains(t, plain, "warnings")
	require.NotContains(t, plain, "outputs")
}

func TestForwardKlingStudioContentSelectsOutput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	old := klingMediaContentClient
	t.Cleanup(func() { klingMediaContentClient = old })
	var requested []string
	klingMediaContentClient = &http.Client{Transport: klingRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		requested = append(requested, req.URL.Path)
		header := http.Header{"Content-Type": {"video/mp4"}, "Content-Range": {"bytes 0-4/10"}}
		return &http.Response{StatusCode: http.StatusPartialContent, Header: header, ContentLength: 5, Body: io.NopCloser(strings.NewReader("media")), Request: req}, nil
	})}
	result := ParseKlingTaskResult([]byte(`{"code":0,"data":{"task_id":"t1","task_status":"succeed","task_result":{"videos":[{"url":"https://s15-kling.klingai.com/a.mp4"},{"url":"https://s15-kling.klingai.com/b.mp4"}]}}}`), KlingEndpointQueryVideo)
	for _, tc := range []struct {
		query, path string
	}{{"", "/a.mp4"}, {"?index=0", "/a.mp4"}, {"?index=1", "/b.mp4"}, {"?index=2", ""}, {"?index=-1", ""}, {"?index=x", ""}} {
		requested = nil
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/tasks/t1/content"+tc.query, nil)
		c.Request.Header.Set("Range", "bytes=0-4")
		err := (&OpenAIGatewayService{}).ForwardKlingStudioContent(context.Background(), c, &result)
		if tc.path == "" {
			var klingErr *KlingUpstreamError
			require.ErrorAs(t, err, &klingErr, tc.query)
			require.Equal(t, http.StatusNotFound, klingErr.StatusCode)
			require.Empty(t, requested)
			continue
		}
		require.NoError(t, err, tc.query)
		require.Equal(t, []string{tc.path}, requested)
		require.Equal(t, "media", w.Body.String())
	}
}

func TestKling45StudioReferenceAndDraft(t *testing.T) {
	for _, model := range []string{"kling-4-5", "kling-4.5", "kling-v4-5", "kling-v4.5", "kling-video-v4_5_preview", KlingModel45} {
		require.True(t, IsKlingVideoModel(model))
		request := []byte(`{"model":"` + model + `","video_mode":"reference","reference_images":[{"name":"image_1","url":"https://example.com/a.png"},{"name":"image_2","url":"https://example.com/b.jpg"}],"duration":45,"prompt":"<<<image_1>>>","video_count":4,"aspect_ratio":"auto"}`)
		require.NoError(t, ValidateVideoStudioRequest(request))
		ep, out, id, err := BuildKlingStudioRequest(request)
		require.NoError(t, err)
		require.Equal(t, KlingEndpointImage2Video, ep)
		require.Equal(t, KlingModel45, id)
		require.Equal(t, KlingModel45, gjson.GetBytes(out, "model_name").String())
		require.Equal(t, "image_2", gjson.GetBytes(out, "reference_images.1.name").String())
		require.Equal(t, int64(4), gjson.GetBytes(out, "video_count").Int())
		require.Equal(t, "480p", gjson.GetBytes(out, "resolution").String())
		draft := []byte(`{"model":"` + model + `","draft_id":"sample-2","resolution":"1080p"}`)
		require.NoError(t, ValidateVideoStudioRequest(draft))
		ep, out, id, err = BuildKlingStudioRequest(draft)
		require.NoError(t, err)
		require.JSONEq(t, `{"draft_id":"sample-2"}`, string(out))
		require.Equal(t, KlingModel45, id)
		require.Equal(t, KlingEndpointDraftToVideo, ep)
		query, native, err := ParseKlingStudioTaskID(KlingStudioTaskID(ep, "final"))
		require.NoError(t, err)
		require.Equal(t, KlingEndpointQueryDraftToVideo, query)
		require.Equal(t, "final", native)
	}
	for _, body := range []string{
		`{"model":"kling-v3","draft_id":"sample-0"}`,
		`{"model":"kling-4-5","draft_id":"sample-0","video_count":2}`,
		`{"model":"kling-4-5","draft_id":"sample-0","resolution":"480p"}`,
		`{"model":"kling-4-5","draft_id":"sample-0","duration":3,"prompt":"ignored"}`,
		`{"model":"kling-4-5","draft_id":"sample"}`,
		`{"model":"kling-4-5","prompt":"x","duration":4,"video_mode":"reference","reference_images":[{"name":"image_1","url":"https://example.com/a.png"}]}`,
		`{"model":"kling-4-5","prompt":"x","duration":4,"video_mode":"reference","reference_images":[{"name":"image_2","url":"https://example.com/a.png"},{"name":"image_1","url":"https://example.com/b.png"}]}`,
	} {
		require.Error(t, ValidateVideoStudioRequest([]byte(body)), body)
		_, _, _, err := BuildKlingStudioRequest([]byte(body))
		require.Error(t, err, body)
	}
}
