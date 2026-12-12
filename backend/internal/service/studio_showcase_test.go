package service

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type studioShowcaseRepoStub struct {
	data    map[string]string
	readErr error
}

func (r *studioShowcaseRepoStub) Get(_ context.Context, key string) (*Setting, error) {
	if r.readErr != nil {
		return nil, r.readErr
	}
	if v, ok := r.data[key]; ok {
		return &Setting{Key: key, Value: v}, nil
	}
	return nil, ErrSettingNotFound
}
func (r *studioShowcaseRepoStub) GetValue(_ context.Context, key string) (string, error) {
	if r.readErr != nil {
		return "", r.readErr
	}
	if v, ok := r.data[key]; ok {
		return v, nil
	}
	return "", ErrSettingNotFound
}
func (r *studioShowcaseRepoStub) Set(_ context.Context, key, value string) error {
	if r.data == nil {
		r.data = map[string]string{}
	}
	r.data[key] = value
	return nil
}
func (r *studioShowcaseRepoStub) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := map[string]string{}
	for _, k := range keys {
		if v, ok := r.data[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}
func (r *studioShowcaseRepoStub) SetMultiple(_ context.Context, settings map[string]string) error {
	if r.data == nil {
		r.data = map[string]string{}
	}
	for k, v := range settings {
		r.data[k] = v
	}
	return nil
}
func (r *studioShowcaseRepoStub) GetAll(_ context.Context) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range r.data {
		out[k] = v
	}
	return out, nil
}
func (r *studioShowcaseRepoStub) Delete(_ context.Context, key string) error {
	delete(r.data, key)
	return nil
}

func TestStudioShowcaseConfig_DefaultsAndRoundTrip(t *testing.T) {
	repo := &studioShowcaseRepoStub{data: map[string]string{}}
	svc := NewSettingService(repo, &config.Config{})

	def, err := svc.GetStudioShowcaseConfig(context.Background())
	require.NoError(t, err)
	require.True(t, def.Chat.Enabled)
	require.False(t, def.Chat.UseCustom)
	require.Empty(t, def.Chat.Items)
	require.True(t, def.Image.Enabled)
	require.True(t, def.Video.Enabled)

	png1px := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("fakepng"))
	saved, err := svc.SaveStudioShowcaseConfig(context.Background(), &StudioShowcaseConfig{
		Chat: StudioShowcaseChatConfig{
			Enabled:   true,
			UseCustom: true,
			Items: []StudioChatShowcaseItem{
				{ID: "", RoleID: "storyboard", Title: " 6-shot product video ", Prompt: " Break into 6 shots ", ImageURL: png1px},
				{ID: "chat-1", RoleID: "", Title: "General copy", Prompt: "Write ad copy", ImageURL: "/lyozc-avatar.png"},
			},
		},
		Image: StudioShowcaseMediaConfig{
			Enabled:        true,
			UseCustomChips: true,
			Chips:          []StudioQuickChipItem{{Label: "Studio Shot", Prompt: "Clean product studio shot", Icon: "unknown-icon"}},
			UseCustomCards: true,
			Cards: []StudioMediaShowcaseCard{
				{Tag: "Product", Title: "Glass Bottle", Subtitle: "Studio light", Prompt: "Amber bottle", ImageURL: "https://cdn.example.com/bottle.webp", VideoURL: "https://cdn.example.com/ignored.mp4"},
			},
		},
		Video: StudioShowcaseMediaConfig{
			Enabled:        false,
			UseCustomChips: false,
			UseCustomCards: true,
			Cards: []StudioMediaShowcaseCard{
				{Tag: "Cinema", Title: "Coastal Road", Subtitle: "Sunset dolly", Prompt: "Sunset coastal road", ImageURL: "https://cdn.example.com/coast.webp", VideoURL: "https://cdn.example.com/coast.mp4"},
			},
		},
	})
	require.NoError(t, err)
	require.Equal(t, "chat-1", saved.Chat.Items[0].ID)
	require.Equal(t, "chat-1-2", saved.Chat.Items[1].ID)
	require.Equal(t, "6-shot product video", saved.Chat.Items[0].Title)
	require.Equal(t, "sparkles", saved.Image.Chips[0].Icon)
	require.Empty(t, saved.Image.Cards[0].VideoURL, "image cards should strip video_url")
	require.Equal(t, "https://cdn.example.com/coast.mp4", saved.Video.Cards[0].VideoURL)

	// Cached read should return cloned copy matching saved state
	loaded, err := svc.GetStudioShowcaseConfig(context.Background())
	require.NoError(t, err)
	require.Equal(t, saved, loaded)

	// Mutating returned slice must not corrupt cache
	loaded.Chat.Items[0].Title = "mutated"
	loadedAgain, err := svc.GetStudioShowcaseConfig(context.Background())
	require.NoError(t, err)
	require.Equal(t, "6-shot product video", loadedAgain.Chat.Items[0].Title)
}

func TestStudioShowcaseConfig_ValidationRejectsUnsafeURLsAndBadInput(t *testing.T) {
	base := DefaultStudioShowcaseConfig()

	t.Run("reject svg data url", func(t *testing.T) {
		cfg := cloneStudioShowcaseConfig(base)
		cfg.Image.UseCustomCards = true
		cfg.Image.Cards = []StudioMediaShowcaseCard{{
			Title:    "Bad",
			Prompt:   "test",
			ImageURL: "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte("<svg/>")),
		}}
		_, err := NormalizeAndValidateStudioShowcaseConfig(cfg)
		require.Error(t, err)
	})

	t.Run("reject javascript video url", func(t *testing.T) {
		cfg := cloneStudioShowcaseConfig(base)
		cfg.Video.UseCustomCards = true
		cfg.Video.Cards = []StudioMediaShowcaseCard{{
			Title:    "Bad video",
			Prompt:   "test",
			VideoURL: "javascript:alert(1)",
		}}
		_, err := NormalizeAndValidateStudioShowcaseConfig(cfg)
		require.Error(t, err)
	})

	t.Run("reject protocol-relative url", func(t *testing.T) {
		cfg := cloneStudioShowcaseConfig(base)
		cfg.Chat.UseCustom = true
		cfg.Chat.Items = []StudioChatShowcaseItem{{
			Title:    "Bad relative",
			Prompt:   "test",
			ImageURL: "//evil.example.com/x.png",
		}}
		_, err := NormalizeAndValidateStudioShowcaseConfig(cfg)
		require.Error(t, err)
	})

	t.Run("reject invalid role id", func(t *testing.T) {
		cfg := cloneStudioShowcaseConfig(base)
		cfg.Chat.UseCustom = true
		cfg.Chat.Items = []StudioChatShowcaseItem{{
			RoleID: "hacker",
			Title:  "Title",
			Prompt: "Prompt",
		}}
		_, err := NormalizeAndValidateStudioShowcaseConfig(cfg)
		require.Error(t, err)
	})

	t.Run("reject too many items", func(t *testing.T) {
		cfg := cloneStudioShowcaseConfig(base)
		cfg.Chat.UseCustom = true
		for i := 0; i < studioShowcaseMaxChatItems+1; i++ {
			cfg.Chat.Items = append(cfg.Chat.Items, StudioChatShowcaseItem{Title: "T", Prompt: "P"})
		}
		_, err := NormalizeAndValidateStudioShowcaseConfig(cfg)
		require.Error(t, err)
	})

	t.Run("fallback to defaults on corrupt stored json", func(t *testing.T) {
		repo := &studioShowcaseRepoStub{data: map[string]string{
			SettingKeyStudioShowcaseConfig: "{not-json",
		}}
		svc := NewSettingService(repo, &config.Config{})
		cfg, err := svc.GetStudioShowcaseConfig(context.Background())
		require.NoError(t, err)
		require.True(t, cfg.Chat.Enabled)
		require.False(t, cfg.Chat.UseCustom)
	})

	t.Run("reject oversized inline data uri", func(t *testing.T) {
		cfg := cloneStudioShowcaseConfig(base)
		cfg.Image.UseCustomCards = true
		cfg.Image.Cards = []StudioMediaShowcaseCard{{
			Title:    "Huge",
			Prompt:   "Prompt",
			ImageURL: "data:image/webp;base64," + strings.Repeat("A", studioShowcaseMaxDataURILength),
		}}
		_, err := NormalizeAndValidateStudioShowcaseConfig(cfg)
		require.Error(t, err)
	})

	t.Run("db read error is returned and does not cache defaults", func(t *testing.T) {
		repo := &studioShowcaseRepoStub{
			data:    map[string]string{SettingKeyStudioShowcaseConfig: `{"chat":{"enabled":true,"use_custom":true,"items":[{"id":"c1","role_id":"","title":"Keep me","prompt":"Important prompt"}]}}`},
			readErr: errors.New("connection refused"),
		}
		svc := NewSettingService(repo, &config.Config{})
		cfg, err := svc.GetStudioShowcaseConfig(context.Background())
		require.Error(t, err)
		require.Nil(t, cfg)

		// Once DB recovers, real stored data is returned (no poisoned default cache).
		repo.readErr = nil
		recovered, err := svc.GetStudioShowcaseConfig(context.Background())
		require.NoError(t, err)
		require.True(t, recovered.Chat.UseCustom)
		require.Len(t, recovered.Chat.Items, 1)
		require.Equal(t, "Keep me", recovered.Chat.Items[0].Title)
	})
}
