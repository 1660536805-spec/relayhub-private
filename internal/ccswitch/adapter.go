package ccswitch

import "fmt"

// Adapter cc-switch 多智能体适配器
// 不同智能体接收不同的配置模板，但都通过同一把令牌调用同一端点
// 协议转换由 RelayHub 网关后端完成

type Adapter struct {
	App         string
	DisplayName string
	Protocol    string // openai-compatible | anthropic-messages | gemini
	Models      string // 推荐模型列表
	Hint        string
}

var adapters = map[string]Adapter{
	"claude-code": {
		App:         "claude-code",
		DisplayName: "Claude Code",
		Protocol:    "anthropic-messages",
		Models:      "claude-sonnet-5,claude-opus-5,claude-haiku-5",
		Hint:        "Claude Code 使用 Anthropic Messages 协议；RelayHub 网关会自动把请求转换为上游 Claude 原生格式。",
	},
	"codex": {
		App:         "codex",
		DisplayName: "Codex CLI",
		Protocol:    "openai-responses",
		Models:      "gpt-5,o4",
		Hint:        "Codex 使用 OpenAI Responses 协议；RelayHub 网关透传到 OpenAI 兼容上游。",
	},
	"gemini-cli": {
		App:         "gemini-cli",
		DisplayName: "Gemini CLI",
		Protocol:    "gemini",
		Models:      "gemini-3.6-flash,gemini-3.6-pro",
		Hint:        "Gemini CLI 使用 Gemini 原生协议；RelayHub 网关会自动转换。",
	},
	"cursor": {
		App:         "cursor",
		DisplayName: "Cursor",
		Protocol:    "openai-chat",
		Models:      "gpt-5,claude-sonnet-5,deepseek-chat",
		Hint:        "Cursor 配置：Settings → Models → OpenAI Compatible。",
	},
	"opencode": {
		App:         "opencode",
		DisplayName: "OpenCode / Hermes Agent",
		Protocol:    "openai-chat",
		Models:      "gpt-5,claude-sonnet-5,deepseek-chat",
		Hint:        "OpenAI 兼容协议通用适配。",
	},
}

func ListAdapters() []Adapter {
	out := make([]Adapter, 0, len(adapters))
	for _, a := range adapters {
		out = append(out, a)
	}
	return out
}

func Get(app string) (Adapter, bool) {
	a, ok := adapters[app]
	return a, ok
}

// GenProfileSnippet 返回给前端的配置预览片段（不含密钥）
func GenProfileSnippet(a Adapter, baseURL string) string {
	return fmt.Sprintf(`# %s 适配

- 端点： %s
- 协议：%s
- 推荐模型：%s
- 说明：%s
`, a.DisplayName, baseURL, a.Protocol, a.Models, a.Hint)
}
