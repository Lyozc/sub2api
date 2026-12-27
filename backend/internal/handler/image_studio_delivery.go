package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// A short, bounded, per-process bridge for browser/proxy disconnects. Store
// only the image outputs, never prompts, request bodies or upstream headers.
// A miss is inconclusive and must never trigger another generation.
const (
	imageDeliveryTTL   = 15 * time.Minute
	imageDeliveryMax   = 128 << 20
	imageDeliveryCount = 2048
)

type imageDeliveryKey struct {
	user int64
	id   uuid.UUID
}
type imageDelivery struct {
	finished time.Time
	data     []byte
}
type ImageStudioDeliveries struct {
	mu      sync.Mutex
	entries map[imageDeliveryKey]*imageDelivery
	bytes   int
}

func (d *ImageStudioDeliveries) reserve(key imageDeliveryKey) (*imageDelivery, int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.entries == nil {
		d.entries = make(map[imageDeliveryKey]*imageDelivery)
	}
	if d.entries[key] != nil {
		return nil, 409
	}
	if len(d.entries) >= imageDeliveryCount {
		return nil, 503
	}
	entry := new(imageDelivery)
	d.entries[key] = entry
	return entry, 0
}

func (d *ImageStudioDeliveries) finish(key imageDeliveryKey, entry *imageDelivery, body []byte) {
	// Keep the render response shape without revised prompts, provider metadata
	// or raw error pages. The regular response is untouched.
	type item struct {
		Base64 string `json:"b64_json,omitempty"`
		URL    string `json:"url,omitempty"`
	}
	var payload struct {
		Data []item `json:"data,omitempty"`
		ID   string `json:"id,omitempty"`
	}
	var data []byte
	if len(body) > 0 && len(body) <= studioAssetBufferLimit && json.Unmarshal(body, &payload) == nil {
		if len(payload.Data) > 0 && (payload.Data[0].Base64 != "" || payload.Data[0].URL != "") {
			payload.ID = ""
		} else if len(payload.ID) > 180 || !strings.HasPrefix(payload.ID, klingImageTaskPrefix) && !strings.HasPrefix(payload.ID, dreaminaTaskPrefix) {
			payload.ID = ""
		}
		if len(payload.Data) > 0 || payload.ID != "" {
			data, _ = json.Marshal(payload)
		}
		if len(data) > studioAssetBufferLimit {
			data = nil
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.entries[key] != entry || !entry.finished.IsZero() {
		return
	}
	for d.bytes+len(data) > imageDeliveryMax {
		var oldest *imageDelivery
		for _, e := range d.entries {
			if e.data != nil && (oldest == nil || e.finished.Before(oldest.finished)) {
				oldest = e
			}
		}
		if oldest == nil {
			break
		}
		d.bytes -= len(oldest.data)
		oldest.data = nil
	}
	entry.data, entry.finished = data, time.Now()
	d.bytes += len(data)
	time.AfterFunc(imageDeliveryTTL, func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.entries[key] == entry {
			d.bytes -= len(entry.data)
			delete(d.entries, key)
		}
	})
}

func imageDeliveryOwner(c *gin.Context, raw string) (imageDeliveryKey, bool) {
	user, ok := middleware.GetAuthSubjectFromContext(c)
	id, err := uuid.Parse(raw)
	if !ok || user.UserID <= 0 || err != nil || id == uuid.Nil {
		c.AbortWithStatusJSON(400, gin.H{"message": "Invalid image submission identifier"})
		return imageDeliveryKey{}, false
	}
	return imageDeliveryKey{user.UserID, id}, true
}

func (d *ImageStudioDeliveries) Capture(c *gin.Context) {
	buf := InstallStudioAssetBuffer(c)
	defer FinalizeStudioAssetInline(c, buf)
	if raw := c.GetHeader("X-Image-Submission-ID"); raw != "" {
		key, ok := imageDeliveryOwner(c, raw)
		if !ok {
			return
		}
		entry, status := d.reserve(key)
		if status != 0 {
			c.AbortWithStatusJSON(status, gin.H{"message": "Image submission unavailable. Check the original request."})
			return
		}
		buf.capture = func(body []byte) { d.finish(key, entry, body) }
		c.Header("X-Image-Submission-ID", key.id.String())
		c.Header("Cache-Control", "private, no-store")
	}
	c.Next()
}

// Keep only admitted jobs alive. Rate limits, authorization, ownership and
// billing still run through the normal middleware. Never start detached work
// when a client has already abandoned its request.
func (d *ImageStudioDeliveries) Run(c *gin.Context, target gin.HandlerFunc) {
	if c.GetHeader("X-Image-Submission-ID") == "" {
		target(c)
		return
	}
	if c.Request.Context().Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}
	original := c.Request
	ctx, cancel := context.WithTimeout(context.WithoutCancel(original.Context()), 15*time.Minute)
	defer cancel()
	c.Request = original.WithContext(ctx)
	defer func() { c.Request = original }()
	target(c)
}

func (d *ImageStudioDeliveries) Lookup(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	key, ok := imageDeliveryOwner(c, c.Param("submission_id"))
	if !ok {
		return
	}
	d.mu.Lock()
	var data []byte
	entry := d.entries[key]
	pending := entry != nil && entry.finished.IsZero()
	if entry != nil && time.Since(entry.finished) < imageDeliveryTTL {
		data = entry.data
	}
	d.mu.Unlock()
	switch {
	case pending:
		c.Header("Retry-After", "5")
		c.JSON(http.StatusAccepted, gin.H{"status": "processing"})
	case len(data) == 0:
		c.JSON(http.StatusNotFound, gin.H{"message": "No recoverable image result"})
	default:
		c.Data(http.StatusOK, "application/json", data)
	}
}
