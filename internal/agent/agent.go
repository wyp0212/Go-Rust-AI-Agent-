package agent

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
)

const maxReActLoops = 5

// TokenCounter 是外部注入的 Token 计数函数（由 main.go 提供 CGO 实现）。
// 避免 agent 包直接依赖 CGO。
var TokenCounter func(string) int

// Agent ReAct Agent 核心结构
type Agent struct {
	model       *ModelManager
	tools       *ToolRegistry
	messages    []Message
	totalTokens int // 累计 Token 消耗
}

// NewAgent 创建 Agent 实例
func NewAgent(apiKey string) *Agent {
	a := &Agent{
		model: NewModelManager(apiKey),
		tools: NewToolRegistry(),
	}

	// 注册内置工具
	a.tools.Register(&CalculatorTool{})
	a.tools.Register(&CodeExecutorTool{})

	return a
}

// Run 处理用户消息，执行 ReAct 循环，返回最终响应
func (a *Agent) Run(req ChatRequest) ChatResponse {
	var steps []Step
	turnTokens := 0

	// 打印用户消息 Token
	userTokens := countTokens(req.Message)
	turnTokens += userTokens
	fmt.Printf("[🔢 Rust Token 计数] 用户消息: %d 个 token\n", userTokens)

	// 追加用户消息
	a.messages = append(a.messages, Message{Role: "user", Content: req.Message})

	for i := 0; i < maxReActLoops; i++ {
		a.repairMessages()

		inTokens := a.countMessages()
		log.Printf("[Token] 第%d轮 发送: %d token | 累计: %d token",
			i+1, inTokens, a.totalTokens)

		// 1. Plan: 调用 LLM
		respMsg, err := a.model.Chat(a.messages, a.tools.List())
		if err != nil {
			steps = append(steps, Step{Thought: fmt.Sprintf("调用模型失败: %s", err)})
			return ChatResponse{Reply: fmt.Sprintf("出错了: %s", err), Steps: steps,
				TokenCount: turnTokens, TotalTokens: a.totalTokens}
		}

		// 统计返回 Token
		outTokens := countTokens(respMsg.Content)
		turnTokens += outTokens
		a.totalTokens += outTokens
		log.Printf("[Token] 第%d轮 返回: %d token | 累计: %d token",
			i+1, outTokens, a.totalTokens)

		// 2. 无工具调用 → 最终答案
		if len(respMsg.ToolCalls) == 0 {
			a.compactHistory()
			a.messages = append(a.messages, *respMsg)
			return ChatResponse{Reply: respMsg.Content, Steps: steps,
				TokenCount: turnTokens, TotalTokens: a.totalTokens}
		}

		// 3. Execute: 执行工具调用
		a.messages = append(a.messages, *respMsg)

		for _, tc := range respMsg.ToolCalls {
			actionDesc := fmt.Sprintf("%s(%s)", tc.Function.Name, tc.Function.Arguments)

			tool, ok := a.tools.Get(tc.Function.Name)
			if !ok {
				result := fmt.Sprintf("工具 %s 不存在", tc.Function.Name)
				steps = append(steps, Step{Thought: respMsg.Content, Action: actionDesc, Result: result})
				a.messages = append(a.messages, Message{
					Role:       "tool",
					ToolCallID: tc.ID,
					Name:       tc.Function.Name,
					Content:    result,
				})
				continue
			}

			args := extractArgs(tc.Function.Arguments)
			execResult, execErr := tool.Execute(args)

			var resultText string
			if execErr != nil {
				resultText = fmt.Sprintf("执行失败: %s", execErr)
			} else {
				resultText = execResult
			}

			steps = append(steps, Step{Thought: respMsg.Content, Action: actionDesc, Result: resultText})

			a.messages = append(a.messages, Message{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Function.Name,
				Content:    resultText,
			})
		}
	}

	return ChatResponse{
		Reply:       "已达到最大推理步数，请简化你的问题重试。",
		Steps:       steps,
		TokenCount:  turnTokens,
		TotalTokens: a.totalTokens,
	}
}

// countMessages 统计当前消息历史的总 token 数
func (a *Agent) countMessages() int {
	var total int
	for _, msg := range a.messages {
		total += countTokens(msg.Content)
	}
	return total
}

// compactHistory 清理消息历史：移除 tool 消息和带 tool_calls 的中间 assistant 消息。
// 只保留 system → user → assistant（最终回复）的干净对话流。
func (a *Agent) compactHistory() {
	var cleaned []Message
	for _, msg := range a.messages {
		if msg.Role == "tool" {
			continue
		}
		if msg.Role == "assistant" && len(msg.ToolCalls) > 0 {
			continue
		}
		cleaned = append(cleaned, msg)
	}
	a.messages = cleaned
}

// countTokens 使用注入的 TokenCounter 统计 token；未注入时回退估算
func countTokens(text string) int {
	if text == "" {
		return 0
	}
	if TokenCounter != nil {
		if n := TokenCounter(text); n > 0 {
			return n
		}
	}
	// 回退：1 字符 ≈ 0.3 token
	return len([]rune(text)) / 3
}

// ========== 消息修复 ==========

// repairMessages 在每次调用模型前，检查并修复 tool 消息缺失的 tool_call_id。
func (a *Agent) repairMessages() {
	for i := range a.messages {
		msg := &a.messages[i]
		if msg.Role != "tool" {
			continue
		}
		if msg.ToolCallID != "" {
			continue
		}

		// 向前查找最近的 assistant 消息，按 Name 匹配
		for j := i - 1; j >= 0; j-- {
			prev := &a.messages[j]
			if prev.Role != "assistant" || len(prev.ToolCalls) == 0 {
				continue
			}
			for _, tc := range prev.ToolCalls {
				if tc.Function.Name == msg.Name {
					msg.ToolCallID = tc.ID
					break
				}
			}
			if msg.ToolCallID != "" {
				break
			}
		}
	}
}

// ClearHistory 清空对话历史
func (a *Agent) ClearHistory() {
	a.messages = nil
	a.totalTokens = 0
}

// ========== 工具函数 ==========

// extractArgs 从 JSON arguments 中提取 expression 或 input 字段
func extractArgs(raw string) string {
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return raw
	}
	for _, key := range []string{"expression", "input", "code", "query"} {
		if v, ok := m[key]; ok {
			s, ok := v.(string)
			if ok {
				return strings.TrimSpace(s)
			}
		}
	}
	return raw
}
