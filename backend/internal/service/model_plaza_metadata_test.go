//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestModelPlazaMetadataUsesCatalogAndOfficialUltraDescriptor(t *testing.T) {
	svc := &ModelPlazaService{pricingService: newStubPricingServiceFromJSON(t, `{
		"catalog-model":{"input_cost_per_token":0.000001,"max_input_tokens":1048576,"max_output_tokens":65536,"supports_vision":true,"supports_function_calling":true,"supports_reasoning":false,"supports_audio_input":true,"supports_prompt_caching":true}
	}`)}
	m := svc.plazaModelMetadata("catalog-model")
	require.NotNil(t, m)
	require.Equal(t, int64(1048576), m.ContextWindow)
	require.Equal(t, int64(65536), m.MaxOutputTokens)
	require.ElementsMatch(t, []string{"vision", "tools", "audio_input", "cache"}, m.Capabilities)
	require.Empty(t, m.UltraEffort)
	for _, model := range []string{"gpt-6-astra", "gpt-6.1-sol"} {
		m = svc.plazaModelMetadata(model)
		require.NotNil(t, m)
		require.Greater(t, m.ContextWindow, int64(0))
		require.Equal(t, "xhigh", m.UltraEffort)
		require.Contains(t, m.Capabilities, "reasoning")
	}
	require.Nil(t, svc.plazaModelMetadata("unknown-private-model"))
	require.Nil(t, svc.plazaModelMetadata("gpt-6-unknown"))
}

func TestModelPlazaMetadataNanoBanana3UsesGoogleCatalogLimits(t *testing.T) {
	metadata := (&ModelPlazaService{}).plazaModelMetadata("gemini-nano-banana-3")
	require.NotNil(t, metadata)
	require.Equal(t, "Google", metadata.Vendor)
	require.Equal(t, int64(131072), metadata.CatalogContext)
	require.Equal(t, int64(65536), metadata.MaxOutputTokens)
	require.Equal(t, []string{"gemini"}, metadata.CatalogEndpoints)
	require.Contains(t, metadata.TagsEN, "8K")
	require.Contains(t, metadata.TagsZH, "8K")
}
