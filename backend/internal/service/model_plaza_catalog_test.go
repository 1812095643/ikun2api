//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestModelMetadataPatchFollowsUnmodifiedDefaults(t *testing.T) {
	svc := &ModelPlazaService{}
	base := svc.plazaModelMetadata("gemini-nano-banana-3")
	require.NotNil(t, base)
	value := *base
	value.ContextWindow = base.CatalogContext
	value.TagsZH = nil
	value.DescriptionZH = "站内介绍"
	raw, err := json.Marshal(metadataDiff(value, base))
	require.NoError(t, err)
	require.JSONEq(t, `{"tags_zh":[],"description_zh":"站内介绍"}`, string(raw))
	var custom metadataOverride
	require.NoError(t, json.Unmarshal(raw, &custom.patch))
	base.MaxOutputTokens = 12345
	actual := custom.apply(base)
	require.Equal(t, int64(12345), actual.MaxOutputTokens)
	require.Empty(t, actual.TagsZH)
	require.NotEmpty(t, actual.TagsEN)
	require.Equal(t, "站内介绍", actual.DescriptionZH)
}

func TestModelMetadataCatalogMergesWithoutPublishingOrChangingPricing(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	ch := plazaPricedChannel(1, "channel", []int64{10, 20}, PlatformOpenAI, "Acme/new", "other-model")
	svc := newPlazaService([]Channel{ch}, []Group{{ID: 10, Name: "A", Platform: PlatformOpenAI}, {ID: 20, Name: "B", Platform: PlatformOpenAI}}, nil)
	svc.db = db
	revision := uuid.NewString()
	rows := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"model_key", "name", "revision", "overrides"}).
			AddRow("acme/new", "Acme/new", revision, `{"vendor":"Acme","context_window":40000,"capabilities":["vision"]}`).
			AddRow("unlisted", "unlisted", uuid.NewString(), `{"vendor":"Private"}`)
	}
	mock.ExpectQuery("SELECT .* FROM model_plaza_metadata").WillReturnRows(rows())
	items, err := svc.ListModelMetadata(ctx, nil)
	require.NoError(t, err)
	byName := map[string]ModelMetadataItem{}
	for _, item := range items {
		byName[metadataKey(item.Name)] = item
	}
	require.Equal(t, "custom", byName["acme/new"].Source)
	require.ElementsMatch(t, []string{"A", "B"}, byName["acme/new"].Groups)
	require.Empty(t, byName["unlisted"].Groups)
	require.Equal(t, "missing", byName["other-model"].Source)
	require.Equal(t, "builtin", byName["gemini-nano-banana-3"].Source)

	mock.ExpectQuery("SELECT .* FROM model_plaza_metadata WHERE").WithArgs(sqlmock.AnyArg()).WillReturnRows(rows())
	groups, err := svc.ListGroups(ctx)
	require.NoError(t, err)
	require.Len(t, groups, 2)
	for _, group := range groups {
		require.Len(t, group.Models, 2)
		for _, model := range group.Models {
			require.NotEqual(t, "unlisted", model.Name)
			require.Equal(t, 3e-6, *model.Pricing.InputPrice)
			if metadataKey(model.Name) == "acme/new" {
				require.Equal(t, "Acme", model.Metadata.Vendor)
				require.Equal(t, int64(40000), model.Metadata.CatalogContext)
				require.Equal(t, []string{"vision"}, model.Metadata.Capabilities)
			}
		}
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestModelMetadataWritesCheckRevisionAndValidate(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	svc := &ModelPlazaService{db: db}
	input := PlazaModelMetadata{Vendor: " Acme "}
	require.Error(t, svc.SaveModelMetadata(ctx, "x/*", "", input))
	require.Error(t, svc.SaveModelMetadata(ctx, "x", "", PlazaModelMetadata{Capabilities: []string{"unknown"}}))
	require.Error(t, svc.SaveModelMetadata(ctx, "x", "", PlazaModelMetadata{ContextWindow: -1}))
	require.Error(t, svc.ResetModelMetadata(ctx, "x", ""))
	mock.ExpectExec("INSERT INTO model_plaza_metadata").WithArgs("org/x", "Org/X", `{"vendor":"Acme"}`, sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, svc.SaveModelMetadata(ctx, " Org/X ", "", input))
	revision := uuid.NewString()
	mock.ExpectExec("UPDATE model_plaza_metadata").WithArgs("org/x", revision, `{"vendor":"Acme"}`, sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 0))
	require.ErrorContains(t, svc.SaveModelMetadata(ctx, "Org/X", revision, input), "其他人")
	mock.ExpectExec("DELETE FROM model_plaza_metadata").WithArgs("org/x", revision).WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, svc.ResetModelMetadata(ctx, "Org/X", revision))
	require.NoError(t, mock.ExpectationsWereMet())
}
