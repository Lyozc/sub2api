package service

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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dreaminaHTTPUpstream sends requests to an httptest server that mimics video2api.
type dreaminaHTTPUpstream struct {
	HTTPUpstream
	client *http.Client
}

func (u dreaminaHTTPUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return u.client.Do(req)
}

func dreaminaTestRelay(t *testing.T, handler http.HandlerFunc) (*OpenAIGatewayService, *Account) {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	account := &Account{ID: 5, Platform: PlatformKling, Credentials: map[string]any{"api_key": "access|secret", "base_url": server.URL + "/kling/v1"}}
	return &OpenAIGatewayService{httpUpstream: dreaminaHTTPUpstream{client: server.Client()}}, account
}

func TestDreaminaContentForwardsIndexAndOneRange(t *testing.T) {
	require.Len(t, dreaminaTestCaller, 64)
	video := testMP4 + strings.Repeat("v", 64)
	var mu sync.Mutex
	var seen []string
	service, account := dreaminaTestRelay(t, func(w http.ResponseWriter, r *http.Request) {
		// Server goroutine: assert, not require.
		assert.Equal(t, dreaminaTestCaller, r.Header.Get("X-Video2api-Caller"))
		assert.Equal(t, "/dreamina/v1/videos/"+dreaminaTestTask+"/content", r.URL.Path)
		mu.Lock()
		seen = append(seen, r.URL.RawQuery+"|"+r.Header.Get("Range"))
		mu.Unlock()
		// Like the relay: 206 with Content-Range, 416 with "bytes */size".
		w.Header().Set("Content-Type", "video/mp4")
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader(video))
	})
	ctx := WithKlingCaller(context.Background(), dreaminaTestCaller)
	read := func(index int, byteRange string) (*http.Response, string) {
		t.Helper()
		resp, err := service.DreaminaContent(ctx, account, "videos", dreaminaTestTask, index, byteRange)
		require.NoError(t, err)
		defer func() { require.NoError(t, resp.Body.Close()) }()
		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp, string(raw)
	}
	size := strconv.Itoa(len(video))

	resp, body := read(0, "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, video, body)
	require.Equal(t, "bytes", resp.Header.Get("Accept-Ranges"))
	require.Empty(t, resp.Header.Get("Content-Range"))

	resp, body = read(2, "bytes=40-49")
	require.Equal(t, http.StatusPartialContent, resp.StatusCode)
	require.Equal(t, video[40:50], body)
	require.Equal(t, int64(10), resp.ContentLength)
	require.Equal(t, "bytes 40-49/"+size, resp.Header.Get("Content-Range"))

	// A range from byte 0 must still start with an MP4 header.
	resp, body = read(0, "bytes=0-11")
	require.Equal(t, http.StatusPartialContent, resp.StatusCode)
	require.Equal(t, video[:12], body)

	resp, body = read(1, "bytes=-8")
	require.Equal(t, http.StatusPartialContent, resp.StatusCode)
	require.Equal(t, video[len(video)-8:], body)

	// Several ranges are not forwarded; the whole file comes back.
	resp, body = read(0, "bytes=0-1,4-5")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, video, body)

	_, err := service.DreaminaContent(ctx, account, "videos", dreaminaTestTask, 0, "bytes=500-")
	var upstream *DreaminaUpstreamError
	require.ErrorAs(t, err, &upstream)
	require.Equal(t, http.StatusRequestedRangeNotSatisfiable, upstream.StatusCode)
	require.Equal(t, "bytes */"+size, upstream.ContentRange)

	mu.Lock()
	require.Equal(t, []string{"|", "index=2|bytes=40-49", "|bytes=0-11", "index=1|bytes=-8", "|", "|bytes=500-"}, seen)
	mu.Unlock()

	_, err = service.DreaminaContent(ctx, account, "videos", dreaminaTestTask, DreaminaMaxContentIndex+1, "")
	require.ErrorAs(t, err, &upstream)
	require.Equal(t, http.StatusBadRequest, upstream.StatusCode)
	_, err = service.DreaminaContent(context.Background(), account, "videos", dreaminaTestTask, 0, "")
	require.ErrorContains(t, err, "missing Dreamina caller")
	mu.Lock()
	defer mu.Unlock()
	require.Len(t, seen, 6)
}

func TestDreaminaContentWaitsForSlowFirstByteAndEndsStalledReads(t *testing.T) {
	headerTimeout, idleTimeout := dreaminaContentHeaderTimeout, dreaminaContentIdleTimeout
	t.Cleanup(func() { dreaminaContentHeaderTimeout, dreaminaContentIdleTimeout = headerTimeout, idleTimeout })
	dreaminaContentHeaderTimeout, dreaminaContentIdleTimeout = 2*time.Second, 200*time.Millisecond

	video := testMP4 + strings.Repeat("v", 4096)
	service, account := dreaminaTestRelay(t, func(w http.ResponseWriter, r *http.Request) {
		wait := func(d time.Duration) bool {
			select {
			case <-time.After(d):
				return true
			case <-r.Context().Done():
				return false
			}
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Length", strconv.Itoa(len(video)))
		switch r.URL.Query().Get("index") {
		case "":
			// The relay fills its cache first: the first byte comes later
			// than the idle window but inside the header window.
			if wait(500 * time.Millisecond) {
				_, _ = io.WriteString(w, video)
			}
		case "1":
			wait(5 * time.Second)
		case "2":
			_, _ = io.WriteString(w, video[:1024])
			w.(http.Flusher).Flush()
			if wait(5 * time.Second) {
				_, _ = io.WriteString(w, video[1024:])
			}
		}
	})
	ctx := WithKlingCaller(context.Background(), dreaminaTestCaller)

	resp, err := service.DreaminaContent(ctx, account, "videos", dreaminaTestTask, 0, "")
	require.NoError(t, err)
	// A reader that pauses longer than the idle window between reads, such
	// as a paused player, still receives the whole file.
	var got []byte
	buf := make([]byte, 1024)
	for {
		n, err := resp.Body.Read(buf)
		got = append(got, buf[:n]...)
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		time.Sleep(300 * time.Millisecond)
	}
	require.NoError(t, resp.Body.Close())
	require.Equal(t, video, string(got))

	start := time.Now()
	_, err = service.DreaminaContent(ctx, account, "videos", dreaminaTestTask, 1, "")
	var upstream *DreaminaUpstreamError
	require.ErrorAs(t, err, &upstream)
	require.Equal(t, http.StatusGatewayTimeout, upstream.StatusCode)
	require.Less(t, time.Since(start), 4500*time.Millisecond)

	resp, err = service.DreaminaContent(ctx, account, "videos", dreaminaTestTask, 2, "")
	require.NoError(t, err)
	start = time.Now()
	got, err = io.ReadAll(resp.Body)
	require.Error(t, err)
	require.Equal(t, video[:1024], string(got))
	require.Less(t, time.Since(start), 4*time.Second)
	require.NoError(t, resp.Body.Close())
}

func TestDreaminaContentSizeCapsAndClientErrors(t *testing.T) {
	ctx := WithKlingCaller(context.Background(), dreaminaTestCaller)
	account := &Account{Platform: PlatformKling, Credentials: map[string]any{"api_key": "access|secret", "base_url": "https://relay.example"}}
	for _, tc := range []struct {
		media, contentType string
		size               int64
		ok                 bool
	}{
		{"videos", "video/mp4", 300 << 20, true},
		{"videos", "video/mp4", DreaminaMaxVideoBytes + 1, false},
		{"images", "image/png", 100 << 20, true},
		{"images", "image/png", DreaminaMaxImageBytes + 1, false},
	} {
		service := &OpenAIGatewayService{httpUpstream: dreaminaTransportStub{do: func(*http.Request, int64) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, ContentLength: tc.size, Header: http.Header{"Content-Type": {tc.contentType}}, Body: io.NopCloser(strings.NewReader(testMP4))}, nil
		}}}
		resp, err := service.DreaminaContent(ctx, account, tc.media, dreaminaTestTask, 0, "")
		if !tc.ok {
			require.Error(t, err, tc.size)
			continue
		}
		require.NoError(t, err, tc.size)
		require.NoError(t, resp.Body.Close())
	}

	// Catalog checks on the relay answer 400 with error.field; that stays a
	// client error with the relay's message and body.
	const refusal = `{"error":{"message":"duration must be between 4 and 15 for this model","field":"duration"}}`
	service := &OpenAIGatewayService{httpUpstream: dreaminaTransportStub{do: func(*http.Request, int64) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusBadRequest, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(refusal))}, nil
	}}}
	_, err := service.DreaminaQuote(ctx, account, "videos", []byte(`{"model":"seedance_2.0_mini","duration":99}`), "draft-key")
	var upstream *DreaminaUpstreamError
	require.ErrorAs(t, err, &upstream)
	require.Equal(t, http.StatusBadRequest, upstream.StatusCode)
	require.Equal(t, "duration must be between 4 and 15 for this model", upstream.Message)
	require.JSONEq(t, refusal, string(upstream.Body))
}

func TestDreaminaCatalogPromptLimitsOutputsAndImageModes(t *testing.T) {
	count := func(n int) *int { return &n }
	imageFlags := func(prompt DreaminaModeFlag) []DreaminaModeFlag {
		return []DreaminaModeFlag{prompt, {Flag: "--ratio", Values: []string{"1:1"}}, {Flag: "--resolution", Values: []string{"2K"}}, {Flag: "--count", Min: 1, Max: 8}}
	}
	image := DreaminaModel{ID: "seedream_4.7", Modes: []DreaminaModelMode{
		{Name: "i2i", Flags: imageFlags(DreaminaModeFlag{Flag: "--prompt", MaxLength: 4000}),
			References: DreaminaReferences{Min: 1, Max: 6, Types: []DreaminaMediaLimit{{MediaType: "image", Min: 1, Max: 6}}}},
		{Name: "t2i", Flags: imageFlags(DreaminaModeFlag{Flag: "--prompt", MinLength: 1, MaxLength: 20000}),
			References: DreaminaReferences{Max: 14, Types: []DreaminaMediaLimit{{MediaType: "image", Max: 14}}}},
	}}
	references := []DreaminaAsset{{ID: dreaminaTestAsset, MediaType: "image"}, {ID: dreaminaTestTask, MediaType: "image"}}
	plan := DreaminaVideoPlan{Model: image.ID, Mode: "i2i", Content: []DreaminaTextPart{{Type: "text"}}, References: references, Resolution: "2K", Ratio: "1:1", Count: count(4)}
	require.NoError(t, image.ValidateImage(plan), "image-to-image with four outputs")
	plan.Count = count(9)
	require.Error(t, image.ValidateImage(plan), "above the catalog's --count max")
	plan.Count, plan.References = count(8), nil
	require.Error(t, image.ValidateImage(plan), "image-to-image needs a reference")
	plan.References = []DreaminaAsset{{ID: dreaminaTestAsset, MediaType: "video"}}
	require.Error(t, image.ValidateImage(plan))
	plan.Mode, plan.References = "", references[:1]
	plan.Content[0].Text = strings.Repeat("字", 20000)
	require.NoError(t, image.ValidateImage(plan), "text-to-image with a reference and the catalog's 20000-character prompt")
	plan.Content[0].Text += "字"
	require.Error(t, image.ValidateImage(plan))
	require.Equal(t, 20000, image.ImageStudioCapabilities().PromptMax)

	video := DreaminaModel{ID: "dreamina_happywan", Modes: []DreaminaModelMode{{Name: "t2v", Flags: []DreaminaModeFlag{
		{Flag: "--duration", Values: []string{"5"}}, {Flag: "--resolution", Values: []string{"720P"}}, {Flag: "--ratio", Values: []string{"16:9"}},
		{Flag: "--prompt", MaxLength: 20000}, {Flag: "--count", Min: 1, Max: 4},
	}}}}
	vplan := DreaminaVideoPlan{Model: video.ID, Content: []DreaminaTextPart{{Type: "text", Text: strings.Repeat("a", 15000)}}, Resolution: "720p", Duration: 5, Ratio: "16:9", Count: count(4)}
	require.NoError(t, video.ValidateVideo(vplan), "above the former 12000-character cap")
	require.Equal(t, 20000, video.VideoStudioCapabilities()["t2v"].PromptMax)
	vplan.Count = count(5)
	require.Error(t, video.ValidateVideo(vplan))
	vplan.Count = count(0)
	require.Error(t, video.ValidateVideo(vplan))
	// Without a catalog maxLength, the 100000-character bound applies.
	video.Modes[0].Flags[3] = DreaminaModeFlag{Flag: "--prompt"}
	vplan.Count = nil
	vplan.Content[0].Text = strings.Repeat("a", DreaminaMaxPromptRunes)
	require.NoError(t, video.ValidateVideo(vplan))
	vplan.Content[0].Text += "a"
	require.Error(t, video.ValidateVideo(vplan))
	require.Equal(t, DreaminaMaxPromptRunes, DreaminaModeFlag{MaxLength: 250000}.promptMax())
	// The body limit never rejects a prompt the catalog allows.
	require.GreaterOrEqual(t, DreaminaMaxRequestBytes, 6*DreaminaMaxPromptRunes+64<<10)
	// A mode without --count makes one output.
	video.Modes[0].Flags = video.Modes[0].Flags[:4]
	vplan.Content[0].Text, vplan.Count = "boat", count(2)
	require.Error(t, video.ValidateVideo(vplan))
	vplan.Count = count(1)
	require.NoError(t, video.ValidateVideo(vplan))
	// A --count flag that lists values allows exactly those.
	video.Modes[0].Flags = append(video.Modes[0].Flags, DreaminaModeFlag{Flag: "--count", Values: []string{"1", "2", "4"}})
	vplan.Count = count(4)
	require.NoError(t, video.ValidateVideo(vplan))
	vplan.Count = count(3)
	require.Error(t, video.ValidateVideo(vplan))
	stepped := DreaminaModelMode{Flags: []DreaminaModeFlag{{Flag: "--count", Min: 2, Max: 8, Step: 2}}}
	require.True(t, stepped.allowsCount(count(6)))
	require.False(t, stepped.allowsCount(count(3)))
	require.False(t, stepped.allowsCount(count(1)))
	// Every output is billed, so a catalog above the cap is not trusted.
	wide := DreaminaModelMode{Flags: []DreaminaModeFlag{{Flag: "--count", Min: 1, Max: 100}}}
	require.True(t, wide.allowsCount(count(DreaminaMaxOutputs)))
	require.False(t, wide.allowsCount(count(DreaminaMaxOutputs+1)))

	price := 0.25
	group := &Group{ImagePrice2K: &price, VideoPrice720P: &price, RateMultiplier: 2}
	unit, total := DreaminaRetailQuote(DreaminaVideoPlan{Resolution: "2K", Count: count(3)}, "images", group)
	require.InDelta(t, 0.25, *unit, 1e-9)
	require.InDelta(t, 1.5, *total, 1e-9, "three images at 0.25 with a 2x rate")
	_, total = DreaminaRetailQuote(DreaminaVideoPlan{Model: video.ID, Resolution: "720p", Duration: 5, Count: count(2)}, "videos", group)
	require.InDelta(t, 5.0, *total, 1e-9, "two 5-second videos at 0.25 per second with a 2x rate")
	_, total = DreaminaRetailQuote(DreaminaVideoPlan{Model: video.ID, Resolution: "720p", Duration: 5}, "videos", group)
	require.InDelta(t, 2.5, *total, 1e-9, "count omitted is one output")
}
