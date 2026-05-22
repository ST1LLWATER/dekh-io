package upload

import (
	"errors"
	"net/http"

	"github.com/ST1LLWATER/dekh-io/internal/status"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Upload(c *gin.Context) {
	file, header, err := c.Request.FormFile("video")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing or invalid video field"})
		return
	}
	defer file.Close()

	result, err := h.service.UploadVideo(c.Request.Context(), file, header)
	if err != nil {
		if errors.Is(err, ErrInvalidFileType) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":     result.ID,
		"status": result.Status,
	})
}

func (h *Handler) Status(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing video id"})
		return
	}

	st, err := h.service.GetStatus(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, status.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "video not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get status"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":     id,
		"status": st,
	})
}
