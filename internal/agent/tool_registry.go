package agent

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Tool 工具接口
type Tool interface {
	Name() string
	Description() string
	Parameters() map[string]any
	Execute(input string) (string, error)
}

// ToolRegistry 工具注册表
type ToolRegistry struct {
	tools map[string]Tool
}

// NewToolRegistry 创建工具注册表
func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{tools: make(map[string]Tool)}
}

// Register 注册工具
func (r *ToolRegistry) Register(t Tool) {
	r.tools[t.Name()] = t
}

// Get 获取工具
func (r *ToolRegistry) Get(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

// List 列出所有工具
func (r *ToolRegistry) List() []Tool {
	out := make([]Tool, 0, len(r.tools))
	for _, t := range r.tools {
		out = append(out, t)
	}
	return out
}

// ========== Calculator 工具 ==========

// CalculatorTool 安全数学表达式计算器
type CalculatorTool struct{}

func (c *CalculatorTool) Name() string        { return "calculator" }
func (c *CalculatorTool) Description() string {
	return "计算数学表达式，支持 +、-、*、/、() 和整数/小数。示例：3+5*2、(10-3)*4、2.5*4"
}
func (c *CalculatorTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"expression": map[string]any{
				"type":        "string",
				"description": "需要计算的数学表达式，如 3+5*2",
			},
		},
		"required": []string{"expression"},
	}
}

// Execute 安全计算数学表达式
func (c *CalculatorTool) Execute(input string) (string, error) {
	expr := strings.TrimSpace(input)
	if len(expr) == 0 {
		return "", fmt.Errorf("表达式为空")
	}
	if len(expr) > 100 {
		return "", fmt.Errorf("表达式过长（最多100字符）")
	}

	// 只允许数字、运算符、括号、空格、小数点
	for _, ch := range expr {
		if unicode.IsDigit(ch) || ch == '.' ||
			ch == '+' || ch == '-' || ch == '*' || ch == '/' ||
			ch == '(' || ch == ')' || unicode.IsSpace(ch) {
			continue
		}
		return "", fmt.Errorf("表达式包含非法字符: %c", ch)
	}

	result, err := evaluate(expr)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s = %s", expr, formatNum(result)), nil
}

// ========== 递归下降表达式求值 ==========

type lexer struct {
	s   string
	pos int
}

func (l *lexer) peek() byte {
	for l.pos < len(l.s) && l.s[l.pos] == ' ' {
		l.pos++
	}
	if l.pos >= len(l.s) {
		return 0
	}
	return l.s[l.pos]
}

func (l *lexer) next() byte {
	l.pos++
	return l.peek()
}

func evaluate(s string) (float64, error) {
	l := &lexer{s: s}
	v, err := parseExpr(l)
	if err != nil {
		return 0, err
	}
	if l.peek() != 0 {
		return 0, fmt.Errorf("表达式末尾存在多余字符")
	}
	return v, nil
}

// expr → term (('+' | '-') term)*
func parseExpr(l *lexer) (float64, error) {
	left, err := parseTerm(l)
	if err != nil {
		return 0, err
	}
	for {
		switch l.peek() {
		case '+':
			l.next()
			right, err := parseTerm(l)
			if err != nil {
				return 0, err
			}
			left += right
		case '-':
			l.next()
			right, err := parseTerm(l)
			if err != nil {
				return 0, err
			}
			left -= right
		default:
			return left, nil
		}
	}
}

// term → factor (('*' | '/') factor)*
func parseTerm(l *lexer) (float64, error) {
	left, err := parseFactor(l)
	if err != nil {
		return 0, err
	}
	for {
		switch l.peek() {
		case '*':
			l.next()
			right, err := parseFactor(l)
			if err != nil {
				return 0, err
			}
			left *= right
		case '/':
			l.next()
			right, err := parseFactor(l)
			if err != nil {
				return 0, err
			}
			if right == 0 {
				return 0, fmt.Errorf("除以零")
			}
			left /= right
		default:
			return left, nil
		}
	}
}

// factor → NUMBER | '(' expr ')' | '-' factor
func parseFactor(l *lexer) (float64, error) {
	ch := l.peek()
	if ch == '(' {
		l.next()
		v, err := parseExpr(l)
		if err != nil {
			return 0, err
		}
		if l.peek() != ')' {
			return 0, fmt.Errorf("缺少右括号")
		}
		l.next()
		return v, nil
	}
	if ch == '-' {
		l.next()
		v, err := parseFactor(l)
		if err != nil {
			return 0, err
		}
		return -v, nil
	}
	if ch >= '0' && ch <= '9' {
		return parseNumber(l)
	}
	return 0, fmt.Errorf("意外字符: %c", ch)
}

func parseNumber(l *lexer) (float64, error) {
	var buf strings.Builder
	hasDot := false
	for {
		ch := l.peek()
		if ch >= '0' && ch <= '9' {
			buf.WriteByte(ch)
			l.next()
		} else if ch == '.' {
			if hasDot {
				return 0, fmt.Errorf("数字中包含多个小数点")
			}
			hasDot = true
			buf.WriteByte(ch)
			l.next()
		} else {
			break
		}
	}
	if buf.Len() == 0 {
		return 0, fmt.Errorf("缺少数字")
	}
	return strconv.ParseFloat(buf.String(), 64)
}

func formatNum(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%.0f", v)
	}
	return strings.TrimRight(fmt.Sprintf("%.6f", v), "0")
}

// ========== CodeExecutor 工具 ==========

const (
	codeExecDockerImage   = "python:3.11-slim"
	codeExecTimeout       = 10 * time.Second
	codeExecMaxOutput     = 512
	codeExecMemLimit      = "128m"
)

// CodeExecutorTool Docker 沙箱隔离的 Python 代码执行器
type CodeExecutorTool struct{}

func (c *CodeExecutorTool) Name() string        { return "code_executor" }
func (c *CodeExecutorTool) Description() string {
	return "在 Docker 沙箱中安全执行 Python 代码。沙箱限制：无网络、128MB 内存、10 秒超时。输入为待执行的 Python 代码字符串。"
}
func (c *CodeExecutorTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"code": map[string]any{
				"type":        "string",
				"description": "待执行的 Python 代码字符串",
			},
		},
		"required": []string{"code"},
	}
}

// Execute 在 Docker 容器中隔离执行 Python 代码
func (c *CodeExecutorTool) Execute(input string) (string, error) {
	code := strings.TrimSpace(input)
	if len(code) == 0 {
		return "", fmt.Errorf("代码为空")
	}

	// 代码长度限制（10KB）
	if len(code) > 10240 {
		return "", fmt.Errorf("代码过长（最大 10KB）")
	}

	// 禁止危险关键词检测
	dangerous := []string{"__import__", "subprocess", "os.system", "shutil",
		"socket", "eval(", "exec(", "compile(", "open(", "pty"}
	for _, kw := range dangerous {
		if strings.Contains(code, kw) {
			return "", fmt.Errorf("代码包含禁止的关键词: %s", kw)
		}
	}

	// 检查 Docker 是否可用
	if _, err := exec.LookPath("docker"); err != nil {
		return "", fmt.Errorf("Docker 不可用: %w", err)
	}

	// 将代码写入临时文件
	tmpDir, err := os.MkdirTemp("", "agent-code-*")
	if err != nil {
		return "", fmt.Errorf("创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	codeFile := filepath.Join(tmpDir, "code.py")
	if err := os.WriteFile(codeFile, []byte(code), 0444); err != nil {
		return "", fmt.Errorf("写入代码文件失败: %w", err)
	}

	// 构建 Docker 命令
	ctx, cancel := context.WithTimeout(context.Background(), codeExecTimeout)
	defer cancel()

	// docker run --rm --network none --memory 128m --cpus 0.5
	//   -v <tmpDir>:/workspace:ro
	//   python:3.11-slim timeout 10 python /workspace/code.py
	cmd := exec.CommandContext(ctx, "docker",
		"run", "--rm",
		"--network", "none",
		"--memory", codeExecMemLimit,
		"--cpus", "0.5",
		"-v", tmpDir+":/workspace:ro",
		codeExecDockerImage,
		"timeout", "10", "python", "/workspace/code.py",
	)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()

	// 合并输出
	var output string
	if stdout.Len() > 0 {
		output += stdout.String()
	}
	if stderr.Len() > 0 {
		if output != "" {
			output += "\n"
		}
		output += "[stderr] " + stderr.String()
	}

	// 超时处理
	if ctx.Err() == context.DeadlineExceeded {
		if output == "" {
			output = "执行超时（10 秒）"
		}
	}

	// 截断输出
	if len(output) > codeExecMaxOutput {
		output = output[:codeExecMaxOutput] + "...(truncated)"
	}

	if err != nil {
		if output != "" {
			return output, nil
		}
		return "", fmt.Errorf("执行失败: %w", err)
	}

	if output == "" {
		output = "(无输出)"
	}

	return output, nil
}
