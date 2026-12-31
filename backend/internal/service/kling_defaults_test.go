package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// An omitted resolution is priced and billed at the tier video2api renders,
// and KlingForwardBody sends that tier upstream where the route accepts it.
func TestKlingDefaultResolutionIsBilledAndForwarded(t *testing.T) {
	for _, tc := range []struct {
		name, model, body string
		endpoint          KlingEndpoint
		tier, forwarded   string // forwarded "" means the body is sent unchanged
	}{
		{"v3 std", "kling-v3", `{"duration":5,"mode":"std","model_name":"kling-v3","prompt":"rain"}`, KlingEndpointText2Video, "1080p", "1080p"},
		{"v3 pro", "kling-v3", `{"mode":"pro","model_name":"kling-v3","prompt":"rain"}`, KlingEndpointText2Video, "1080p", "1080p"},
		{"v2-6 image", "kling-v2-6", `{"image":"https://v.example/a.png","model_name":"kling-v2-6"}`, KlingEndpointImage2Video, "1080p", "1080p"},
		{"v4 legacy", "kling-v4", `{"model_name":"kling-v4","prompt":"rain"}`, KlingEndpointText2Video, "720p", "720p"},
		{"4.0 native text", "kling-4.0", `{"prompt":"rain","settings":{"duration":5}}`, KlingEndpointKling4Text, "720p", "720p"},
		{"4.0 native image", "kling-4.0", `{"contents":[{"type":"first_frame","url":"https://v.example/a.png"}]}`, KlingEndpointKling4Image, "720p", "720p"},
		{"flash legacy", "kling-v4-flash", `{"model_name":"kling-v4-flash","prompt":"rain"}`, KlingEndpointText2Video, "720p", "720p"},
		{"flash pro has no 1080p", "kling-v4-flash", `{"mode":"pro","model_name":"kling-v4-flash","prompt":"rain"}`, KlingEndpointText2Video, "1080p", ""},
		{"4.5", "kling-v4-5-preview", `{"model_name":"kling-v4-5-preview","prompt":"rain"}`, KlingEndpointText2Video, "480p", "480p"},
		{"3.0 turbo", "kling-v3-turbo", `{"model_name":"kling-v3-turbo","prompt":"rain"}`, KlingEndpointText2Video, "720p", "720p"},
		{"explicit tier", "kling-v3", `{"model_name":"kling-v3","prompt":"rain","resolution":"720p"}`, KlingEndpointText2Video, "720p", ""},
		{"4.0 omni keeps 1080p", "kling-4.0", `{"contents":[{"type":"prompt","text":"rain"}]}`, KlingEndpointKling4Omni, "1080p", ""},
		{"flash native keeps 720p", "kling-v4-flash", `{"prompt":"rain"}`, KlingEndpointFlashText, "720p", ""},
		{"no catalog entry", "kling-v1", `{"model_name":"kling-v1","prompt":"rain"}`, KlingEndpointText2Video, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			usage, err := PrepareKlingUsage(context.Background(), tc.endpoint, tc.model, []byte(tc.body))
			require.NoError(t, err)
			require.Equal(t, tc.tier, usage.VideoResolution)
			forwarded, err := KlingForwardBody(tc.endpoint, tc.model, []byte(tc.body), usage)
			require.NoError(t, err)
			if tc.forwarded == "" {
				require.Equal(t, tc.body, string(forwarded))
				return
			}
			path := "resolution"
			if tc.endpoint == KlingEndpointKling4Text || tc.endpoint == KlingEndpointKling4Image {
				path = "settings.resolution"
			}
			require.Equal(t, tc.forwarded, gjson.GetBytes(forwarded, path).String())
			again, err := KlingForwardBody(tc.endpoint, tc.model, []byte(tc.body), usage)
			require.NoError(t, err)
			require.Equal(t, string(forwarded), string(again), "a retry sends the same body")
		})
	}
}

func TestKlingVideoBindingTTLCoversTheDraftWindow(t *testing.T) {
	require.Greater(t, KlingDraftBindingTTL, 14*24*time.Hour)
	require.Equal(t, KlingDraftBindingTTL, KlingVideoBindingTTL(KlingRequestUsage{BillingModel: KlingModel45, VideoResolution: VideoBillingResolution480P}))
	require.Zero(t, KlingVideoBindingTTL(KlingRequestUsage{BillingModel: KlingModel45, VideoResolution: VideoBillingResolution1080P}))
	require.Zero(t, KlingVideoBindingTTL(KlingRequestUsage{BillingModel: "kling-v3", VideoResolution: VideoBillingResolution480P}))
}

// Kling 4.0 text and frame video has native audio, like 4.5: sound is
// accepted, and a request that sets it takes the legacy route, where
// video2api warns that silence cannot be guaranteed.
func TestKlingStudioAcceptsSoundForKling40(t *testing.T) {
	for _, body := range []string{
		`{"model":"kling-4.0","prompt":"rain","duration":5,"sound":"off"}`,
		`{"model":"kling-v4-flash","prompt":"rain","duration":5,"sound":"on"}`,
	} {
		require.NoError(t, ValidateVideoStudioRequest([]byte(body)), body)
	}
	endpoint, payload, model, err := BuildKlingStudioRequest([]byte(`{"model":"kling-4.0","prompt":"rain","duration":5,"sound":"off"}`))
	require.NoError(t, err)
	require.Equal(t, KlingEndpointText2Video, endpoint)
	require.Equal(t, "kling-4.0", model)
	require.Equal(t, "kling-4.0", gjson.GetBytes(payload, "model_name").String())
	require.Equal(t, "off", gjson.GetBytes(payload, "sound").String())
	require.Equal(t, "720p", gjson.GetBytes(payload, "resolution").String())

	endpoint, _, _, err = BuildKlingStudioRequest([]byte(`{"model":"kling-4.0","prompt":"rain","duration":5}`))
	require.NoError(t, err)
	require.Equal(t, KlingEndpointKling4Text, endpoint, "without sound 4.0 keeps its native route")
}
