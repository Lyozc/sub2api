package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	studioShowcaseCacheTTL          = 60 * time.Second
	studioShowcaseMaxChatItems      = 24
	studioShowcaseMaxQuickChips     = 12
	studioShowcaseMaxMediaCards     = 12
	studioShowcaseMaxTitleRunes     = 80
	studioShowcaseMaxLabelRunes     = 40
	studioShowcaseMaxTagRunes       = 32
	studioShowcaseMaxSubtitleRunes  = 200
	studioShowcaseMaxPromptRunes    = 4000
	studioShowcaseMaxURLLength      = 2048
	studioShowcaseMaxDataURILength  = 450 * 1024 // ~320KB raw image base64
	studioShowcaseMaxPayloadBytes   = 4 * 1024 * 1024
)

// StudioChatShowcaseItem 对话首页角色技能示例卡片
type StudioChatShowcaseItem struct {
	ID       string `json:"id"`
	RoleID   string `json:"role_id"` // "", "storyboard", "photographer", "scriptwriter"
	Title    string `json:"title"`
	Prompt   string `json:"prompt"`
	ImageURL string `json:"image_url,omitempty"`
}

// StudioShowcaseChatConfig 对话页示例展示配置
type StudioShowcaseChatConfig struct {
	Enabled   bool                     `json:"enabled"`
	UseCustom bool                     `json:"use_custom"`
	Items     []StudioChatShowcaseItem `json:"items"`
}

// StudioQuickChipItem 生图/视频页快捷提示词胶囊
type StudioQuickChipItem struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Prompt string `json:"prompt"`
	Icon   string `json:"icon,omitempty"`
}

// StudioMediaShowcaseCard 生图/视频页风格示例卡片
type StudioMediaShowcaseCard struct {
	ID       string `json:"id"`
	Tag      string `json:"tag"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Prompt   string `json:"prompt"`
	ImageURL string `json:"image_url,omitempty"`
	VideoURL string `json:"video_url,omitempty"`
}

// StudioShowcaseMediaConfig 生图/视频页示例展示配置
type StudioShowcaseMediaConfig struct {
	Enabled        bool                      `json:"enabled"`
	UseCustomChips bool                      `json:"use_custom_chips"`
	Chips          []StudioQuickChipItem     `json:"chips"`
	UseCustomCards bool                      `json:"use_custom_cards"`
	Cards          []StudioMediaShowcaseCard `json:"cards"`
}

// StudioShowcaseConfig 创作中心（对话 / 生图 / 视频）示例展示配置
type StudioShowcaseConfig struct {
	Chat  StudioShowcaseChatConfig  `json:"chat"`
	Image StudioShowcaseMediaConfig `json:"image"`
	Video StudioShowcaseMediaConfig `json:"video"`
}

type cachedStudioShowcaseConfig struct {
	cfg       *StudioShowcaseConfig
	expiresAt time.Time
}

var allowedStudioShowcaseRoles = map[string]struct{}{
	"":             {},
	"storyboard":   {},
	"photographer": {},
	"scriptwriter": {},
}

var allowedStudioShowcaseIcons = map[string]struct{}{
	"":             {},
	"sparkles":     {},
	"grid":         {},
	"eye":          {},
	"cube":         {},
	"play":         {},
	"refresh":      {},
	"clock":        {},
	"arrowsUpDown": {},
	"edit":         {},
	"bolt":         {},
}

var allowedStudioDataImagePrefixes = []string{
	"data:image/png;base64,",
	"data:image/jpeg;base64,",
	"data:image/jpg;base64,",
	"data:image/webp;base64,",
	"data:image/gif;base64,",
}

// DefaultStudioShowcaseConfig 返回默认配置（三个模块均开启并使用前端内置示例）
func DefaultStudioShowcaseConfig() *StudioShowcaseConfig {
	return &StudioShowcaseConfig{
		Chat: StudioShowcaseChatConfig{
			Enabled:   true,
			UseCustom: false,
			Items:     []StudioChatShowcaseItem{},
		},
		Image: StudioShowcaseMediaConfig{
			Enabled:        true,
			UseCustomChips: false,
			Chips:          []StudioQuickChipItem{},
			UseCustomCards: false,
			Cards:          []StudioMediaShowcaseCard{},
		},
		Video: StudioShowcaseMediaConfig{
			Enabled:        true,
			UseCustomChips: false,
			Chips:          []StudioQuickChipItem{},
			UseCustomCards: false,
			Cards:          []StudioMediaShowcaseCard{},
		},
	}
}

func cloneStudioShowcaseConfig(src *StudioShowcaseConfig) *StudioShowcaseConfig {
	if src == nil {
		return DefaultStudioShowcaseConfig()
	}
	out := &StudioShowcaseConfig{
		Chat: StudioShowcaseChatConfig{
			Enabled:   src.Chat.Enabled,
			UseCustom: src.Chat.UseCustom,
			Items:     make([]StudioChatShowcaseItem, len(src.Chat.Items)),
		},
		Image: StudioShowcaseMediaConfig{
			Enabled:        src.Image.Enabled,
			UseCustomChips: src.Image.UseCustomChips,
			Chips:          make([]StudioQuickChipItem, len(src.Image.Chips)),
			UseCustomCards: src.Image.UseCustomCards,
			Cards:          make([]StudioMediaShowcaseCard, len(src.Image.Cards)),
		},
		Video: StudioShowcaseMediaConfig{
			Enabled:        src.Video.Enabled,
			UseCustomChips: src.Video.UseCustomChips,
			Chips:          make([]StudioQuickChipItem, len(src.Video.Chips)),
			UseCustomCards: src.Video.UseCustomCards,
			Cards:          make([]StudioMediaShowcaseCard, len(src.Video.Cards)),
		},
	}
	copy(out.Chat.Items, src.Chat.Items)
	copy(out.Image.Chips, src.Image.Chips)
	copy(out.Image.Cards, src.Image.Cards)
	copy(out.Video.Chips, src.Video.Chips)
	copy(out.Video.Cards, src.Video.Cards)
	return out
}

func studioShowcaseBadRequest(msg string) error {
	return infraerrors.BadRequest("STUDIO_SHOWCASE_INVALID", msg)
}

func hasControlChars(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func validateStudioHTTPOrRelativeURL(raw, fieldName string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	if len(v) > studioShowcaseMaxURLLength {
		return "", studioShowcaseBadRequest(fmt.Sprintf("%s exceeds max URL length (%d)", fieldName, studioShowcaseMaxURLLength))
	}
	if hasControlChars(v) {
		return "", studioShowcaseBadRequest(fmt.Sprintf("%s contains invalid characters", fieldName))
	}
	if strings.HasPrefix(v, "/") {
		if strings.HasPrefix(v, "//") || strings.ContainsAny(v, " \t") {
			return "", studioShowcaseBadRequest(fmt.Sprintf("%s must be a valid relative path or http(s) URL", fieldName))
		}
		return v, nil
	}
	parsed, err := url.Parse(v)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return "", studioShowcaseBadRequest(fmt.Sprintf("%s must be an http(s) URL or relative path", fieldName))
	}
	return v, nil
}

func validateStudioImageURL(raw, fieldName string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	lower := strings.ToLower(v)
	if strings.HasPrefix(lower, "data:") {
		if len(v) > studioShowcaseMaxDataURILength {
			return "", studioShowcaseBadRequest(fmt.Sprintf("%s image exceeds max inline size (320KB)", fieldName))
		}
		matchedPrefix := ""
		for _, p := range allowedStudioDataImagePrefixes {
			if strings.HasPrefix(lower, p) {
				matchedPrefix = p
				break
			}
		}
		if matchedPrefix == "" {
			return "", studioShowcaseBadRequest(fmt.Sprintf("%s only supports PNG, JPEG, WebP, or GIF images", fieldName))
		}
		b64Payload := v[len(matchedPrefix):]
		if b64Payload == "" || hasControlChars(b64Payload) {
			return "", studioShowcaseBadRequest(fmt.Sprintf("%s has invalid base64 image data", fieldName))
		}
		if _, err := base64.StdEncoding.DecodeString(b64Payload); err != nil {
			return "", studioShowcaseBadRequest(fmt.Sprintf("%s has invalid base64 image data", fieldName))
		}
		return v, nil
	}
	return validateStudioHTTPOrRelativeURL(v, fieldName)
}

func normalizeUniqueID(raw, prefix string, index int, seen map[string]struct{}) string {
	id := strings.TrimSpace(raw)
	if len(id) > 64 || hasControlChars(id) {
		id = ""
	}
	if id == "" {
		id = fmt.Sprintf("%s-%d", prefix, index+1)
	}
	candidate := id
	for n := 2; ; n++ {
		if _, dup := seen[candidate]; !dup {
			seen[candidate] = struct{}{}
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", id, n)
	}
}

func normalizeMediaShowcaseConfig(in StudioShowcaseMediaConfig, section string, allowVideo bool) (StudioShowcaseMediaConfig, error) {
	out := StudioShowcaseMediaConfig{
		Enabled:        in.Enabled,
		UseCustomChips: in.UseCustomChips,
		Chips:          make([]StudioQuickChipItem, 0, len(in.Chips)),
		UseCustomCards: in.UseCustomCards,
		Cards:          make([]StudioMediaShowcaseCard, 0, len(in.Cards)),
	}
	if len(in.Chips) > studioShowcaseMaxQuickChips {
		return out, studioShowcaseBadRequest(fmt.Sprintf("%s.chips cannot exceed %d items", section, studioShowcaseMaxQuickChips))
	}
	if len(in.Cards) > studioShowcaseMaxMediaCards {
		return out, studioShowcaseBadRequest(fmt.Sprintf("%s.cards cannot exceed %d items", section, studioShowcaseMaxMediaCards))
	}

	seenChips := make(map[string]struct{}, len(in.Chips))
	for i, chip := range in.Chips {
		label := strings.TrimSpace(chip.Label)
		prompt := strings.TrimSpace(chip.Prompt)
		if label == "" || prompt == "" {
			return out, studioShowcaseBadRequest(fmt.Sprintf("%s.chips[%d] requires both label and prompt", section, i))
		}
		if utf8.RuneCountInString(label) > studioShowcaseMaxLabelRunes {
			return out, studioShowcaseBadRequest(fmt.Sprintf("%s.chips[%d].label exceeds %d characters", section, i, studioShowcaseMaxLabelRunes))
		}
		if utf8.RuneCountInString(prompt) > studioShowcaseMaxPromptRunes {
			return out, studioShowcaseBadRequest(fmt.Sprintf("%s.chips[%d].prompt exceeds %d characters", section, i, studioShowcaseMaxPromptRunes))
		}
		icon := strings.TrimSpace(chip.Icon)
		if _, ok := allowedStudioShowcaseIcons[icon]; !ok {
			icon = "sparkles"
		}
		out.Chips = append(out.Chips, StudioQuickChipItem{
			ID:     normalizeUniqueID(chip.ID, section+"-chip", i, seenChips),
			Label:  label,
			Prompt: prompt,
			Icon:   icon,
		})
	}

	seenCards := make(map[string]struct{}, len(in.Cards))
	for i, card := range in.Cards {
		tag := strings.TrimSpace(card.Tag)
		title := strings.TrimSpace(card.Title)
		subtitle := strings.TrimSpace(card.Subtitle)
		prompt := strings.TrimSpace(card.Prompt)
		if title == "" || prompt == "" {
			return out, studioShowcaseBadRequest(fmt.Sprintf("%s.cards[%d] requires both title and prompt", section, i))
		}
		if utf8.RuneCountInString(tag) > studioShowcaseMaxTagRunes {
			return out, studioShowcaseBadRequest(fmt.Sprintf("%s.cards[%d].tag exceeds %d characters", section, i, studioShowcaseMaxTagRunes))
		}
		if utf8.RuneCountInString(title) > studioShowcaseMaxTitleRunes {
			return out, studioShowcaseBadRequest(fmt.Sprintf("%s.cards[%d].title exceeds %d characters", section, i, studioShowcaseMaxTitleRunes))
		}
		if utf8.RuneCountInString(subtitle) > studioShowcaseMaxSubtitleRunes {
			return out, studioShowcaseBadRequest(fmt.Sprintf("%s.cards[%d].subtitle exceeds %d characters", section, i, studioShowcaseMaxSubtitleRunes))
		}
		if utf8.RuneCountInString(prompt) > studioShowcaseMaxPromptRunes {
			return out, studioShowcaseBadRequest(fmt.Sprintf("%s.cards[%d].prompt exceeds %d characters", section, i, studioShowcaseMaxPromptRunes))
		}
		imgURL, err := validateStudioImageURL(card.ImageURL, fmt.Sprintf("%s.cards[%d].image_url", section, i))
		if err != nil {
			return out, err
		}
		vidURL := ""
		if allowVideo {
			vidURL, err = validateStudioHTTPOrRelativeURL(card.VideoURL, fmt.Sprintf("%s.cards[%d].video_url", section, i))
			if err != nil {
				return out, err
			}
		}
		out.Cards = append(out.Cards, StudioMediaShowcaseCard{
			ID:       normalizeUniqueID(card.ID, section+"-card", i, seenCards),
			Tag:      tag,
			Title:    title,
			Subtitle: subtitle,
			Prompt:   prompt,
			ImageURL: imgURL,
			VideoURL: vidURL,
		})
	}
	return out, nil
}

// NormalizeAndValidateStudioShowcaseConfig 规范化并校验创作中心示例配置
func NormalizeAndValidateStudioShowcaseConfig(in *StudioShowcaseConfig) (*StudioShowcaseConfig, error) {
	if in == nil {
		return nil, studioShowcaseBadRequest("showcase config is required")
	}
	if len(in.Chat.Items) > studioShowcaseMaxChatItems {
		return nil, studioShowcaseBadRequest(fmt.Sprintf("chat.items cannot exceed %d items", studioShowcaseMaxChatItems))
	}

	out := &StudioShowcaseConfig{
		Chat: StudioShowcaseChatConfig{
			Enabled:   in.Chat.Enabled,
			UseCustom: in.Chat.UseCustom,
			Items:     make([]StudioChatShowcaseItem, 0, len(in.Chat.Items)),
		},
	}

	seenChat := make(map[string]struct{}, len(in.Chat.Items))
	for i, item := range in.Chat.Items {
		roleID := strings.TrimSpace(item.RoleID)
		if _, ok := allowedStudioShowcaseRoles[roleID]; !ok {
			return nil, studioShowcaseBadRequest(fmt.Sprintf("chat.items[%d].role_id is invalid", i))
		}
		title := strings.TrimSpace(item.Title)
		prompt := strings.TrimSpace(item.Prompt)
		if title == "" || prompt == "" {
			return nil, studioShowcaseBadRequest(fmt.Sprintf("chat.items[%d] requires both title and prompt", i))
		}
		if utf8.RuneCountInString(title) > studioShowcaseMaxTitleRunes {
			return nil, studioShowcaseBadRequest(fmt.Sprintf("chat.items[%d].title exceeds %d characters", i, studioShowcaseMaxTitleRunes))
		}
		if utf8.RuneCountInString(prompt) > studioShowcaseMaxPromptRunes {
			return nil, studioShowcaseBadRequest(fmt.Sprintf("chat.items[%d].prompt exceeds %d characters", i, studioShowcaseMaxPromptRunes))
		}
		imgURL, err := validateStudioImageURL(item.ImageURL, fmt.Sprintf("chat.items[%d].image_url", i))
		if err != nil {
			return nil, err
		}
		out.Chat.Items = append(out.Chat.Items, StudioChatShowcaseItem{
			ID:       normalizeUniqueID(item.ID, "chat", i, seenChat),
			RoleID:   roleID,
			Title:    title,
			Prompt:   prompt,
			ImageURL: imgURL,
		})
	}

	imageCfg, err := normalizeMediaShowcaseConfig(in.Image, "image", false)
	if err != nil {
		return nil, err
	}
	out.Image = imageCfg

	videoCfg, err := normalizeMediaShowcaseConfig(in.Video, "video", true)
	if err != nil {
		return nil, err
	}
	out.Video = videoCfg

	return out, nil
}

// GetStudioShowcaseConfig 读取创作中心示例展示配置（带 60s 进程内缓存与 singleflight）
func (s *SettingService) GetStudioShowcaseConfig(ctx context.Context) (*StudioShowcaseConfig, error) {
	if s == nil || s.settingRepo == nil {
		return DefaultStudioShowcaseConfig(), nil
	}
	if v := s.studioShowcaseCache.Load(); v != nil {
		if entry, ok := v.(*cachedStudioShowcaseConfig); ok && entry != nil && time.Now().Before(entry.expiresAt) {
			return cloneStudioShowcaseConfig(entry.cfg), nil
		}
	}

	val, err, _ := s.studioShowcaseSF.Do("studio_showcase", func() (any, error) {
		s.studioShowcaseMu.Lock()
		defer s.studioShowcaseMu.Unlock()

		if v := s.studioShowcaseCache.Load(); v != nil {
			if entry, ok := v.(*cachedStudioShowcaseConfig); ok && entry != nil && time.Now().Before(entry.expiresAt) {
				return entry.cfg, nil
			}
		}

		raw, readErr := s.settingRepo.GetValue(ctx, SettingKeyStudioShowcaseConfig)
		if readErr != nil && !errors.Is(readErr, ErrSettingNotFound) {
			return nil, fmt.Errorf("load studio showcase config: %w", readErr)
		}
		cfg := DefaultStudioShowcaseConfig()
		if readErr == nil && strings.TrimSpace(raw) != "" {
			var parsed StudioShowcaseConfig
			if unmarshalErr := json.Unmarshal([]byte(raw), &parsed); unmarshalErr != nil {
				slog.Warn("studio_showcase_config parse failed, falling back to default", "error", unmarshalErr)
			} else if normalized, valErr := NormalizeAndValidateStudioShowcaseConfig(&parsed); valErr != nil {
				slog.Warn("studio_showcase_config invalid in storage, falling back to default", "error", valErr)
			} else {
				cfg = normalized
			}
		}

		s.studioShowcaseCache.Store(&cachedStudioShowcaseConfig{
			cfg:       cfg,
			expiresAt: time.Now().Add(studioShowcaseCacheTTL),
		})
		return cfg, nil
	})
	if err != nil {
		return nil, err
	}
	if cfg, ok := val.(*StudioShowcaseConfig); ok {
		return cloneStudioShowcaseConfig(cfg), nil
	}
	return DefaultStudioShowcaseConfig(), nil
}

// SaveStudioShowcaseConfig 校验并持久化创作中心示例展示配置
func (s *SettingService) SaveStudioShowcaseConfig(ctx context.Context, cfg *StudioShowcaseConfig) (*StudioShowcaseConfig, error) {
	if s == nil || s.settingRepo == nil {
		return nil, fmt.Errorf("setting repository is not initialized")
	}
	normalized, err := NormalizeAndValidateStudioShowcaseConfig(cfg)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return nil, fmt.Errorf("marshal studio showcase config: %w", err)
	}
	if len(data) > studioShowcaseMaxPayloadBytes {
		return nil, studioShowcaseBadRequest("studio showcase config exceeds maximum total size (4MB)")
	}

	s.studioShowcaseMu.Lock()
	defer s.studioShowcaseMu.Unlock()
	if err := s.settingRepo.Set(ctx, SettingKeyStudioShowcaseConfig, string(data)); err != nil {
		return nil, fmt.Errorf("save studio showcase config: %w", err)
	}
	s.studioShowcaseCache.Store(&cachedStudioShowcaseConfig{
		cfg:       normalized,
		expiresAt: time.Now().Add(studioShowcaseCacheTTL),
	})
	return cloneStudioShowcaseConfig(normalized), nil
}
