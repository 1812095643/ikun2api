package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	apperrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

// ModelMetadataItem 按客户端模型 ID 汇总。仅管理端返回分组名和编辑版本。
type ModelMetadataItem struct {
	Pricing    CatalogPriceItem    `json:"pricing"`
	Name       string              `json:"name"`
	Metadata   *PlazaModelMetadata `json:"metadata"`
	Source     string              `json:"source"`
	Groups     []string            `json:"groups"`
	Revision   string              `json:"revision,omitempty"`
	HasDefault bool                `json:"has_default"`
}

// 未修改的字段始终跟随内置目录和动态规格；非 nil 空数组表示管理员明确清空。
type metadataPatch struct {
	Vendor        *string  `json:"vendor,omitempty"`
	DescriptionZH *string  `json:"description_zh,omitempty"`
	DescriptionEN *string  `json:"description_en,omitempty"`
	TagsZH        []string `json:"tags_zh,omitzero"`
	TagsEN        []string `json:"tags_en,omitzero"`
	Endpoints     []string `json:"catalog_endpoints,omitzero"`
	Context       *int64   `json:"context_window,omitempty"`
	MaxOutput     *int64   `json:"max_output_tokens,omitempty"`
	Capabilities  []string `json:"capabilities,omitzero"`
}

type metadataOverride struct {
	name     string
	revision string
	patch    metadataPatch
}

func metadataKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func (o *metadataOverride) apply(base *PlazaModelMetadata) *PlazaModelMetadata {
	if o == nil {
		return base
	}
	if base == nil {
		base = &PlazaModelMetadata{Capabilities: []string{}}
	}
	p := o.patch
	if p.Vendor != nil {
		base.Vendor = *p.Vendor
	}
	if p.DescriptionZH != nil {
		base.DescriptionZH = *p.DescriptionZH
	}
	if p.DescriptionEN != nil {
		base.DescriptionEN = *p.DescriptionEN
	}
	if p.TagsZH != nil {
		base.TagsZH = p.TagsZH
	}
	if p.TagsEN != nil {
		base.TagsEN = p.TagsEN
	}
	if p.Endpoints != nil {
		base.CatalogEndpoints = p.Endpoints
	}
	if p.Capabilities != nil {
		base.Capabilities = p.Capabilities
	}
	if p.Context != nil {
		// 自定义规格仅作为目录参考，不声称上游已验证这一窗口。
		base.ContextWindow, base.CatalogContext = 0, *p.Context
	}
	if p.MaxOutput != nil {
		base.MaxOutputTokens = *p.MaxOutput
	}
	return base
}

func (s *ModelPlazaService) loadMetadataOverrides(ctx context.Context, names map[string]struct{}) (map[string]*metadataOverride, error) {
	if s.db == nil {
		return nil, nil
	}
	query := "SELECT model_key, name, revision, overrides FROM model_plaza_metadata"
	var args []any
	if names != nil {
		query += " WHERE model_key = ANY($1::text[])"
		args = append(args, pq.Array(slices.Collect(maps.Keys(names))))
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("读取模型元数据: %w", err)
	}
	defer rows.Close()
	result := make(map[string]*metadataOverride)
	for rows.Next() {
		var key string
		var raw []byte
		var item metadataOverride
		if err := rows.Scan(&key, &item.name, &item.revision, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &item.patch); err != nil {
			return nil, err
		}
		result[key] = &item
	}
	return result, rows.Err()
}

func (s *ModelPlazaService) ListModelMetadata(ctx context.Context, listModels func(context.Context, *Group) []string) ([]ModelMetadataItem, error) {
	groups, err := s.collectPlazaGroups(ctx, listModels, false)
	if err != nil {
		return nil, err
	}
	custom, err := s.loadMetadataOverrides(ctx, nil)
	if err != nil {
		return nil, err
	}
	items := make(map[string]*ModelMetadataItem, len(plazaMetadataExact)+len(custom))
	for key, entry := range plazaMetadataExact {
		items[key] = &ModelMetadataItem{Name: entry.Name, Groups: []string{}}
	}
	for key, entry := range custom {
		items[key] = &ModelMetadataItem{Name: entry.name, Revision: entry.revision, Groups: []string{}}
	}
	for _, group := range groups {
		seen := make(map[string]bool)
		for _, model := range group.Models {
			key := metadataKey(model.Name)
			if seen[key] || key == "" {
				continue
			}
			seen[key] = true
			if items[key] == nil {
				items[key] = &ModelMetadataItem{}
			}
			item := items[key]
			if len(item.Groups) == 0 {
				item.Name = model.Name
			}
			item.Groups = append(item.Groups, group.Name)
		}
	}
	s.addCatalogPrices(items)
	out := make([]ModelMetadataItem, 0, len(items))
	for key, item := range items {
		base := s.plazaModelMetadata(item.Name)
		item.HasDefault = base != nil
		switch {
		case custom[key] != nil:
			item.Source = "custom"
		case findPlazaMetadata(item.Name) != nil:
			item.Source = "builtin"
		case base != nil:
			item.Source = "automatic"
		default:
			item.Source = "missing"
		}
		item.Metadata = custom[key].apply(base)
		out = append(out, *item)
	}
	slices.SortFunc(out, func(a, b ModelMetadataItem) int {
		return strings.Compare(metadataKey(a.Name), metadataKey(b.Name))
	})
	return out, nil
}

func metadataChange[T comparable](value, original T) *T {
	if value == original {
		return nil
	}
	return &value
}

func metadataListChange(value, original []string) []string {
	if slices.Equal(value, original) {
		return nil
	}
	return append([]string{}, value...)
}

func metadataDiff(m PlazaModelMetadata, base *PlazaModelMetadata) metadataPatch {
	if base == nil {
		base = &PlazaModelMetadata{}
	}
	contextWindow := base.ContextWindow
	if contextWindow <= 0 {
		contextWindow = base.CatalogContext
	}
	return metadataPatch{
		Vendor:        metadataChange(m.Vendor, base.Vendor),
		DescriptionZH: metadataChange(m.DescriptionZH, base.DescriptionZH),
		DescriptionEN: metadataChange(m.DescriptionEN, base.DescriptionEN),
		TagsZH:        metadataListChange(m.TagsZH, base.TagsZH),
		TagsEN:        metadataListChange(m.TagsEN, base.TagsEN),
		Endpoints:     metadataListChange(m.CatalogEndpoints, base.CatalogEndpoints),
		Context:       metadataChange(m.ContextWindow, contextWindow),
		MaxOutput:     metadataChange(m.MaxOutputTokens, base.MaxOutputTokens),
		Capabilities:  metadataListChange(m.Capabilities, base.Capabilities),
	}
}

func validateMetadataName(name string) error {
	bad := func(msg string) error { return apperrors.BadRequest("MODEL_METADATA_INVALID", msg) }
	if name == "" || utf8.RuneCountInString(name) > 256 || strings.ContainsAny(name, "*?") ||
		strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return bad("请填写完整的模型 ID，最多 256 个字符，不含空格和通配符")
	}
	return nil
}

func (m *PlazaModelMetadata) Validate(name string) error {
	return validateMetadata(name, m)
}

func validateMetadata(name string, m *PlazaModelMetadata) error {
	if err := validateMetadataName(name); err != nil {
		return err
	}
	bad := func(msg string) error { return apperrors.BadRequest("MODEL_METADATA_INVALID", msg) }
	m.Vendor = strings.TrimSpace(m.Vendor)
	m.DescriptionZH = strings.TrimSpace(m.DescriptionZH)
	m.DescriptionEN = strings.TrimSpace(m.DescriptionEN)
	if utf8.RuneCountInString(m.Vendor) > 80 || strings.IndexFunc(m.Vendor, unicode.IsControl) >= 0 ||
		utf8.RuneCountInString(m.DescriptionZH) > 2000 || utf8.RuneCountInString(m.DescriptionEN) > 2000 ||
		strings.ContainsRune(m.DescriptionZH+m.DescriptionEN, 0) {
		return bad("厂商最多 80 个字符，每种语言的简介最多 2000 个字符")
	}
	if m.ContextWindow < 0 || m.ContextWindow > 1_000_000_000 || m.MaxOutputTokens < 0 || m.MaxOutputTokens > 1_000_000_000 {
		return bad("上下文和最大输出须为 0 到 10 亿之间的整数")
	}
	for _, list := range []*[]string{&m.TagsZH, &m.TagsEN, &m.CatalogEndpoints, &m.Capabilities} {
		if len(*list) > 24 {
			return bad("每项最多填写 24 个值")
		}
		values := (*list)[:0]
		for _, raw := range *list {
			value := strings.TrimSpace(raw)
			if value == "" || utf8.RuneCountInString(value) > 64 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
				return bad("标签和参考协议须为 1 到 64 个字符")
			}
			if !slices.Contains(values, value) {
				values = append(values, value)
			}
		}
		*list = values
	}
	for _, capability := range m.Capabilities {
		switch capability {
		case "vision", "audio_input", "audio_output", "tools", "reasoning", "json", "cache":
		default:
			return bad("请选择列表中的模型能力")
		}
	}
	if m.Vendor == "" && m.DescriptionZH == "" && m.DescriptionEN == "" && m.ContextWindow == 0 && m.MaxOutputTokens == 0 &&
		len(m.TagsZH)+len(m.TagsEN)+len(m.CatalogEndpoints)+len(m.Capabilities) == 0 {
		return bad("请至少填写一项模型资料")
	}
	return nil
}

// 每个模型独立进行版本校验，避免不同管理员同时编辑时互相覆盖。
func (s *ModelPlazaService) SaveModelMetadata(ctx context.Context, name, revision string, m PlazaModelMetadata) error {
	return s.saveMetadata(ctx, s.db, name, revision, m, false)
}

type metadataWriter interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (s *ModelPlazaService) saveMetadata(ctx context.Context, db metadataWriter, name, revision string, m PlazaModelMetadata, withPrice bool) error {
	name = strings.TrimSpace(name)
	if err := validateMetadata(name, &m); err != nil {
		return err
	}
	patch := metadataDiff(m, s.plazaModelMetadata(name))
	raw, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	if string(raw) == "{}" {
		if revision == "" {
			if withPrice {
				return nil
			}
			return apperrors.BadRequest("MODEL_METADATA_UNCHANGED", "资料与默认配置相同，无需保存")
		}
		return resetMetadata(ctx, db, name, revision)
	}
	key := metadataKey(name)
	if revision == "" {
		return writeModelMetadata(ctx, db, `INSERT INTO model_plaza_metadata (model_key, name, overrides, revision)
			VALUES ($1, $2, $3, $4) ON CONFLICT (model_key) DO NOTHING`, key, name, string(raw), uuid.NewString())
	}
	if uuid.Validate(revision) != nil {
		return apperrors.BadRequest("MODEL_METADATA_REVISION", "请刷新后重新编辑")
	}
	return writeModelMetadata(ctx, db, `UPDATE model_plaza_metadata SET overrides=$3, revision=$4, updated_at=NOW()
		WHERE model_key=$1 AND revision=$2`, key, revision, string(raw), uuid.NewString())
}

func (s *ModelPlazaService) ResetModelMetadata(ctx context.Context, name, revision string) error {
	return resetMetadata(ctx, s.db, name, revision)
}
func resetMetadata(ctx context.Context, db metadataWriter, name, revision string) error {
	if metadataKey(name) == "" || uuid.Validate(revision) != nil {
		return apperrors.BadRequest("MODEL_METADATA_REVISION", "请选择要恢复的自定义记录")
	}
	return writeModelMetadata(ctx, db, "DELETE FROM model_plaza_metadata WHERE model_key=$1 AND revision=$2", metadataKey(name), revision)
}

func writeModelMetadata(ctx context.Context, db metadataWriter, query string, args ...any) error {
	result, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("保存模型元数据: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return apperrors.Conflict("MODEL_METADATA_CONFLICT", "该模型已被其他人修改，请刷新后重新编辑")
	}
	return nil
}
