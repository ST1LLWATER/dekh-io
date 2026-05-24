package stream

import (
	"net/http"

	"github.com/ST1LLWATER/dekh-io/internal/config"
	"github.com/ST1LLWATER/dekh-io/internal/status"
	"github.com/ST1LLWATER/dekh-io/internal/storage"
	"github.com/gin-gonic/gin"
)

type Server struct {
	router *gin.Engine
	addr   string
}

func NewServer(cfg config.Config, store storage.Adapter, statusStore *status.Store) *Server {
	handler := NewHandler(store, statusStore)

	router := gin.Default()
	router.Use(corsMiddleware())

	router.GET("/:id/master.m3u8", handler.MasterPlaylist)
	router.GET("/:id/:quality/index.m3u8", handler.QualityPlaylist)
	router.GET("/:id/:quality/:segment", handler.Segment)

	return &Server{
		router: router,
		addr:   ":" + cfg.StreamPort,
	}
}

func (s *Server) Run() error {
	return s.router.Run(s.addr)
}

// corsMiddleware adds Access-Control-Allow-Origin: * to every response.
// HLS players in browsers need this to fetch segments cross-origin.
func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		if c.Request.Method == "OPTIONS" {
			c.Header("Access-Control-Allow-Methods", "GET, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Origin, Content-Type")
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
