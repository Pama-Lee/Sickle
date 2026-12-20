package log

import (
	"Sickle/entity"
	"bytes"
	"log"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAccessLogsOmitIdentityAndQuery(t *testing.T) {
	writer, cfg := log.Writer(), ServerConfig
	t.Cleanup(func() { log.SetOutput(writer); ServerConfig = cfg })
	ServerConfig = &entity.Config{}
	ServerConfig.Log.Level = "debug"
	var out bytes.Buffer
	log.SetOutput(&out)
	for _, status := range []int{200, 404, 500} {
		r := gin.New()
		r.Use(GinLogger())
		r.GET("/webhooks/:uuid", func(c *gin.Context) { c.Status(status) })
		out.Reset()
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/webhooks/private-path?key=private-query", nil))
		if !strings.Contains(out.String(), "/webhooks/:uuid") || strings.Contains(out.String(), "private-") {
			t.Fatal("access log should contain only the route pattern")
		}
	}
}
