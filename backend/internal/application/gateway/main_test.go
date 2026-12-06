package gateway

import (
	"os"
	"testing"

	"github.com/gin-gonic/gin"
)

// Gin mode is process-wide. Set it before parallel tests start.
func TestMain(m *testing.M) { gin.SetMode(gin.TestMode); os.Exit(m.Run()) }
