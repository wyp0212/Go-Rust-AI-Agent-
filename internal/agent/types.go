package agent

// Message 表示一条聊天消息
type Message struct {
	Role       string         `json:"role"`                        // system / user / assistant / tool
	Content    string         `json:"content,omitempty"`
	ToolCalls  []ToolCallItem `json:"tool_calls,omitempty"`        // assistant 消息中的工具调用
	ToolCallID string         `json:"tool_call_id,omitempty"`      // tool 角色消息关联的调用ID
	Name       string         `json:"name,omitempty"`              // tool 角色消息关联的工具名
}

// ToolCallItem 工具调用项（OpenAI/DeepSeek 兼容格式）
type ToolCallItem struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Function ToolCallFunction `json:"function"`
}

// ToolCallFunction 工具调用函数详情
type ToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ChatRequest 用户聊天请求
type ChatRequest struct {
	Message string `json:"message"`
	Model   string `json:"model,omitempty"` // 可选，前端指定的模型
}

// ChatResponse Agent 响应
type ChatResponse struct {
	Reply       string `json:"reply"`
	Steps       []Step `json:"steps,omitempty"`
	TokenCount  int    `json:"token_count"`   // 本次请求消耗的 token
	TotalTokens int    `json:"total_tokens"`  // 会话累计 token 消耗
}

// Step ReAct 循环中的每一步
type Step struct {
	Thought string `json:"thought"`
	Action  string `json:"action,omitempty"`
	Result  string `json:"result,omitempty"`
}

