package handles

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const danmakuBodyLimit = 16 << 20

var danmakuHTTPClient = &http.Client{Timeout: 25 * time.Second}

type danmakuConfig struct {
	AIBaseURL  string
	AIKey      string
	AIModel    string
	ProxyURL   string
	ProxyToken string
}

func readDanmakuEnv() map[string]string {
	values := make(map[string]string)
	paths := []string{".env"}
	if exe, err := os.Executable(); err == nil {
		paths = append(paths, filepath.Join(filepath.Dir(exe), ".env"))
	}
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			line = strings.TrimPrefix(line, "export ")
			key, value, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			key = strings.TrimSpace(key)
			value = strings.TrimSpace(value)
			if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
				value = value[1 : len(value)-1]
			}
			if _, exists := values[key]; !exists {
				values[key] = value
			}
		}
		_ = file.Close()
	}
	return values
}

func getDanmakuConfig() danmakuConfig {
	fileValues := readDanmakuEnv()
	get := func(envKey string) string {
		if value, ok := os.LookupEnv(envKey); ok {
			return strings.TrimSpace(value)
		}
		return strings.TrimSpace(fileValues[envKey])
	}
	return danmakuConfig{
		AIBaseURL:  strings.TrimRight(get("OPENLIST_DANMAKU_AI_BASE_URL"), "/"),
		AIKey:      get("OPENLIST_DANMAKU_AI_API_KEY"),
		AIModel:    get("OPENLIST_DANMAKU_AI_MODEL"),
		ProxyURL:   strings.TrimRight(get("OPENLIST_DANMAKU_DDP_PROXY_URL"), "/"),
		ProxyToken: get("OPENLIST_DANMAKU_DDP_PROXY_TOKEN"),
	}
}

func danmakuConfigForRequest(c *gin.Context) (danmakuConfig, error) {
	config := getDanmakuConfig()
	if base := strings.TrimSpace(c.GetHeader("X-Danmaku-AI-Base-URL")); base != "" {
		config.AIBaseURL = strings.TrimRight(base, "/")
		config.AIKey = strings.TrimSpace(c.GetHeader("X-Danmaku-AI-Key"))
	}
	if model := strings.TrimSpace(c.GetHeader("X-Danmaku-AI-Model")); model != "" {
		config.AIModel = model
	}
	if base := strings.TrimSpace(c.GetHeader("X-Danmaku-Proxy-URL")); base != "" {
		config.ProxyURL = strings.TrimRight(base, "/")
		config.ProxyToken = strings.TrimSpace(c.GetHeader("X-Danmaku-Proxy-Token"))
	}
	for _, endpoint := range []string{config.AIBaseURL, config.ProxyURL} {
		if endpoint == "" {
			continue
		}
		parsed, err := url.Parse(endpoint)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return danmakuConfig{}, errors.New("无效的弹幕服务地址")
		}
	}
	return config, nil
}

func danmakuRequest(ctx context.Context, method, endpoint, token string, payload any) ([]byte, error) {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("X-Proxy-Token", token)
	}
	response, err := danmakuHTTPClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, danmakuBodyLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > danmakuBodyLimit {
		return nil, errors.New("弹幕服务响应过大")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("上游服务 HTTP %d", response.StatusCode)
	}
	if !json.Valid(data) {
		return nil, errors.New("上游服务返回非 JSON 数据")
	}
	var business struct {
		Success      *bool  `json:"success"`
		ErrorMessage string `json:"errorMessage"`
	}
	if json.Unmarshal(data, &business) == nil && business.Success != nil && !*business.Success {
		if business.ErrorMessage != "" {
			return nil, errors.New(business.ErrorMessage)
		}
		return nil, errors.New("弹幕服务返回失败")
	}
	return data, nil
}

func danmakuError(c *gin.Context, err error) {
	c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
}

func proxyDanmaku(c *gin.Context, method, path string, payload any, query url.Values) {
	config, err := danmakuConfigForRequest(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if config.ProxyURL == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "未配置弹幕代理"})
		return
	}
	endpoint := config.ProxyURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	data, err := danmakuRequest(c.Request.Context(), method, endpoint, config.ProxyToken, payload)
	if err != nil {
		danmakuError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", data)
}

func DanmakuSearch(c *gin.Context) {
	keyword := strings.TrimSpace(c.Query("keyword"))
	if len([]rune(keyword)) < 2 || len([]rune(keyword)) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "关键词长度须为 2–200 字符"})
		return
	}
	proxyDanmaku(c, http.MethodGet, "/api/v2/search/anime", nil, url.Values{"keyword": {keyword}})
}

func danmakuID(c *gin.Context) (string, bool) {
	id := c.Param("id")
	if _, err := strconv.ParseUint(id, 10, 64); err != nil || id == "0" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的 ID"})
		return "", false
	}
	return id, true
}

func DanmakuBangumi(c *gin.Context) {
	id, ok := danmakuID(c)
	if !ok {
		return
	}
	proxyDanmaku(c, http.MethodGet, "/api/v2/bangumi/"+id, nil, nil)
}

func DanmakuComment(c *gin.Context) {
	id, ok := danmakuID(c)
	if !ok {
		return
	}
	proxyDanmaku(c, http.MethodGet, "/api/v2/comment/"+id, nil, url.Values{
		"withRelated": {"true"}, "chConvert": {"1"},
	})
}

func DanmakuMatch(c *gin.Context) {
	var request struct {
		FileName string `json:"fileName"`
		FileSize int64  `json:"fileSize"`
	}
	if c.ShouldBindJSON(&request) != nil || len(request.FileName) > 512 || request.FileSize < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的文件信息"})
		return
	}
	proxyDanmaku(c, http.MethodPost, "/api/v2/match", gin.H{"fileName": request.FileName, "fileSize": request.FileSize}, nil)
}

const danmakuNamePrompt = `你是动漫视频文件名解析助手。请从文件名提取番剧标题 title 和集号 episode。季度 Season N、S2、第二季属于标题，不是集号。正片用去掉前导零的数字；剧场版用 movie；SP、OVA、OAD、OP、ED 等特殊篇保留前缀及去前导零的数字。没有明确集号时 episode 为空。只输出 JSON：{"title":"...","episode":"..."}。`
const danmakuEpisodePrompt = `你是动漫剧集匹配助手。根据 source 文件名和同一部番剧的 episodes 列表选一集。季度不是集号，SP、OVA、OAD 不可当正片。只输出 JSON：{"id":数字}；不能确定时输出 {"id":"Err"}。`

var danmakuJSONPattern = regexp.MustCompile(`\{[\s\S]*\}`)

func callDanmakuAI(ctx context.Context, config danmakuConfig, systemPrompt, userContent string) (map[string]json.RawMessage, error) {
	if config.AIBaseURL == "" || config.AIKey == "" || config.AIModel == "" {
		return nil, errors.New("未配置弹幕 AI")
	}
	payload := gin.H{"model": config.AIModel, "temperature": 0, "messages": []gin.H{
		{"role": "system", "content": systemPrompt},
		{"role": "user", "content": userContent},
	}}
	// The key stays on the server and is never sent to the danmaku proxy.
	data, err := func() ([]byte, error) {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, config.AIBaseURL+"/chat/completions", bytes.NewReader(encoded))
		if err != nil {
			return nil, err
		}
		request.Header.Set("Authorization", "Bearer "+config.AIKey)
		request.Header.Set("Content-Type", "application/json")
		response, err := danmakuHTTPClient.Do(request)
		if err != nil {
			return nil, err
		}
		defer response.Body.Close()
		body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		if err != nil {
			return nil, err
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return nil, fmt.Errorf("AI 服务 HTTP %d", response.StatusCode)
		}
		return body, nil
	}()
	if err != nil {
		return nil, err
	}
	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(data, &result) != nil || len(result.Choices) == 0 {
		return nil, errors.New("AI 返回格式错误")
	}
	match := danmakuJSONPattern.FindString(result.Choices[0].Message.Content)
	var parsed map[string]json.RawMessage
	if match == "" || json.Unmarshal([]byte(match), &parsed) != nil {
		return nil, errors.New("AI 未返回有效 JSON")
	}
	return parsed, nil
}

func normalizeDanmakuEpisode(episode string) string {
	episode = strings.TrimSpace(episode)
	if strings.EqualFold(episode, "movie") {
		return "movie"
	}
	upper := strings.ToUpper(episode)
	parts := regexp.MustCompile(`^([A-Z]+)[^0-9]*0*([0-9]*)$`).FindStringSubmatch(upper)
	if parts != nil {
		if parts[2] == "" {
			return parts[1]
		}
		num, _ := strconv.Atoi(parts[2])
		return parts[1] + strconv.Itoa(num)
	}
	if num, err := strconv.Atoi(episode); err == nil {
		return strconv.Itoa(num)
	}
	return episode
}

func DanmakuRecognize(c *gin.Context) {
	config, err := danmakuConfigForRequest(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var request struct {
		FileName string `json:"fileName"`
	}
	if c.ShouldBindJSON(&request) != nil || len(request.FileName) < 2 || len(request.FileName) > 512 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的文件名"})
		return
	}
	parsed, err := callDanmakuAI(c.Request.Context(), config, danmakuNamePrompt, request.FileName)
	if err != nil {
		danmakuError(c, err)
		return
	}
	var title, episode string
	if json.Unmarshal(parsed["title"], &title) != nil || len([]rune(strings.TrimSpace(title))) < 2 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "AI 未识别出番剧标题"})
		return
	}
	_ = json.Unmarshal(parsed["episode"], &episode)
	c.JSON(http.StatusOK, gin.H{"title": strings.TrimSpace(title), "episode": normalizeDanmakuEpisode(episode)})
}

func DanmakuTestAI(c *gin.Context) {
	config, err := danmakuConfigForRequest(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	_, err = callDanmakuAI(c.Request.Context(), config, danmakuNamePrompt, "Test Series - 01.mkv")
	if err != nil {
		danmakuError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"available": true})
}

func DanmakuChooseEpisode(c *gin.Context) {
	config, err := danmakuConfigForRequest(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var request struct {
		FileName string `json:"fileName"`
		Episodes []struct {
			EpisodeID     int64           `json:"episodeId"`
			EpisodeNumber json.RawMessage `json:"episodeNumber"`
			EpisodeTitle  string          `json:"episodeTitle"`
		} `json:"episodes"`
	}
	if c.ShouldBindJSON(&request) != nil || len(request.FileName) > 512 || len(request.Episodes) == 0 || len(request.Episodes) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的剧集列表"})
		return
	}
	content, _ := json.Marshal(gin.H{"source": request.FileName, "episodes": request.Episodes})
	parsed, err := callDanmakuAI(c.Request.Context(), config, danmakuEpisodePrompt, string(content))
	if err != nil {
		danmakuError(c, err)
		return
	}
	var id int64
	if json.Unmarshal(parsed["id"], &id) != nil {
		var stringID string
		_ = json.Unmarshal(parsed["id"], &stringID)
		id, _ = strconv.ParseInt(stringID, 10, 64)
	}
	for _, episode := range request.Episodes {
		if id > 0 && episode.EpisodeID == id {
			c.JSON(http.StatusOK, gin.H{"episodeId": id})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"episodeId": nil})
}
