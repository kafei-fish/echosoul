package retrieval_test

import (
	"strings"
	"testing"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/rag/retrieval"
	"github.com/stretchr/testify/assert"
)

func TestBuild_WithFragments(t *testing.T) {
	b := retrieval.NewPromptBuilder()

	f1 := &entity.Fragment{ID: "f1", Content: "Go is a compiled language."}
	f2 := &entity.Fragment{ID: "f2", Content: "It was created by Google."}

	result := b.Build("What is Go?", []*entity.Fragment{f1, f2})

	assert.Contains(t, result, "基于以下参考资料")
	assert.Contains(t, result, "[1] Go is a compiled language.")
	assert.Contains(t, result, "[2] It was created by Google.")
	assert.Contains(t, result, "问题：What is Go?")

	// System instruction comes first, question last.
	sysIdx := strings.Index(result, "基于以下参考资料")
	refIdx := strings.Index(result, "参考资料：")
	qIdx := strings.Index(result, "问题：")
	assert.Less(t, sysIdx, refIdx)
	assert.Less(t, refIdx, qIdx)
}

func TestBuild_NoFragments(t *testing.T) {
	b := retrieval.NewPromptBuilder()
	result := b.Build("Hello?", nil)

	assert.Contains(t, result, "基于以下参考资料")
	assert.NotContains(t, result, "参考资料：")
	assert.Contains(t, result, "问题：Hello?")
}

func TestBuild_SingleFragment(t *testing.T) {
	b := retrieval.NewPromptBuilder()
	f := &entity.Fragment{ID: "f1", Content: "Only fragment."}
	result := b.Build("Q?", []*entity.Fragment{f})

	assert.Contains(t, result, "[1] Only fragment.")
	assert.NotContains(t, result, "[2]")
}
