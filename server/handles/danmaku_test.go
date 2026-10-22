package handles

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestDanmakuRecognizeKeepsAIKeyOnServer(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer test-secret" {
			t.Errorf("unexpected AI request")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"title\":\"Example Season 2\",\"episode\":\"OVA01\"}"}}]}`))
	}))
	defer upstream.Close()
	t.Setenv("OPENLIST_DANMAKU_AI_BASE_URL", upstream.URL)
	t.Setenv("OPENLIST_DANMAKU_AI_API_KEY", "test-secret")
	t.Setenv("OPENLIST_DANMAKU_AI_MODEL", "test-model")
	router := gin.New()
	router.POST("/recognize", DanmakuRecognize)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/recognize", strings.NewReader(`{"fileName":"[Group] Example Season 2 [OVA01].mkv"}`)))
	if recorder.Code != http.StatusOK {
		t.Fatalf("recognize status = %d: %s", recorder.Code, recorder.Body.String())
	}
	var result struct {
		Title   string `json:"title"`
		Episode string `json:"episode"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Title != "Example Season 2" || result.Episode != "OVA1" || strings.Contains(recorder.Body.String(), "test-secret") {
		t.Fatalf("unexpected recognition result: %+v", result)
	}
}

func TestDanmakuCommentUsesConfiguredProxy(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/comment/42" || r.URL.Query().Get("withRelated") != "true" || r.URL.Query().Get("chConvert") != "1" || r.Header.Get("X-Proxy-Token") != "test-proxy-token" {
			t.Errorf("unexpected danmaku request: %s", r.URL)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"comments":[{"p":"1,1,16777215,0","m":"hello"}]}`))
	}))
	defer upstream.Close()
	t.Setenv("OPENLIST_DANMAKU_DDP_PROXY_URL", upstream.URL)
	t.Setenv("OPENLIST_DANMAKU_DDP_PROXY_TOKEN", "test-proxy-token")
	router := gin.New()
	router.GET("/comment/:id", DanmakuComment)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/comment/42", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"comments"`) {
		t.Fatalf("comment response = %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestDanmakuBrowserSettingsOverrideEnvironmentWithoutLeakingServerKey(t *testing.T) {
	t.Setenv("OPENLIST_DANMAKU_AI_BASE_URL", "https://server.example/v1")
	t.Setenv("OPENLIST_DANMAKU_AI_API_KEY", "server-key")
	t.Setenv("OPENLIST_DANMAKU_AI_MODEL", "server-model")
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/test-ai", nil)
	ctx.Request.Header.Set("X-Danmaku-AI-Base-URL", "https://custom.example/v1/")
	config, err := danmakuConfigForRequest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if config.AIBaseURL != "https://custom.example/v1" || config.AIKey != "" || config.AIModel != "server-model" {
		t.Fatalf("unexpected AI config: base=%q, key=%q, model=%q", config.AIBaseURL, config.AIKey, config.AIModel)
	}
	ctx.Request.Header.Del("X-Danmaku-AI-Base-URL")
	config, err = danmakuConfigForRequest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if config.AIBaseURL != "https://server.example/v1" || config.AIKey != "server-key" || config.AIModel != "server-model" {
		t.Fatalf("unexpected server fallback: base=%q, key=%q, model=%q", config.AIBaseURL, config.AIKey, config.AIModel)
	}
}

func TestDanmakuTestAIUsesBrowserEndpoint(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer browser-key" {
			t.Errorf("unexpected AI test request: path=%q auth=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"title\":\"Test Series\",\"episode\":\"1\"}"}}]}`))
	}))
	defer upstream.Close()
	t.Setenv("OPENLIST_DANMAKU_AI_BASE_URL", "https://server.example/v1")
	t.Setenv("OPENLIST_DANMAKU_AI_API_KEY", "server-key")
	t.Setenv("OPENLIST_DANMAKU_AI_MODEL", "server-model")
	router := gin.New()
	router.POST("/test-ai", DanmakuTestAI)
	request := httptest.NewRequest(http.MethodPost, "/test-ai", nil)
	request.Header.Set("X-Danmaku-AI-Base-URL", upstream.URL+"/v1")
	request.Header.Set("X-Danmaku-AI-Key", "browser-key")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"available":true`) {
		t.Fatalf("AI test response = %d: %s", recorder.Code, recorder.Body.String())
	}
}
