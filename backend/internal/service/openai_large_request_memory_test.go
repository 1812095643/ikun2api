package service

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func largeNativeResponsesBody(imageBytes int) []byte {
	prefix := []byte(`{"model":"gpt-6-astra","store":false,"stream":true,"input":[{"type":"custom_tool_call_output","id":"fc_valid","call_id":"call_valid","output":[{"type":"input_image","image_url":"data:image/png;base64,`)
	suffix := []byte(`"}]}]}`)
	body := make([]byte, 0, len(prefix)+imageBytes+len(suffix))
	body = append(body, prefix...)
	body = append(body, bytes.Repeat([]byte{'A'}, imageBytes)...)
	return append(body, suffix...)
}

func TestLargeNativeResponsesRemainsByteIdentical(t *testing.T) {
	body := largeNativeResponsesBody(2 << 20)
	for _, fn := range []func([]byte) ([]byte, bool, error){
		normalizeOpenAIResponsesLegacyIngress,
		sanitizeOpenAIResponsesInputItemIDs,
		normalizeOpenAIResponsesReasoningContentReplay,
		func(body []byte) ([]byte, bool, error) {
			return normalizeOpenAIAPIKeyStoreFalseReasoningReplay(body, false)
		},
	} {
		out, changed, err := fn(body)
		require.NoError(t, err)
		require.False(t, changed)
		require.True(t, bytes.Equal(body, out))
	}
}

// The Spark guard scans message history before deciding whether a full decode
// is needed. Reading a large previous message must not copy the entire array.
func TestSparkImageDetectionLargeMessageHistory(t *testing.T) {
	if !runSparkAllocationTestIsolated(t) {
		return
	}
	body := []byte(`{"messages":[{"role":"user","content":"`)
	body = append(body, bytes.Repeat([]byte{'a'}, 8<<20)...)
	body = append(body, []byte(`"},{"role":"user","content":[{"image_url":{"url":"https://example.test/photo"}}]}]}`)...)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	found := openAIRequestBodyMayContainImageInput(body)
	runtime.ReadMemStats(&after)
	require.True(t, found)
	allocated := after.TotalAlloc - before.TotalAlloc
	t.Logf("body=%d bytes, image detection allocated=%d bytes", len(body), allocated)
	require.Less(t, allocated, uint64(1<<20))
}

func TestRawInputRewritePreservesImagesAndSurroundingFields(t *testing.T) {
	body := []byte(" \n\t" + string(largeNativeResponsesBody(2<<20)))
	body = bytes.Replace(body, []byte(`"id":"fc_valid"`), []byte(`"id":"bad"`), 1)
	body = append(body[:len(body)-1], []byte(`,"opaque":9007199254740993}`)...)
	image := gjson.GetBytes(body, "input.0.output.0.image_url").String()
	out, changed, err := sanitizeOpenAIResponsesInputItemIDs(body)
	require.NoError(t, err)
	require.True(t, changed)
	require.True(t, gjson.ValidBytes(out))
	require.False(t, gjson.GetBytes(out, "input.0.id").Exists())
	require.Equal(t, image, gjson.GetBytes(out, "input.0.output.0.image_url").String())
	require.Equal(t, "9007199254740993", gjson.GetBytes(out, "opaque").Raw)
	require.Equal(t, "call_valid", gjson.GetBytes(out, "input.0.call_id").String())
}

func TestStoreFalseRawReplayMatchesDecodedBehavior(t *testing.T) {
	fixtures := []string{
		` {"store":false,"input":[{"type":"reasoning","id":"rs_a","encrypted_content":"opaque","summary":null,"opaque":9007199254740993},{"type":"custom_tool_call_output","id":"fc_a","output":[{"type":"input_image","image_url":"data:image/png;base64,AAAA"}]}],"tail":"keep"} `,
		`{"store":false,"input":[null,42,"keep",{"type":"reasoning","encrypted_content":" "},{"type":"item_reference","id":"rs_drop"},{"type":"item_reference","id":"msg_keep"}]}`,
		`{"store":false,"input":[{"type":"reasoning","id":"keep","encrypted_content":"opaque","summary":[]},{"type":"message","call_id":null,"content":"keep"}]}`,
		`{"store":false,"input":[],"input":[{"type":"reasoning","id":"rs_drop"}]}`,
		`{"store":false,"input":[{"type":"message","type":"reasoning","id":"rs_drop"}]}`,
		`{"store":false,"input":[{"type":"reasoning","id":"rs_drop"}]} trailing`,
		`{"store":false,"input":[{"type":"reasoning","id":"rs_drop"}]`,
		`{"store":false,"input":[]}`,
	}
	for _, fixture := range fixtures {
		body := []byte(fixture)
		want, wantChanged, wantErr := normalizeOpenAIAPIKeyStoreFalseReasoningReplayDecoded(body, false)
		got, changed, err := normalizeOpenAIAPIKeyStoreFalseReasoningReplay(body, false)
		require.Equal(t, wantErr != nil, err != nil)
		if wantErr != nil {
			continue
		}
		require.Equal(t, wantChanged, changed)
		require.JSONEq(t, string(want), string(got))
	}
}

func TestLegacyIngressNativeFastPathKeepsValidation(t *testing.T) {
	for _, body := range []string{`{"input":[]} trailing`, `{"input":[}`, `[{"input":[]}]`} {
		_, _, err := normalizeOpenAIResponsesLegacyIngress([]byte(body))
		require.Error(t, err)
	}
	body := []byte(`{"model":"gpt-5.4","input":"keep","mess\u0061ges":[]}`)
	out, changed, err := normalizeOpenAIResponsesLegacyIngress(body)
	require.NoError(t, err)
	require.True(t, changed)
	require.False(t, gjson.GetBytes(out, "messages").Exists())
	require.Equal(t, "keep", gjson.GetBytes(out, "input").String())
}

func BenchmarkOpenAILargeNativeRequest(b *testing.B) {
	body := largeNativeResponsesBody(69 << 20)
	for _, tc := range []struct {
		name string
		fn   func([]byte) ([]byte, bool, error)
	}{
		{"legacy_ingress", normalizeOpenAIResponsesLegacyIngress},
		{"input_ids", sanitizeOpenAIResponsesInputItemIDs},
		{"reasoning_replay", normalizeOpenAIResponsesReasoningContentReplay},
		{"api_key_store_false", func(body []byte) ([]byte, bool, error) {
			return normalizeOpenAIAPIKeyStoreFalseReasoningReplay(body, false)
		}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			for i := 0; i < b.N; i++ {
				out, changed, err := tc.fn(body)
				if err != nil || changed || !bytes.Equal(out, body) {
					b.Fatalf("native image request changed: changed=%v err=%v", changed, err)
				}
				runtime.KeepAlive(out)
			}
		})
	}
}

func runSparkAllocationTestIsolated(t *testing.T) bool {
	t.Helper()
	if os.Getenv("IKUN_SPARK_ALLOC_TEST_CHILD") == t.Name() {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 125*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+regexp.QuoteMeta(t.Name())+"$", "-test.count=1", "-test.timeout=120s", "-test.v")
	cmd.Env = append(os.Environ(), "IKUN_SPARK_ALLOC_TEST_CHILD="+t.Name())
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("isolated allocation check: %v\n%s", err, output)
	}
	t.Logf("%s", output)
	return false
}
