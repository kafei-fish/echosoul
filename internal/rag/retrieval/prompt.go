package retrieval

import (
	"fmt"
	"strings"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
)

const systemInstruction = "基于以下参考资料回答用户的问题。如果参考资料中没有相关信息，请如实告知。"

// PromptBuilder assembles a complete LLM prompt from retrieved fragments
// and the user's question.
type PromptBuilder struct{}

func NewPromptBuilder() *PromptBuilder { return &PromptBuilder{} }

// Build returns a prompt string with the format:
//
//	<system instruction>
//
//	参考资料：
//	[1] <fragment 1 content>
//	[2] <fragment 2 content>
//	...
//
//	问题：<question>
func (b *PromptBuilder) Build(question string, fragments []*entity.Fragment) string {
	var sb strings.Builder

	sb.WriteString(systemInstruction)
	sb.WriteString("\n\n")

	if len(fragments) > 0 {
		sb.WriteString("参考资料：\n")
		for i, f := range fragments {
			sb.WriteString(fmt.Sprintf("[%d] %s\n", i+1, f.Content))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("问题：")
	sb.WriteString(question)

	return sb.String()
}
