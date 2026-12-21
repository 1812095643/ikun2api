package modeltracev6

import (
	"os"
	"strings"
	"testing"
)

func TestNewRejectsUnsupportedSchema(t *testing.T) {
	if _, err := New(t.Context(), []byte(`{"schema":"future-bank"}`)); err == nil {
		t.Fatal("an unsupported bank must not be activated")
	}
}

func TestVersionedUpstreamBank(t *testing.T) {
	path := os.Getenv("MODELTRACE_V6_TEST_BANK")
	if path == "" {
		t.Skip("set MODELTRACE_V6_TEST_BANK to a local copy of the upstream bank")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	bank, err := New(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	if len(bank.Models("gpt")) == 0 {
		t.Fatal("upstream bank has no GPT models")
	}
	rejected, err := bank.Score(t.Context(), strings.Repeat("17 45 73 113 221 355 ", 45), 270)
	if err != nil || rejected.Model != "" {
		t.Fatalf("the invalid sample must not be attributed: %+v, %v", rejected, err)
	}
}
