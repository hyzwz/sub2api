package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	pkgcopilot "github.com/Wei-Shaw/sub2api/internal/pkg/copilot"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const copilotQuotaPath = "/quota"
const copilotChatCompletionsPath = "/chat/completions"
const copilotModelsPath = "/models"
const copilotResponsesPath = "/responses"

type CopilotGatewayService struct {
	copilotTokenProvider *CopilotTokenProvider
	httpUpstream         HTTPUpstream
	openCodeVersionService OpenCodeVersionService
}

func NewCopilotGatewayService(
	copilotTokenProvider *CopilotTokenProvider,
	httpUpstream HTTPUpstream,
) *CopilotGatewayService {
	return &CopilotGatewayService{
		copilotTokenProvider: copilotTokenProvider,
		httpUpstream:         httpUpstream,
		openCodeVersionService: NewStaticOpenCodeVersionService(),
	}
}

func (s *CopilotGatewayService) applyAuthHeaders(req *http.Request, token string) {
	pkgcopilot.ApplyAuthHeaders(req, token)
	if s == nil || req == nil || s.openCodeVersionService == nil {
		return
	}
	if ua := strings.TrimSpace(s.openCodeVersionService.UserAgent()); ua != "" {
		req.Header.Set("User-Agent", ua)
	}
}

func (s *CopilotGatewayService) FetchQuota(ctx context.Context, account *Account) (*pkgcopilot.QuotaResponse, error) {
	if account == nil {
		return nil, fmt.Errorf("account is required")
	}
	if account.Platform != PlatformCopilot {
		return nil, fmt.Errorf("account %d is not a copilot account", account.ID)
	}
	if s.copilotTokenProvider == nil {
		return nil, fmt.Errorf("copilot token provider is not configured")
	}
	if s.httpUpstream == nil {
		return nil, fmt.Errorf("http upstream is not configured")
	}

	authToken, err := s.copilotTokenProvider.GetAccessToken(ctx, account)
	if err != nil {
		return nil, err
	}

	baseURL := pkgcopilot.ResolveAPIBaseURL(account.GetCredential("base_url"), pkgcopilot.TokenExchangeResponse{})
	quotaURL := strings.TrimSuffix(baseURL, "/") + copilotQuotaPath

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, quotaURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create copilot quota request: %w", err)
	}
	s.applyAuthHeaders(req, authToken)

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	resp, err := s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	if err != nil {
		return nil, fmt.Errorf("request copilot quota: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read copilot quota response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("copilot quota request failed: status %d body %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var quota pkgcopilot.QuotaResponse
	if err := json.Unmarshal(body, &quota); err != nil {
		return nil, fmt.Errorf("decode copilot quota response: %w", err)
	}
	return &quota, nil
}

func (s *CopilotGatewayService) FetchModels(ctx context.Context, account *Account) ([]byte, error) {
	if account == nil {
		return nil, fmt.Errorf("account is required")
	}
	if account.Platform != PlatformCopilot {
		return nil, fmt.Errorf("account %d is not a copilot account", account.ID)
	}
	if s.copilotTokenProvider == nil {
		return nil, fmt.Errorf("copilot token provider is not configured")
	}
	if s.httpUpstream == nil {
		return nil, fmt.Errorf("http upstream is not configured")
	}

	authToken, err := s.copilotTokenProvider.GetAccessToken(ctx, account)
	if err != nil {
		return nil, err
	}

	baseURL := pkgcopilot.ResolveAPIBaseURL(account.GetCredential("base_url"), pkgcopilot.TokenExchangeResponse{})
	modelsURL := strings.TrimSuffix(baseURL, "/") + copilotModelsPath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create copilot models request: %w", err)
	}
	s.applyAuthHeaders(req, authToken)

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	resp, err := s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	if err != nil {
		return nil, fmt.Errorf("request copilot models: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read copilot models response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("copilot models request failed: status %d body %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	return body, nil
}

func (s *CopilotGatewayService) ForwardChatCompletions(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	body []byte,
) (*ForwardResult, error) {
	startTime := time.Now()

	if account == nil {
		writeChatCompletionsError(c, http.StatusBadGateway, "upstream_error", "No available Copilot account")
		return nil, fmt.Errorf("account is required")
	}
	if account.Platform != PlatformCopilot {
		writeChatCompletionsError(c, http.StatusBadGateway, "upstream_error", "Selected account is not a Copilot account")
		return nil, fmt.Errorf("account %d is not a copilot account", account.ID)
	}
	if s.copilotTokenProvider == nil {
		writeChatCompletionsError(c, http.StatusInternalServerError, "api_error", "Copilot token provider is not configured")
		return nil, fmt.Errorf("copilot token provider is not configured")
	}
	if s.httpUpstream == nil {
		writeChatCompletionsError(c, http.StatusInternalServerError, "api_error", "HTTP upstream is not configured")
		return nil, fmt.Errorf("http upstream is not configured")
	}

	originalModel := strings.TrimSpace(gjson.GetBytes(body, "model").String())
	if originalModel == "" {
		writeChatCompletionsError(c, http.StatusBadRequest, "invalid_request_error", "model is required")
		return nil, fmt.Errorf("model is required")
	}
	clientStream := gjson.GetBytes(body, "stream").Bool()
	mappedModel := ResolveCopilotForwardModel(account, originalModel)

	rewrittenBody := body
	if mappedModel != "" && mappedModel != originalModel {
		var err error
		rewrittenBody, err = sjson.SetBytes(body, "model", mappedModel)
		if err != nil {
			writeChatCompletionsError(c, http.StatusBadRequest, "invalid_request_error", "Failed to rewrite request body")
			return nil, fmt.Errorf("rewrite model in request body: %w", err)
		}
	}

	authToken, err := s.copilotTokenProvider.GetAccessToken(ctx, account)
	if err != nil {
		writeChatCompletionsError(c, http.StatusBadGateway, "upstream_error", err.Error())
		return nil, err
	}

	baseURL := pkgcopilot.ResolveAPIBaseURL(account.GetCredential("base_url"), pkgcopilot.TokenExchangeResponse{})
	upstreamURL := strings.TrimSuffix(baseURL, "/") + copilotChatCompletionsPath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, upstreamURL, bytes.NewReader(rewrittenBody))
	if err != nil {
		writeChatCompletionsError(c, http.StatusInternalServerError, "api_error", "Failed to create upstream request")
		return nil, fmt.Errorf("create copilot chat request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	s.applyAuthHeaders(req, authToken)
	if accept := strings.TrimSpace(c.GetHeader("Accept")); accept != "" {
		req.Header.Set("Accept", accept)
	} else if clientStream {
		req.Header.Set("Accept", "text/event-stream")
	}
	if acceptEncoding := strings.TrimSpace(c.GetHeader("Accept-Encoding")); acceptEncoding != "" {
		req.Header.Set("Accept-Encoding", acceptEncoding)
	}

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	resp, err := s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	if err != nil {
		writeChatCompletionsError(c, http.StatusBadGateway, "upstream_error", "Upstream request failed")
		return nil, fmt.Errorf("request copilot chat completions: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	c.Status(resp.StatusCode)
	copyCopilotProxyHeaders(c, resp.Header)

	if clientStream {
		if flusher, ok := c.Writer.(http.Flusher); ok {
			buf := make([]byte, 4096)
			for {
				n, readErr := resp.Body.Read(buf)
				if n > 0 {
					if _, err := c.Writer.Write(buf[:n]); err != nil {
						return nil, fmt.Errorf("stream copilot response write: %w", err)
					}
					flusher.Flush()
				}
				if readErr != nil {
					if readErr == io.EOF {
						break
					}
					return nil, fmt.Errorf("stream copilot response read: %w", readErr)
				}
			}
		} else {
			if _, err := io.Copy(c.Writer, resp.Body); err != nil {
				return nil, fmt.Errorf("copy copilot streaming response: %w", err)
			}
		}
	} else {
		if _, err := io.Copy(c.Writer, resp.Body); err != nil {
			return nil, fmt.Errorf("copy copilot response: %w", err)
		}
	}

	return &ForwardResult{
		RequestID:     resp.Header.Get("X-Request-Id"),
		Model:         originalModel,
		UpstreamModel: mappedModel,
		Stream:        clientStream,
		Duration:      time.Since(startTime),
	}, nil
}

func (s *CopilotGatewayService) ForwardMessages(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	body []byte,
) (*ForwardResult, error) {
	startTime := time.Now()

	if account == nil {
		writeAnthropicError(c, http.StatusBadGateway, "api_error", "No available Copilot account")
		return nil, fmt.Errorf("account is required")
	}
	if account.Platform != PlatformCopilot {
		writeAnthropicError(c, http.StatusBadGateway, "api_error", "Selected account is not a Copilot account")
		return nil, fmt.Errorf("account %d is not a copilot account", account.ID)
	}
	if s.copilotTokenProvider == nil {
		writeAnthropicError(c, http.StatusInternalServerError, "api_error", "Copilot token provider is not configured")
		return nil, fmt.Errorf("copilot token provider is not configured")
	}
	if s.httpUpstream == nil {
		writeAnthropicError(c, http.StatusInternalServerError, "api_error", "HTTP upstream is not configured")
		return nil, fmt.Errorf("http upstream is not configured")
	}

	var anthropicReq apicompat.AnthropicRequest
	if err := json.Unmarshal(body, &anthropicReq); err != nil {
		writeAnthropicError(c, http.StatusBadRequest, "invalid_request_error", "Failed to parse request body")
		return nil, fmt.Errorf("parse anthropic request: %w", err)
	}
	if anthropicReq.Model == "" {
		writeAnthropicError(c, http.StatusBadRequest, "invalid_request_error", "model is required")
		return nil, fmt.Errorf("model is required")
	}

	chatReq, err := apicompat.AnthropicToChatCompletions(&anthropicReq)
	if err != nil {
		writeAnthropicError(c, http.StatusBadRequest, "invalid_request_error", "Failed to convert request body")
		return nil, fmt.Errorf("convert anthropic request to chat completions: %w", err)
	}
	originalModel := chatReq.Model
	mappedModel := ResolveCopilotForwardModel(account, originalModel)
	chatReq.Model = mappedModel

	requestBody, err := json.Marshal(chatReq)
	if err != nil {
		writeAnthropicError(c, http.StatusInternalServerError, "api_error", "Failed to encode upstream request")
		return nil, fmt.Errorf("marshal chat completions request: %w", err)
	}

	authToken, err := s.copilotTokenProvider.GetAccessToken(ctx, account)
	if err != nil {
		writeAnthropicError(c, http.StatusBadGateway, "api_error", err.Error())
		return nil, err
	}

	baseURL := pkgcopilot.ResolveAPIBaseURL(account.GetCredential("base_url"), pkgcopilot.TokenExchangeResponse{})
	upstreamURL := strings.TrimSuffix(baseURL, "/") + copilotChatCompletionsPath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, upstreamURL, bytes.NewReader(requestBody))
	if err != nil {
		writeAnthropicError(c, http.StatusInternalServerError, "api_error", "Failed to create upstream request")
		return nil, fmt.Errorf("create copilot messages request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	s.applyAuthHeaders(req, authToken)
	if anthropicReq.Stream {
		req.Header.Set("Accept", "text/event-stream")
	} else {
		req.Header.Set("Accept", "application/json")
	}

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	resp, err := s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	if err != nil {
		writeAnthropicError(c, http.StatusBadGateway, "api_error", "Upstream request failed")
		return nil, fmt.Errorf("request copilot messages: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if anthropicReq.Stream {
		return s.handleMessagesStream(c, resp, anthropicReq.Model, mappedModel, startTime)
	}

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		writeAnthropicError(c, http.StatusBadGateway, "api_error", "Failed to read upstream response")
		return nil, fmt.Errorf("read copilot messages response: %w", err)
	}
	if resp.StatusCode >= 400 {
		upstreamMsg := strings.TrimSpace(extractUpstreamErrorMessage(responseBody))
		if upstreamMsg == "" {
			upstreamMsg = strings.TrimSpace(string(responseBody))
		}
		if upstreamMsg == "" {
			upstreamMsg = "Upstream request failed"
		}
		writeAnthropicError(c, resp.StatusCode, "api_error", upstreamMsg)
		return nil, fmt.Errorf("copilot messages upstream error: status %d", resp.StatusCode)
	}

	var chatResp apicompat.ChatCompletionsResponse
	if err := json.Unmarshal(responseBody, &chatResp); err != nil {
		writeAnthropicError(c, http.StatusBadGateway, "api_error", "Failed to decode upstream response")
		return nil, fmt.Errorf("decode chat completions response: %w", err)
	}

	anthropicResp := apicompat.ChatCompletionsToAnthropic(&chatResp, anthropicReq.Model)
	copyCopilotProxyHeaders(c, resp.Header)
	c.JSON(http.StatusOK, anthropicResp)

	return &ForwardResult{
		RequestID:     resp.Header.Get("X-Request-Id"),
		Model:         anthropicReq.Model,
		UpstreamModel: mappedModel,
		Stream:        false,
		Duration:      time.Since(startTime),
	}, nil
}

func (s *CopilotGatewayService) ForwardResponses(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	body []byte,
) (*ForwardResult, error) {
	startTime := time.Now()

	if account == nil {
		writeChatCompletionsError(c, http.StatusBadGateway, "upstream_error", "No available Copilot account")
		return nil, fmt.Errorf("account is required")
	}
	if account.Platform != PlatformCopilot {
		writeChatCompletionsError(c, http.StatusBadGateway, "upstream_error", "Selected account is not a Copilot account")
		return nil, fmt.Errorf("account %d is not a copilot account", account.ID)
	}
	if s.copilotTokenProvider == nil {
		writeChatCompletionsError(c, http.StatusInternalServerError, "api_error", "Copilot token provider is not configured")
		return nil, fmt.Errorf("copilot token provider is not configured")
	}
	if s.httpUpstream == nil {
		writeChatCompletionsError(c, http.StatusInternalServerError, "api_error", "HTTP upstream is not configured")
		return nil, fmt.Errorf("http upstream is not configured")
	}

	originalModel := strings.TrimSpace(gjson.GetBytes(body, "model").String())
	if originalModel == "" {
		writeChatCompletionsError(c, http.StatusBadRequest, "invalid_request_error", "model is required")
		return nil, fmt.Errorf("model is required")
	}
	mappedModel := ResolveCopilotForwardModel(account, originalModel)
	rewrittenBody := body
	if mappedModel != "" && mappedModel != originalModel {
		updatedBody, err := sjson.SetBytes(body, "model", mappedModel)
		if err != nil {
			writeChatCompletionsError(c, http.StatusBadRequest, "invalid_request_error", "Failed to rewrite request body")
			return nil, fmt.Errorf("rewrite model in responses request body: %w", err)
		}
		rewrittenBody = updatedBody
	}

	authToken, err := s.copilotTokenProvider.GetAccessToken(ctx, account)
	if err != nil {
		writeChatCompletionsError(c, http.StatusBadGateway, "upstream_error", err.Error())
		return nil, err
	}

	baseURL := pkgcopilot.ResolveAPIBaseURL(account.GetCredential("base_url"), pkgcopilot.TokenExchangeResponse{})
	upstreamURL := strings.TrimSuffix(baseURL, "/") + copilotResponsesPath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, upstreamURL, bytes.NewReader(rewrittenBody))
	if err != nil {
		writeChatCompletionsError(c, http.StatusInternalServerError, "api_error", "Failed to create upstream request")
		return nil, fmt.Errorf("create copilot responses request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	s.applyAuthHeaders(req, authToken)
	if accept := strings.TrimSpace(c.GetHeader("Accept")); accept != "" {
		req.Header.Set("Accept", accept)
	}

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	resp, err := s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	if err != nil {
		writeChatCompletionsError(c, http.StatusBadGateway, "upstream_error", "Upstream request failed")
		return nil, fmt.Errorf("request copilot responses: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	c.Status(resp.StatusCode)
	copyCopilotProxyHeaders(c, resp.Header)
	if _, err := io.Copy(c.Writer, resp.Body); err != nil {
		return nil, fmt.Errorf("copy copilot responses body: %w", err)
	}

	return &ForwardResult{
		RequestID: resp.Header.Get("X-Request-Id"),
		Model:     originalModel,
		UpstreamModel: mappedModel,
		Stream:    gjson.GetBytes(body, "stream").Bool(),
		Duration:  time.Since(startTime),
	}, nil
}

func (s *CopilotGatewayService) handleMessagesStream(
	c *gin.Context,
	resp *http.Response,
	originalModel string,
	mappedModel string,
	startTime time.Time,
) (*ForwardResult, error) {
	if resp.StatusCode >= 400 {
		responseBody, _ := io.ReadAll(resp.Body)
		upstreamMsg := strings.TrimSpace(extractUpstreamErrorMessage(responseBody))
		if upstreamMsg == "" {
			upstreamMsg = strings.TrimSpace(string(responseBody))
		}
		if upstreamMsg == "" {
			upstreamMsg = "Upstream request failed"
		}
		writeAnthropicError(c, resp.StatusCode, "api_error", upstreamMsg)
		return nil, fmt.Errorf("copilot messages upstream error: status %d", resp.StatusCode)
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	copyCopilotProxyHeaders(c, resp.Header)

	state := apicompat.NewChatCompletionsToAnthropicState()
	state.Model = originalModel

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), defaultMaxLineSize)
	firstTokenMs := (*int)(nil)

	writeEvents := func(events []apicompat.AnthropicStreamEvent) error {
		for _, evt := range events {
			sse, err := apicompat.ResponsesAnthropicEventToSSE(evt)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprint(c.Writer, sse); err != nil {
				return err
			}
		}
		if len(events) > 0 {
			c.Writer.Flush()
		}
		return nil
	}

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		payload := line[6:]
		if payload == "[DONE]" {
			break
		}
		if firstTokenMs == nil {
			ms := int(time.Since(startTime).Milliseconds())
			firstTokenMs = &ms
		}

		var chunk apicompat.ChatCompletionsChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return nil, fmt.Errorf("decode chat completions chunk: %w", err)
		}
		if chunk.Model == "" {
			chunk.Model = mappedModel
		}
		events := apicompat.ChatChunkToAnthropicEvents(&chunk, state)
		if err := writeEvents(events); err != nil {
			return nil, fmt.Errorf("write anthropic stream event: %w", err)
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		return nil, fmt.Errorf("scan copilot messages stream: %w", err)
	}
	if err := writeEvents(apicompat.FinalizeChatCompletionsAnthropicStream(state)); err != nil {
		return nil, fmt.Errorf("finalize anthropic stream: %w", err)
	}

	return &ForwardResult{
		RequestID: resp.Header.Get("X-Request-Id"),
		Usage: ClaudeUsage{
			InputTokens:          state.InputTokens,
			OutputTokens:         state.OutputTokens,
			CacheReadInputTokens: state.CacheReadInputTokens,
		},
		Model:         originalModel,
		UpstreamModel: mappedModel,
		Stream:        true,
		Duration:      time.Since(startTime),
		FirstTokenMs:  firstTokenMs,
	}, nil
}

func copyCopilotProxyHeaders(c *gin.Context, headers http.Header) {
	if c == nil {
		return
	}
	for key, values := range headers {
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "content-type", "transfer-encoding", "cache-control", "x-request-id":
			for _, v := range values {
				c.Writer.Header().Add(key, v)
			}
		}
	}
}
