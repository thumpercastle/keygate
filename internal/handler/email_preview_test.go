package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/tabloy/keygate/internal/service"
)

func TestPreviewEmailTemplate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &AdminHandler{Email: service.NewEmailService("", "", "", "", "", slog.Default(), nil)}
	call := func(body string) (int, map[string]any) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/admin/email-templates/preview", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		h.PreviewEmailTemplate(c)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	// A body's own {{define "subject"}} still sets the subject; a secret
	// such as the code never reaches a subject line.
	code, out := call(`{"key":"login_code","template":"{{define \"subject\"}}Your code {{.Code}}{{end}}<p>{{.Code}}</p>"}`)
	data, _ := out["data"].(map[string]any)
	if code != http.StatusOK || data["subject"] != "Your code" || !strings.Contains(data["html"].(string), "<p>482913</p>") {
		t.Fatalf("preview = %d %v", code, out)
	}
	// A draft subject from the editor's subject field wins, and is
	// checked as a saved one is: a secret variable is refused.
	code, out = call(`{"key":"login_code","template":"<p>{{.Code}}</p>","subject":"Draft for {{.SiteName}}site"}`)
	data, _ = out["data"].(map[string]any)
	if code != http.StatusOK || data["subject"] != "Draft for site" {
		t.Fatalf("preview with a draft subject = %d %v", code, out)
	}
	if code, _ := call(`{"key":"login_code","subject":"Code {{.Code}}"}`); code != http.StatusBadRequest {
		t.Errorf("subject with a secret: %d, want 400", code)
	}
	if code, _ := call(`{"key":"nope"}`); code != http.StatusBadRequest {
		t.Errorf("unknown email: %d, want 400", code)
	}
	if code, _ := call(`{"key":"login_code","template":"{{.Missing}}"}`); code != http.StatusBadRequest {
		t.Errorf("broken template: %d, want 400", code)
	}
}

// Send test goes to the signed-in admin unless an address is given, and
// says plainly when email is not set up rather than pretending to send.
func TestSendTestEmailTemplate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &AdminHandler{Email: service.NewEmailService("", "", "", "", "", slog.Default(), nil)}
	call := func(body, sessionEmail string) (int, string) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/admin/email-templates/send-test", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		if sessionEmail != "" {
			c.Set("email", sessionEmail)
		}
		h.SendTestEmailTemplate(c)
		var out struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out.Error.Code
	}
	if code, _ := call(`{}`, "admin@example.com"); code != http.StatusBadRequest {
		t.Errorf("no key: %d, want 400", code)
	}
	if code, _ := call(`{"key":"login_code"}`, ""); code != http.StatusBadRequest {
		t.Errorf("no recipient and no session email: %d, want 400", code)
	}
	if code, _ := call(`{"key":"login_code","to":"not-an-email"}`, "admin@example.com"); code != http.StatusBadRequest {
		t.Errorf("bad address: %d, want 400", code)
	}
	if code, ec := call(`{"key":"login_code"}`, "admin@example.com"); code != http.StatusServiceUnavailable || ec != "EMAIL_NOT_CONFIGURED" {
		t.Errorf("email not set up: %d %s, want 503 EMAIL_NOT_CONFIGURED", code, ec)
	}
}
