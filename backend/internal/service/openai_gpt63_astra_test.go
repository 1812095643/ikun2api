//go:build unit

package service

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/pkg/ctxkey"
	"github.com/MACOS-DO/sub4api/internal/pkg/openai"
	"github.com/stretchr/testify/require"
)

func TestGPT63AstraCatalogAndPricing(t *testing.T) {
	const model = openai.GPT63AstraModelID
	body, err := os.ReadFile("../../resources/model-pricing/model_prices_and_context_window.json")
	require.NoError(t, err)
	catalog := newStubPricingServiceFromJSON(t, string(body))
	billing := NewBillingService(&config.Config{}, catalog)
	plaza := &ModelPlazaService{pricingService: catalog, billingService: billing}

	metadata := plaza.plazaModelMetadata(model)
	require.NotNil(t, metadata)
	require.Equal(t, "OpenAI", metadata.Vendor)
	require.EqualValues(t, 1050000, metadata.ContextWindow)
	require.EqualValues(t, 128000, metadata.MaxOutputTokens)
	require.Contains(t, metadata.Capabilities, "audio_input")
	require.ElementsMatch(t, []string{"openai", "openai-response"}, metadata.CatalogEndpoints)
	official := plaza.lookupOfficialPricing(context.Background(), model, make(map[string]*PlazaOfficialPricing))
	require.NotNil(t, official)
	require.NotNil(t, official.CacheWrite12hPrice)
	require.InDelta(t, 20e-6, *official.CacheWrite12hPrice, 1e-12)

	sources := map[string]*BillingService{
		"catalog":                      billing,
		"offline":                      newTestBillingService(),
		"remote-catalog-missing-model": NewBillingService(&config.Config{}, newStubPricingServiceFromJSON(t, `{"other":{"input_cost_per_token":1}}`)),
	}
	for name, service := range sources {
		t.Run(name, func(t *testing.T) {
			for _, tc := range []struct {
				tier                                                                               string
				input                                                                              int
				inputPrice, outputPrice, cacheReadPrice, cacheWriteShortPrice, cacheWriteLongPrice float64
			}{
				{"", 271950, 8e-6, 40e-6, 0.4e-6, 10e-6, 20e-6},
				{"", 271951, 16e-6, 60e-6, 0.8e-6, 20e-6, 40e-6},
				{"priority", 271951, 32e-6, 120e-6, 1.6e-6, 40e-6, 80e-6},
			} {
				cost, err := service.CalculateCostUnified(CostInput{
					Model: model, ServiceTier: tc.tier, RateMultiplier: 1,
					Tokens: UsageTokens{InputTokens: tc.input, OutputTokens: 50, CacheReadTokens: 20, CacheCreationTokens: 30, CacheCreation30mTokens: 10, CacheCreation12hTokens: 20},
				})
				require.NoError(t, err)
				require.InDelta(t, float64(tc.input)*tc.inputPrice, cost.InputCost, 1e-12)
				require.InDelta(t, 50*tc.outputPrice, cost.OutputCost, 1e-12)
				require.InDelta(t, 20*tc.cacheReadPrice, cost.CacheReadCost, 1e-12)
				require.InDelta(t, 10*tc.cacheWriteShortPrice+20*tc.cacheWriteLongPrice, cost.CacheCreationCost, 1e-12)
			}
		})
	}
}

func TestGPT63AstraCodexAdvertisesOnlySupportedServiceTiers(t *testing.T) {
	const model = openai.GPT63AstraModelID
	require.Contains(t, openai.DefaultModelIDs(), model)
	require.Equal(t, model, normalizeCodexModel(model+"-max"))
	require.Equal(t, "max", normalizeOpenAIReasoningEffortForModel("max", model))
	require.ErrorContains(t, validateGPT61RawEffort([]byte(`{"reasoning":{"effort":"none"}}`), model), "does not support reasoning effort")

	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	ctx := context.WithValue(context.Background(), ctxkey.Group, &Group{
		ID: 1, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true, ForceOpenAIUltrafast: true,
	})
	require.Empty(t, openAIGroupForcedServiceTier(ctx, account, model))
	body, err := completeAPIKeyCodexModelsManifestMetadata([]byte(`{"models":[{"slug":"gpt-6.3-astra"}]}`), true, account)
	require.NoError(t, err)
	var catalog struct {
		Models []configuredCodexModelDescriptor
	}
	require.NoError(t, json.Unmarshal(body, &catalog))
	require.Len(t, catalog.Models, 1)
	entry := catalog.Models[0]
	require.EqualValues(t, 272000, entry.ContextWindow)
	require.EqualValues(t, 872000, entry.MaxContextWindow)
	require.Equal(t, []string{"text", "image", "audio"}, entry.InputModalities)
	require.False(t, entry.UseResponsesLite)
	require.Len(t, entry.ServiceTiers, 1)
	require.Equal(t, OpenAIFastTierPriority, entry.ServiceTiers[0].ID)
}
