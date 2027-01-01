//go:build unit

package handler

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// klingRelayFixture runs the /kling/v1 handlers against an httptest upstream
// that answers like video2api.
type klingRelayFixture struct {
	h        *OpenAIGatewayHandler
	usage    *klingStudioUsageRepo
	slots    *grokMediaSlotsCache
	bindings *grokMediaSlotBindings
	mu       sync.Mutex
	requests []string
	callers  []string
	keys     []string
}

func newKlingRelayFixture(t *testing.T, runMode string, upstream http.HandlerFunc) *klingRelayFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	f := &klingRelayFixture{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r.Method+" "+r.URL.RequestURI())
		f.callers = append(f.callers, r.Header.Get("X-Kling-Caller"))
		f.keys = append(f.keys, r.Header.Get("Idempotency-Key"))
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		upstream(w, r)
	}))
	t.Cleanup(server.Close)
	cfg := &config.Config{RunMode: runMode}
	cfg.Default.RateMultiplier = 1
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true
	repo := grokMediaSlotRepo{openAIImagesFailoverAccountRepo: openAIImagesFailoverAccountRepo{accounts: []service.Account{{
		ID: 1, Platform: service.PlatformKling, Type: service.AccountTypeAPIKey, Status: service.StatusActive,
		Schedulable: true, Concurrency: 50, GroupIDs: []int64{24},
		Credentials: map[string]any{"api_key": "ak|sk", "base_url": server.URL},
	}}}}
	f.slots = &grokMediaSlotsCache{accounts: map[string]int64{}, users: map[string]int64{}}
	concurrency := service.NewConcurrencyService(f.slots)
	f.usage = &klingStudioUsageRepo{}
	f.bindings = &grokMediaSlotBindings{}
	transport := &grokMediaSlotUpstream{call: func(req *http.Request, _ int64) (*http.Response, error) { return http.DefaultClient.Do(req) }}
	gateway := service.NewOpenAIGatewayService(repo, f.usage, nil, nil, nil, nil, f.bindings, cfg, nil, concurrency, service.NewBillingService(cfg, nil), nil, nil, transport, nil, nil, nil, nil, nil, nil, nil, nil)
	f.h = NewOpenAIGatewayHandler(gateway, concurrency, nil, nil, nil, nil, nil, nil, cfg)
	return f
}

// klingRelayKey prices Kling 4.5 at 0.1/s for 480p drafts and 0.3/s at 1080p.
func klingRelayKey() *service.APIKey {
	groupID := int64(24)
	return &service.APIKey{ID: 20, UserID: 10, GroupID: &groupID, User: &service.User{ID: 10}, Group: &service.Group{
		ID: groupID, Platform: service.PlatformKling, AllowImageGeneration: true, RateMultiplier: 1,
		VideoModelPrices: map[string]map[string]float64{service.KlingModel45: {"480p": 0.1, "1080p": 0.3}},
	}}
}

func klingRelayAuth(key *service.APIKey) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyAPIKey), key)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 10, Concurrency: 5})
	}
}

func (f *klingRelayFixture) context(ctx context.Context, method, target, body string, key *service.APIKey) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, target, strings.NewReader(body)).WithContext(ctx)
	c.Request.Header.Set("Content-Type", "application/json")
	klingRelayAuth(key)(c)
	return c, w
}

func (f *klingRelayFixture) submit(endpoint service.KlingEndpoint, target, body string, key *service.APIKey, idempotencyKey ...string) *httptest.ResponseRecorder {
	c, w := f.context(context.Background(), http.MethodPost, target, body, key)
	for _, value := range idempotencyKey {
		c.Request.Header.Set("Idempotency-Key", value)
	}
	f.h.KlingSubmit(c, endpoint)
	return w
}

func (f *klingRelayFixture) query(endpoint service.KlingEndpoint, target, taskID string, key *service.APIKey) *httptest.ResponseRecorder {
	c, w := f.context(context.Background(), http.MethodGet, target, "", key)
	c.Params = gin.Params{{Key: "task_id", Value: taskID}}
	f.h.KlingQuery(c, endpoint)
	return w
}

func klingRelaySucceeded(taskID string) string {
	return `{"code":0,"data":{"task_id":"` + taskID + `","task_status":"succeed","task_result":{"videos":[{"id":"` + taskID + `-0","url":"https://v.example/a.mp4","duration":"5"}]}}}`
}

func TestKlingRelayKeepsAcceptedAndUnknownSubmissions(t *testing.T) {
	for _, tc := range []struct {
		state        string
		status, code int
		billedAtOnce bool
		bound        bool
	}{
		{"accepted", http.StatusServiceUnavailable, 5001, true, true},
		{"submission_unknown", http.StatusGatewayTimeout, 5002, false, true},
		{"rejected", http.StatusTooManyRequests, 1302, false, false},
	} {
		t.Run(tc.state, func(t *testing.T) {
			taskID := "task-" + tc.state
			receipt := `{"submission_id":"sub-1","task_id":"` + taskID + `","submission_state":"` + tc.state + `"}`
			if tc.state == "rejected" {
				receipt = `{"submission_id":"sub-1","submission_state":"rejected"}`
			}
			f := newKlingRelayFixture(t, config.RunModeSimple, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					body := `{"code":` + strconv.Itoa(tc.code) + `,"message":"outcome","request_id":"req-1","data":` + receipt + `}`
					w.Header().Set("Content-Length", strconv.Itoa(len(body)))
					w.Header().Set("Retry-After", "3")
					w.Header().Set("X-Kling-Submission-Id", "sub-1")
					w.WriteHeader(tc.status)
					_, _ = io.WriteString(w, body)
					return
				}
				_, _ = io.WriteString(w, klingRelaySucceeded(taskID))
			})
			key := klingRelayKey()
			for attempt := 0; attempt < 2; attempt++ {
				w := f.submit(service.KlingEndpointText2Video, "/kling/v1/videos/text2video", `{"model_name":"kling-v4-5-preview","prompt":"rain"}`, key, "retry-1")
				require.Equal(t, service.KlingErrorHTTPStatus(tc.code), w.Code, w.Body.String())
				require.JSONEq(t, receipt, gjson.GetBytes(w.Body.Bytes(), "error.data").Raw)
				require.Equal(t, int64(tc.code), gjson.GetBytes(w.Body.Bytes(), "error.code").Int())
				require.Equal(t, []string{"3", "sub-1", ""}, []string{w.Header().Get("Retry-After"), w.Header().Get("X-Kling-Submission-Id"), w.Header().Get("Content-Length")})
			}
			require.Equal(t, f.keys[0], f.keys[1], "a retry with the same Idempotency-Key must replay, not resubmit")
			require.NotEmpty(t, f.keys[0])
			if tc.billedAtOnce {
				require.Len(t, f.usage.logs, 2)
				require.Equal(t, f.usage.logs[0].RequestID, f.usage.logs[1].RequestID, "a replayed receipt must bill the same task id, which usage_logs deduplicates")
				log := f.usage.logs[0]
				require.Equal(t, []any{1, 5, "480p"}, []any{log.VideoCount, *log.VideoDurationSeconds, *log.VideoResolution})
				require.InDelta(t, 0.5, log.ActualCost, 1e-9)
			} else {
				require.Empty(t, f.usage.logs, "an unconfirmed or rejected submission is not billed at submit")
			}
			billed := len(f.usage.logs)
			for range 2 {
				w := f.query(service.KlingEndpointQueryVideo, "/kling/v1/videos/text2video/"+taskID, taskID, key)
				if !tc.bound {
					require.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
					continue
				}
				require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			}
			if tc.state == "submission_unknown" {
				require.Len(t, f.usage.logs, 1, "the first status query that sees success bills the unknown submission once")
				require.Equal(t, 5, *f.usage.logs[0].VideoDurationSeconds)
			} else {
				require.Len(t, f.usage.logs, billed, "status queries must not bill again")
			}
			f.slots.assertReleased(t)
		})
	}
}

func TestKlingRelayFinishesSubmissionAfterClientDisconnect(t *testing.T) {
	arrived, release := make(chan struct{}), make(chan struct{})
	f := newKlingRelayFixture(t, config.RunModeSimple, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			close(arrived)
			<-release
			_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"task-late","task_status":"submitted"}}`)
			return
		}
		_, _ = io.WriteString(w, klingRelaySucceeded("task-late"))
	})
	key := klingRelayKey()
	ctx, cancel := context.WithCancel(context.Background())
	c, _ := f.context(ctx, http.MethodPost, "/kling/v1/videos/text2video", `{"model_name":"kling-v4-5","prompt":"rain","duration":"10"}`, key)
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.h.KlingSubmit(c, service.KlingEndpointText2Video)
	}()
	<-arrived
	cancel()
	// Give a request bound to the client context time to abort before video2api answers.
	time.Sleep(100 * time.Millisecond)
	close(release)
	<-done
	require.Len(t, f.usage.logs, 1, "a task Kling accepted after the client left must still be billed")
	require.Equal(t, 10, *f.usage.logs[0].VideoDurationSeconds)
	w := f.query(service.KlingEndpointQueryVideo, "/kling/v1/videos/text2video/task-late", "task-late", key)
	require.Equal(t, http.StatusOK, w.Code, "the task must stay bound: %s", w.Body.String())
	f.slots.assertReleased(t)
}

// httptest.ResponseRecorder ignores Content-Length, so this test runs the
// relay behind a real http.Server and reads the reply like a client would.
func TestKlingRelayErrorBodiesKeepTheirLength(t *testing.T) {
	f := newKlingRelayFixture(t, config.RunModeSimple, func(w http.ResponseWriter, r *http.Request) {
		body := `{"code":1201,"message":"duration must be 3-45","request_id":"req-1","detail":"` + strings.Repeat("x", 400) + `","data":{"submission_id":"sub-1","submission_state":"rejected"}}`
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.Header().Set("X-Upstream-Debug", "internal")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, body)
	})
	engine := gin.New()
	engine.Use(klingRelayAuth(klingRelayKey()))
	engine.POST("/kling/v1/text-to-video/kling-4.5-preview", func(c *gin.Context) { f.h.KlingSubmit(c, service.KlingEndpointKling45Text) })
	relay := httptest.NewServer(engine)
	defer relay.Close()
	resp, err := http.Post(relay.URL+"/kling/v1/text-to-video/kling-4.5-preview", "application/json", strings.NewReader(`{"prompt":"rain","settings":{"duration":5}}`))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err, "the declared Content-Length must match the body sub2api wrote")
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	require.True(t, resp.ContentLength == -1 || resp.ContentLength == int64(len(body)), "declared %d, received %d", resp.ContentLength, len(body))
	require.Equal(t, "duration must be 3-45", gjson.GetBytes(body, "error.message").String())
	require.Equal(t, "rejected", gjson.GetBytes(body, "error.data.submission_state").String())
	require.Empty(t, resp.Header.Get("X-Upstream-Debug"))
	require.Equal(t, []string{"POST /text-to-video/kling-4.5-preview"}, f.requests)
}

func TestKlingRelayUpgradesDraftsOnTheirSourceAccount(t *testing.T) {
	var forwarded []string
	f := newKlingRelayFixture(t, config.RunModeSimple, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/videos/text2video":
			_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"src","task_status":"submitted"}}`)
		case "GET /v1/videos/src":
			_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"src","task_status":"succeed","task_result":{"videos":[{"id":"src-0","url":"https://v.example/0.mp4","duration":"12","expires_at":1893456000000},{"id":"src-1","url":"https://v.example/1.mp4","duration":"12","expires_at":1893456000000}]}}}`)
		case "POST /v1/videos/draft-to-video":
			forwarded = append(forwarded, string(body))
			_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"final-legacy","task_status":"submitted"}}`)
		case "GET /v1/videos/draft-to-video/final-legacy":
			_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"final-legacy","task_status":"processing"}}`)
		case "POST /draft-to-video/kling-4.5-preview":
			forwarded = append(forwarded, string(body))
			_, _ = io.WriteString(w, `{"code":0,"data":{"id":"final-native","status":"submitted"}}`)
		case "POST /text-to-video/kling-4.5-preview", "POST /image-to-video/kling-4.5-preview":
			_, _ = io.WriteString(w, `{"code":0,"data":{"id":"native-`+strings.SplitN(r.URL.Path[1:], "-", 2)[0]+`","status":"submitted"}}`)
		case "GET /tasks":
			_, _ = io.WriteString(w, `{"code":0,"data":[{"id":"`+r.URL.Query().Get("task_ids")+`","status":"processing"}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"code":1203,"message":"not found"}`)
		}
	})
	key := klingRelayKey()
	w := f.submit(service.KlingEndpointText2Video, "/kling/v1/videos/text2video", `{"model_name":"kling-v4-5-preview","prompt":"rain"}`, key)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	w = f.submit(service.KlingEndpointDraftToVideo, "/kling/v1/videos/draft-to-video", `{"draft_id":"elsewhere-0"}`, key)
	require.Equal(t, http.StatusNotFound, w.Code, "a draft whose source this key never made: %s", w.Body.String())
	w = f.submit(service.KlingEndpointDraftToVideo, "/kling/v1/videos/draft-to-video", `{"draft_id":"src-3"}`, key)
	require.Equal(t, http.StatusBadRequest, w.Code, "an output the source task does not have: %s", w.Body.String())
	w = f.submit(service.KlingEndpointDraftToVideo, "/kling/v1/videos/draft-to-video", `{"draft_id":"src"}`, key)
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())

	w = f.submit(service.KlingEndpointDraftToVideo, "/kling/v1/videos/draft-to-video", `{"draft_id":"src-0"}`, key)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	w = f.submit(service.KlingEndpointKling45Draft, "/kling/v1/draft-to-video/kling-4.5-preview", `{"draft_id":"src-1","settings":{"resolution":"1080p"}}`, key)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, []string{`{"draft_id":"src-0"}`, `{"draft_id":"src-1","settings":{"resolution":"1080p"}}`}, forwarded)

	w = f.query(service.KlingEndpointQueryDraftToVideo, "/kling/v1/videos/draft-to-video/final-legacy", "final-legacy", key)
	require.Equal(t, http.StatusOK, w.Code, "the final task is bound like any submission: %s", w.Body.String())
	w = f.query(service.KlingEndpointQueryKling4, "/kling/v1/tasks?task_ids=final-native", "final-native", key)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	w = f.submit(service.KlingEndpointKling45Text, "/kling/v1/text-to-video/kling-4.5-preview", `{"prompt":"rain","settings":{"n":2,"duration":10}}`, key)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	w = f.submit(service.KlingEndpointKling45Image, "/kling/v1/image-to-video/kling-4.5-preview", `{"contents":[{"type":"first_frame","url":"https://v.example/a.png"}],"settings":{"resolution":"1080p","duration":45,"n":4}}`, key)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	// The draft bills at 480p for the default 5 s. Each upgrade bills one
	// 1080p video for the draft's 12 s. Native routes bill every output.
	require.Len(t, f.usage.logs, 5)
	for i, want := range []struct {
		count, seconds int
		resolution     string
		cost           float64
	}{{1, 5, "480p", 0.5}, {1, 12, "1080p", 3.6}, {1, 12, "1080p", 3.6}, {2, 10, "480p", 2}, {4, 45, "1080p", 54}} {
		log := f.usage.logs[i]
		require.Equal(t, []any{want.count, want.seconds, want.resolution}, []any{log.VideoCount, *log.VideoDurationSeconds, *log.VideoResolution}, i)
		require.InDelta(t, want.cost, log.ActualCost, 1e-9, i)
	}

	// Each upgrade read its source task on the source account, as the same caller.
	var lookups int
	for i, request := range f.requests {
		require.Equal(t, f.callers[0], f.callers[i], request)
		if request == "GET /v1/videos/src" {
			lookups++
		}
	}
	require.Equal(t, 3, lookups, "src-3 and both upgrades look up the source task")
	require.NotEmpty(t, f.callers[0])
	f.slots.assertReleased(t)
}

func TestKlingRelayRefusesProAndUnpricedTiersBeforeForwarding(t *testing.T) {
	f := newKlingRelayFixture(t, config.RunModeStandard, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected upstream call %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	})
	key := klingRelayKey()
	key.Group.VideoModelPrices = map[string]map[string]float64{service.KlingModel45: {"480p": 0.1}}
	for _, tc := range []struct {
		endpoint             service.KlingEndpoint
		target, body, reason string
	}{
		{service.KlingEndpointText2Video, "/kling/v1/videos/text2video", `{"model_name":"kling-v4-5-preview","prompt":"rain","mode":"pro"}`, "no std/pro mode"},
		{service.KlingEndpointImage2Video, "/kling/v1/videos/image2video", `{"model_name":"kling-4.5","image":"https://v.example/a.png","mode":"PRO"}`, "no std/pro mode"},
		{service.KlingEndpointText2Video, "/kling/v1/videos/text2video", `{"model_name":"kling-v4.5","prompt":"rain","resolution":"1080p"}`, "No video price is configured for kling-v4-5-preview at 1080p"},
		{service.KlingEndpointKling45Image, "/kling/v1/image-to-video/kling-4.5-preview", `{"contents":[{"type":"first_frame","url":"https://v.example/a.png"}],"settings":{"resolution":"1080p"}}`, "kling-v4-5-preview at 1080p"},
		{service.KlingEndpointDraftToVideo, "/kling/v1/videos/draft-to-video", `{"draft_id":"src-0"}`, "kling-v4-5-preview at 1080p"},
		{service.KlingEndpointText2Video, "/kling/v1/videos/text2video", `{"model_name":"kling-v2-6","prompt":"rain","resolution":"720p"}`, "kling-v2-6 at 720p"},
		// An omitted resolution is priced at the tier video2api renders.
		{service.KlingEndpointText2Video, "/kling/v1/videos/text2video", `{"model_name":"kling-v3","prompt":"rain","mode":"std","duration":5}`, "kling-v3 at 1080p"},
		{service.KlingEndpointKling4Text, "/kling/v1/text-to-video/kling-4.0", `{"prompt":"rain"}`, "kling-4.0 at 720p"},
	} {
		w := f.submit(tc.endpoint, tc.target, tc.body, key)
		require.Equal(t, http.StatusBadRequest, w.Code, tc.body)
		require.Contains(t, gjson.GetBytes(w.Body.Bytes(), "error.message").String(), tc.reason, tc.body)
	}
	require.Empty(t, f.requests)
}

// Workbench callers look tasks up by their studio id, so the receipt of an
// accepted submission carries it.
func TestKlingStudioReceiptIDFindsAnAcceptedTask(t *testing.T) {
	f := newKlingRelayFixture(t, config.RunModeSimple, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"code":5001,"message":"accepted","request_id":"req-1","data":{"submission_id":"sub-1","task_id":"task-s","submission_state":"accepted"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"code":0,"data":[{"id":"task-s","status":"succeeded","outputs":[{"type":"video","url":"https://s15-kling.klingai.com/video.mp4","duration":10}]}]}`)
	})
	key := klingRelayKey()
	c, w := f.context(context.Background(), http.MethodPost, "/api/v1/video-studio/generations", `{"model":"kling-4.0","prompt":"cat","duration":10}`, key)
	f.h.KlingStudioGeneration(c)
	require.Equal(t, http.StatusBadGateway, w.Code, w.Body.String())
	id := gjson.GetBytes(w.Body.Bytes(), "error.data.id").String()
	require.Equal(t, "kling4:task-s", id)
	require.Equal(t, "accepted", gjson.GetBytes(w.Body.Bytes(), "error.data.submission_state").String())
	require.Len(t, f.usage.logs, 1, "an accepted submission is billed like a success")

	c, w = f.context(context.Background(), http.MethodGet, "/api/v1/video-studio/generations/"+id, "", key)
	c.Params = gin.Params{{Key: "request_id", Value: id}}
	f.h.KlingStudioStatus(c)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, "completed", gjson.GetBytes(w.Body.Bytes(), "status").String())
	require.Len(t, f.usage.logs, 1, "the status query must not bill again")
	f.slots.assertReleased(t)
}

// A 480p Kling 4.5 task makes upgradable drafts, so its binding outlasts the
// 14-day upgrade window. Other tasks keep the default binding.
func TestKlingRelayKeepsDraftBindingsForTheUpgradeWindow(t *testing.T) {
	var upgraded []string
	f := newKlingRelayFixture(t, config.RunModeSimple, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/videos/text2video":
			if gjson.GetBytes(body, "prompt").String() == "unknown" {
				w.WriteHeader(http.StatusGatewayTimeout)
				_, _ = io.WriteString(w, `{"code":5002,"message":"unconfirmed","data":{"submission_id":"s","task_id":"unknown","submission_state":"submission_unknown"}}`)
				return
			}
			id := "hd"
			if gjson.GetBytes(body, "resolution").String() == "480p" {
				id = "draft"
			}
			_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"`+id+`","task_status":"submitted"}}`)
		case "POST /text-to-video/kling-4.5-preview":
			_, _ = io.WriteString(w, `{"code":0,"data":{"id":"native","status":"submitted"}}`)
		case "GET /v1/videos/draft":
			_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"draft","task_status":"succeed","task_result":{"videos":[{"id":"draft-0","url":"https://v.example/0.mp4","duration":"5","expires_at":1893456000000}]}}}`)
		case "POST /v1/videos/draft-to-video":
			upgraded = append(upgraded, string(body))
			_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"final","task_status":"submitted"}}`)
		case "GET /v1/videos/text2video/hd":
			_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"hd","task_status":"processing"}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"code":1203,"message":"not found"}`)
		}
	})
	key := klingRelayKey()
	// Every binding is written twice: under the current and the legacy hash.
	draft := []time.Duration{service.KlingDraftBindingTTL, service.KlingDraftBindingTTL}
	standard := []time.Duration{24 * time.Hour, 24 * time.Hour}
	for _, tc := range []struct {
		endpoint     service.KlingEndpoint
		target, body string
		ttls         []time.Duration
	}{
		{service.KlingEndpointText2Video, "/kling/v1/videos/text2video", `{"model_name":"kling-v4-5-preview","prompt":"rain"}`, draft},
		{service.KlingEndpointText2Video, "/kling/v1/videos/text2video", `{"model_name":"kling-4.5","prompt":"unknown"}`, draft},
		{service.KlingEndpointKling45Text, "/kling/v1/text-to-video/kling-4.5-preview", `{"prompt":"rain"}`, draft},
		{service.KlingEndpointText2Video, "/kling/v1/videos/text2video", `{"model_name":"kling-v4-5-preview","prompt":"rain","resolution":"1080p"}`, standard},
		{service.KlingEndpointText2Video, "/kling/v1/videos/text2video", `{"model_name":"kling-v3","prompt":"rain"}`, standard},
	} {
		f.bindings.ttls = nil
		f.submit(tc.endpoint, tc.target, tc.body, key)
		require.Equal(t, tc.ttls, f.bindings.ttls, tc.body)
	}

	// A day and an hour later only the draft bindings remain.
	f.bindings.expireShorterThan(25 * time.Hour)
	f.bindings.ttls = nil
	w := f.submit(service.KlingEndpointDraftToVideo, "/kling/v1/videos/draft-to-video", `{"draft_id":"draft-0"}`, key)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, []string{`{"draft_id":"draft-0"}`}, upgraded, "the upgrade reached the draft's account")
	require.Equal(t, standard, f.bindings.ttls, "the 1080p final video is not a draft")
	w = f.query(service.KlingEndpointQueryVideo, "/kling/v1/videos/text2video/hd", "hd", key)
	require.Equal(t, http.StatusNotFound, w.Code, "the 1080p task kept the default binding: %s", w.Body.String())
}

// An omitted resolution is billed at the tier video2api renders, and that
// tier is forwarded so both agree. An explicit resolution is never changed.
func TestKlingRelayForwardsTheBilledDefaultResolution(t *testing.T) {
	var bodies []string
	f := newKlingRelayFixture(t, config.RunModeSimple, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(body))
		id := strconv.Itoa(len(bodies))
		if strings.HasPrefix(r.URL.Path, "/text-to-video/") {
			_, _ = io.WriteString(w, `{"code":0,"data":{"id":"n`+id+`","status":"submitted"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"t`+id+`","task_status":"submitted"}}`)
	})
	key := klingRelayKey()
	for _, tc := range []struct {
		endpoint                 service.KlingEndpoint
		target, body, path, want string
	}{
		{service.KlingEndpointText2Video, "/kling/v1/videos/text2video", `{"model_name":"kling-v3","prompt":"rain","mode":"std","duration":5}`, "resolution", "1080p"},
		{service.KlingEndpointText2Video, "/kling/v1/videos/text2video", `{"model_name":"kling-v3","prompt":"rain","mode":"pro","duration":5}`, "resolution", "1080p"},
		{service.KlingEndpointKling4Text, "/kling/v1/text-to-video/kling-4.0", `{"prompt":"rain","settings":{"duration":5}}`, "settings.resolution", "720p"},
		{service.KlingEndpointText2Video, "/kling/v1/videos/text2video", `{"model_name":"kling-v3","prompt":"rain","resolution":"720p"}`, "resolution", "720p"},
	} {
		w := f.submit(tc.endpoint, tc.target, tc.body, key)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		forwarded := bodies[len(bodies)-1]
		require.Equal(t, tc.want, gjson.Get(forwarded, tc.path).String(), tc.body)
		require.Equal(t, tc.want, *f.usage.logs[len(f.usage.logs)-1].VideoResolution, tc.body)
	}
	require.JSONEq(t, `{"model_name":"kling-v3","prompt":"rain","resolution":"720p"}`, bodies[3], "an explicit resolution is forwarded as sent")
	require.JSONEq(t, `{"model_name":"kling-v3","prompt":"rain","mode":"std","duration":5,"resolution":"1080p"}`, bodies[0])
}

// The source lookup of a draft upgrade is a status query by the same caller:
// it settles the source's unknown submission once, and only once.
func TestKlingRelayDraftLookupSettlesItsSourceOnce(t *testing.T) {
	f := newKlingRelayFixture(t, config.RunModeSimple, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/videos/text2video":
			w.WriteHeader(http.StatusGatewayTimeout)
			_, _ = io.WriteString(w, `{"code":5002,"message":"unconfirmed","data":{"submission_id":"s","task_id":"src","submission_state":"submission_unknown"}}`)
		case "GET /v1/videos/src", "GET /v1/videos/text2video/src":
			_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"src","task_status":"succeed","task_result":{"videos":[{"id":"src-0","url":"https://v.example/0.mp4","duration":"5","expires_at":1893456000000}]}}}`)
		case "POST /v1/videos/draft-to-video":
			_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"final","task_status":"submitted"}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"code":1203,"message":"not found"}`)
		}
	})
	key := klingRelayKey()
	f.submit(service.KlingEndpointText2Video, "/kling/v1/videos/text2video", `{"model_name":"kling-v4-5-preview","prompt":"rain"}`, key)
	require.Empty(t, f.usage.logs, "an unknown submission waits for a status query")
	w := f.submit(service.KlingEndpointDraftToVideo, "/kling/v1/videos/draft-to-video", `{"draft_id":"src-0"}`, key)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	w = f.query(service.KlingEndpointQueryVideo, "/kling/v1/videos/text2video/src", "src", key)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Len(t, f.usage.logs, 2, "the source once at 480p, then the upgrade at 1080p")
	require.Equal(t, []string{"480p", "1080p"}, []string{*f.usage.logs[0].VideoResolution, *f.usage.logs[1].VideoResolution})
}

func TestKling45UnifiedSheetToStudioUpgrade(t *testing.T) {
	f := newKlingRelayFixture(t, config.RunModeSimple, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/videos/image2video":
			if gjson.GetBytes(body, "reference_images.1.name").String() != "image_2" || gjson.GetBytes(body, "model_name").String() != service.KlingModel45 {
				t.Errorf("wrong sheet %s", body)
			}
			_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"source","task_status":"submitted"}}`)
		case "GET /v1/videos/source":
			_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"source","task_status":"succeed","task_result":{"videos":[{"id":"source-0","url":"https://v.example/a.mp4","duration":"8","expires_at":1999999999000}]}}}`)
		case "POST /v1/videos/draft-to-video":
			if string(body) != `{"draft_id":"source-0"}` {
				t.Errorf("unexpected draft %s", body)
			}
			_, _ = io.WriteString(w, `{"code":0,"data":{"task_id":"final","task_status":"submitted"}}`)
		case "GET /v1/videos/draft-to-video/final":
			_, _ = io.WriteString(w, klingRelaySucceeded("final"))
		default:
			w.WriteHeader(404)
		}
	})
	key := klingRelayKey()
	c, w := f.context(context.Background(), "POST", "/v1/videos", `{"model":"kling-4-5","duration":8,"video_mode":"reference","prompt":"rain","reference_images":[{"name":"image_1","url":"https://v.example/a.png"},{"name":"image_2","url":"https://v.example/b.png"}]}`, key)
	f.h.UnifiedKlingVideo(c)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Equal(t, "klingi2v:source", gjson.GetBytes(w.Body.Bytes(), "id").String())
	for i, submit := range []gin.HandlerFunc{f.h.KlingStudioGeneration, f.h.UnifiedKlingVideo} {
		c, w = f.context(context.Background(), "POST", "/v1/videos", `{"model":"kling-v4-5","draft_id":"source-0"}`, key)
		submit(c)
		require.Equal(t, 200, w.Code, w.Body.String())
		require.Equal(t, "klingdraft:final", gjson.GetBytes(w.Body.Bytes(), "id").String())
		require.Len(t, f.usage.logs, i+2)
		require.InDelta(t, 2.4, f.usage.logs[i+1].ActualCost, 1e-9)
		c, w = f.context(context.Background(), "GET", "/v1/videos/klingdraft:final", "", key)
		c.Params = gin.Params{{Key: "request_id", Value: "klingdraft:final"}}
		f.h.UnifiedKlingQuery(c, false)
		require.Equal(t, 200, w.Code, w.Body.String())
		require.Equal(t, "completed", gjson.GetBytes(w.Body.Bytes(), "status").String())
	}
	f.slots.assertReleased(t)
}

func TestKling45DraftAdmissionRequiresFinalPrice(t *testing.T) {
	m := mediaModel{ID: service.KlingModel45, Capabilities: service.VideoStudioCapabilities(service.KlingModel45), UnitPrices: map[string]float64{"480p": 0.1}}
	for _, priced := range []bool{false, true} {
		if priced {
			m.UnitPrices["1080p"] = 0.3
		}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{"model":"kling-4-5","draft_id":"source-0"}`))
		require.Equal(t, priced, admitVideoOption(c, m))
		if !priced {
			require.Equal(t, 400, w.Code)
		}
	}
}

func TestKlingBinaryMediaDoesNotCreateBillingReceipt(t *testing.T) {
	f := newKlingRelayFixture(t, config.RunModeSimple, func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if string(data) != "0000ftypisom" || r.Header.Get("Content-Type") != "video/mp4" || r.ContentLength != 12 || r.URL.Path != "/v1/reference-media" || len(r.Header.Get("X-Kling-Caller")) != 64 || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			t.Error("media request was not relayed intact")
		}
		_, _ = io.WriteString(w, `{"code":0,"data":{"kind":"video","url":"https://cdn.example/clip.mp4"}}`)
	})
	key := klingRelayKey()
	for _, tc := range []struct {
		mime string
		size int64
		want int
	}{{"video/mp4", -1, 411}, {"audio/wav", 0, 413}, {"video/mp4", service.KlingMaxMediaBytes + 1, 413}, {"multipart/form-data", 12, 415}, {"video/mp4", 12, 200}} {
		c, w := f.context(context.Background(), http.MethodPost, "/kling/v1/reference-media", "0000ftypisom", key)
		c.Request.ContentLength = tc.size
		c.Request.Header.Set("Content-Type", tc.mime)
		f.h.KlingReferenceMedia(c)
		require.Equal(t, tc.want, w.Code, w.Body.String())
	}
	require.Len(t, f.requests, 1)
}

func TestKlingLiveCatalogAndMapping(t *testing.T) {
	f := newKlingRelayFixture(t, config.RunModeSimple, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"code":0,"data":{"models":[{"id":"kling-v4","type":"video","capabilities":{"tools":["text_to_video"],"by_tool":{"text_to_video":{"resolution":["1080p"],"imageCount":["1","2"]}}}},{"id":"kling-o1","type":"video"}]}}`)
	})
	key := klingRelayKey()
	key.Group.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"kling-v4"}}
	for i := 0; i < 2; i++ {
		c, w := f.context(context.Background(), http.MethodGet, "/kling/v1/models", "", key)
		f.h.KlingModels(c)
		require.Equal(t, 200, w.Code, w.Body.String())
		require.Equal(t, "kling-v4", gjson.Get(w.Body.String(), "data.0.id").String())
		require.Len(t, gjson.Get(w.Body.String(), "data").Array(), 1)
	}
	require.Len(t, f.requests, 1)
}
