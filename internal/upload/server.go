package upload

import (
	"net/http"

	"github.com/ST1LLWATER/dekh-io/internal/config"
	"github.com/ST1LLWATER/dekh-io/internal/mq"
	"github.com/ST1LLWATER/dekh-io/internal/status"
	"github.com/ST1LLWATER/dekh-io/internal/storage"
	"github.com/gin-gonic/gin"
)

type Server struct {
	router *gin.Engine
	addr   string
}

func NewServer(cfg config.Config, store storage.Adapter, mqClient *mq.Client, statusStore *status.Store) *Server {
	service := NewService(store, mqClient, statusStore)
	handler := NewHandler(service)

	router := gin.Default()
	router.MaxMultipartMemory = 32 << 20 // 32 MiB

	router.Use(maxUploadSizeMiddleware(cfg.MaxUploadSize))

	router.POST("/upload", handler.Upload)
	router.GET("/status/:id", handler.Status)

	return &Server{
		router: router,
		addr:   ":" + cfg.UploadPort,
	}
}

func (s *Server) Run() error {
	return s.router.Run(s.addr)
}

func maxUploadSizeMiddleware(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > maxBytes {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "file too large"})
			c.Abort()
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		c.Next()
	}
}
