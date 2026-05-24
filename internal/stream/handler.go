package stream

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/ST1LLWATER/dekh-io/internal/status"
	"github.com/ST1LLWATER/dekh-io/internal/storage"
	"github.com/gin-gonic/gin"
)

// Handler serves HLS playlists and video segments.
type Handler struct {
	store       storage.Adapter
	statusStore *status.Store
}

func NewHandler(store storage.Adapter, statusStore *status.Store) *Handler {
	return &Handler{store: store, statusStore: statusStore}
}

// MasterPlaylist serves GET /:id/master.m3u8
func (h *Handler) MasterPlaylist(c *gin.Context) {
	id := c.Param("id")

	st, err := h.statusStore.GetStatus(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, status.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "video not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get status"})
		return
	}

	switch st {
	case "processing":
		c.Status(http.StatusAccepted)
	case "failed":
		c.JSON(http.StatusInternalServerError, gin.H{"error": "transcode failed"})
	case "ready":
		serveFile(c, h.store.Resolve(id, "master.m3u8"), "application/vnd.apple.mpegurl")
	default:
		c.JSON(http.StatusNotFound, gin.H{"error": "video not found"})
	}
}

// QualityPlaylist serves GET /:id/:quality/index.m3u8
func (h *Handler) QualityPlaylist(c *gin.Context) {
	id := c.Param("id")
	quality := c.Param("quality")

	if !isReady(c, h.statusStore, id) {
		c.Status(http.StatusNotFound)
		return
	}

	serveFile(c, h.store.Resolve(id, quality, "index.m3u8"), "application/vnd.apple.mpegurl")
}

// Segment serves GET /:id/:quality/:segment
func (h *Handler) Segment(c *gin.Context) {
	id := c.Param("id")
	quality := c.Param("quality")
	segment := c.Param("segment")

	if !strings.HasSuffix(segment, ".ts") {
		c.Status(http.StatusNotFound)
		return
	}

	if !isReady(c, h.statusStore, id) {
		c.Status(http.StatusNotFound)
		return
	}

	serveFile(c, h.store.Resolve(id, quality, segment), "video/MP2T")
}

// isReady checks Redis and returns true only if status == "ready".
func isReady(c *gin.Context, store *status.Store, id string) bool {
	st, err := store.GetStatus(c.Request.Context(), id)
	return err == nil && st == "ready"
}

// serveFile sets Content-Type and serves a file. Returns 404 if missing.
func serveFile(c *gin.Context, path, contentType string) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Content-Type", contentType)
	c.File(path)
}
