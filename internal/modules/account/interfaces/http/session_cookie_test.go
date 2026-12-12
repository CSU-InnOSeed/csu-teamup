package http

import (
	app "csu-teamup/internal/modules/account/application"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBrowserSession(t *testing.T) {
	for _, prefix := range []string{"/api/v1/auth", "/admin/api/v1/auth"} {
		router := gin.New()
		router.POST(prefix+"/refresh", func(c *gin.Context) {
			in, ok := refreshInput(c)
			if !ok {
				return
			}
			if in.Refresh != "old" {
				t.Fatal("missing refresh cookie")
			}
			respondTokens(c, func() (app.Tokens, error) { return app.Tokens{Access: "access", Refresh: "rotated"}, nil })
		})
		router.POST(prefix+"/logout", func(c *gin.Context) { finishSession(c, nil) })
		req := httptest.NewRequest("POST", prefix+"/refresh", nil)
		req.Header.Set("X-Session-Mode", "cookie")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != 401 {
			t.Fatal(w.Code)
		}
		req.Header.Set("Cookie", "teamup_student_refresh=old; teamup_admin_refresh=old")
		w = httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != 200 || strings.Contains(w.Body.String(), "refresh_token") || !strings.Contains(w.Body.String(), "access_token") {
			t.Fatal(w.Body.String())
		}
		cookies := w.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatal("missing cookie")
		}
		cookie := cookies[0]
		if !cookie.HttpOnly || !cookie.Secure || cookie.Path != prefix || cookie.Value != "rotated" || cookie.MaxAge <= 0 {
			t.Fatal(cookie)
		}
		req = httptest.NewRequest("POST", prefix+"/logout", nil)
		req.Header.Set("X-Session-Mode", "cookie")
		w = httptest.NewRecorder()
		router.ServeHTTP(w, req)
		removed := w.Result().Cookies()
		if len(removed) != 1 || removed[0].Name != cookie.Name || removed[0].Path != prefix || removed[0].MaxAge >= 0 {
			t.Fatal("logout did not remove cookie")
		}
	}
}
