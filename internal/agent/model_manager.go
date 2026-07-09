package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	deepseekBaseURL = "https://api.deepseek.com/v1"
	defaultModel    = "deepseek-chat"
	httpTimeout     = 60 * time.Second
)

// ModelManager DeepSeek API 调用封装
type ModelManager struct {
	apiKey string
	client *http.Client
}

// NewModelManager 创建模型管理器
func NewModelManager(apiKey string) *ModelManager {
	return &ModelManager{
		apiKey: apiKey,
		client: &http.Client{Timeout: httpTimeout},
	}
}

// Chat 发送聊天补全请求，返回 assistant 消息
func (m *ModelManager) Chat(messages []Message, tools []Tool) (*Message, error) {
	// 构建请求体（直接使用 map，不依赖外部结构体）
	reqBody := map[string]interface{}{
		"model":    defaultModel,
		"messages": messages,
	}

	// 如果有 tools，也加上
	if len(tools) > 0 {
		toolDefs := make([]map[string]interface{}, len(tools))
		for i, t := range tools {
			toolDefs[i] = map[string]interface{}{
				"type": "function",
				"function": map[string]interface{}{
					"name":        t.Name(),
					"description": t.Description(),
					"parameters":  t.Parameters(),
				},
			}
		}
		reqBody["tools"] = toolDefs
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("序列化请求失败: %w", err)
	}

	// 创建 HTTP 请求
	req, err := http.NewRequest("POST", deepseekBaseURL+"/chat/completions", bytes.NewReader(jsonData))
	if err != nil {
		return nil, fmt.Errorf("创建HTTP请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Authorization", "Bearer "+m.apiKey)

	// 发送请求
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("HTTP请求失败: %w", err)
	}
	defer resp.Body.Close()

	// 读取响应
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}

	// 检查状态码（错误消息中屏蔽 key 明文）
	if resp.StatusCode != http.StatusOK {
		errMsg := strings.ReplaceAll(string(respBody), m.apiKey, "sk-****")
		return nil, fmt.Errorf("API返回错误 %d: %s", resp.StatusCode, errMsg)
	}

	// 解析响应（内联结构体，包含 tool_calls）
	var result struct {
		Choices []struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
				ToolCalls []struct {
					ID   string `json:"id"`
					Type string `json:"type"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("解析响应失败: %w", err)
	}

	if len(result.Choices) == 0 {
		return nil, fmt.Errorf("API返回空响应")
	}

	msg := result.Choices[0].Message

	// 转换 tool_calls 为 ToolCallItem
	var toolCalls []ToolCallItem
	for _, tc := range msg.ToolCalls {
		toolCalls = append(toolCalls, ToolCallItem{
			ID:   tc.ID,
			Type: tc.Type,
			Function: ToolCallFunction{
				Name:      tc.Function.Name,
				Arguments: tc.Function.Arguments,
			},
		})
	}

	return &Message{
		Role:      msg.Role,
		Content:   msg.Content,
		ToolCalls: toolCalls,
	}, nil
}
