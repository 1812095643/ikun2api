package workspace

import (
	"github.com/MACOS-DO/sub4api/internal/adminassistant"
	"testing"
)

func TestExactKnowledgeMatchRequiresWholeUserMessage(t *testing.T) {
	tests := []struct {
		name     string
		question string
		keywords string
		matched  bool
	}{
		{name: "exact phrase", question: "充值多久到账", keywords: "充值多久到账,到账时间", matched: true},
		{name: "punctuation and spaces", question: "  充值 到账  ", keywords: "充值到账", matched: true},
		{name: "longer question does not auto reply", question: "我想问一下充值多久到账", keywords: "充值多久到账", matched: false},
		{name: "empty question", question: "", keywords: "充值", matched: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := adminassistant.ExactKnowledgeMatch(tt.question, tt.keywords); got != tt.matched {
				t.Fatalf("exactKnowledgeMatch() = %v, want %v", got, tt.matched)
			}
		})
	}
}
