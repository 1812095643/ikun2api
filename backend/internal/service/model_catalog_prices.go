package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"

	apperrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/logger"
	"github.com/google/uuid"
)

// 部分千问模型有三档整单价格；智谱的缓存读涨幅与输入涨幅不一定相同。
type contextSteps struct {
	ShortOutputThreshold   int     `json:"short_output_threshold,omitempty"`
	ShortInputMultiplier   float64 `json:"short_input_multiplier,omitempty"`
	ShortOutputMultiplier  float64 `json:"short_output_multiplier,omitempty"`
	LongReadMultiplier     float64 `json:"long_read_multiplier,omitempty"`
	SecondThreshold        int     `json:"second_threshold,omitempty"`
	SecondInputMultiplier  float64 `json:"second_input_multiplier,omitempty"`
	SecondOutputMultiplier float64 `json:"second_output_multiplier,omitempty"`
}

func (s contextSteps) valid(first int) bool {
	if s == (contextSteps{}) {
		return true
	}
	if first <= 0 || (s.LongReadMultiplier != 0 && !(s.LongReadMultiplier >= 1 && s.LongReadMultiplier <= 1000)) {
		return false
	}
	if s.ShortOutputThreshold != 0 || s.ShortInputMultiplier != 0 || s.ShortOutputMultiplier != 0 {
		if !(s.ShortOutputThreshold > 0 && s.ShortOutputThreshold <= 1_000_000_000 &&
			s.ShortInputMultiplier >= 1 && s.ShortInputMultiplier <= 1000 && s.ShortOutputMultiplier >= 1 && s.ShortOutputMultiplier <= 1000) {
			return false
		}
	}
	if s.SecondThreshold == 0 {
		return s.SecondInputMultiplier == 0 && s.SecondOutputMultiplier == 0
	}
	return s.SecondThreshold > first && s.SecondThreshold <= 1_000_000_000 &&
		s.SecondInputMultiplier >= 1 && s.SecondInputMultiplier <= 1000 &&
		s.SecondOutputMultiplier >= 1 && s.SecondOutputMultiplier <= 1000
}

// CatalogPrices 与目录文件同单位：美元 / Token，按张、阈值及倍率除外。nil 与明确的 0 不等价。
type CatalogPrices struct {
	contextSteps
	PeakMultiplier float64  `json:"peak_multiplier,omitempty"`
	Input          *float64 `json:"input_price,omitempty"`
	Output         *float64 `json:"output_price,omitempty"`
	Read           *float64 `json:"cache_read_price,omitempty"`
	Write          *float64 `json:"cache_write_price,omitempty"`
	Write1h        *float64 `json:"cache_write_1h_price,omitempty"`
	Write12h       *float64 `json:"cache_write_12h_price,omitempty"`
	ImageInput     *float64 `json:"image_input_price,omitempty"`
	ImageOutput    *float64 `json:"image_output_price,omitempty"`
	ImageRead      *float64 `json:"image_cache_read_price,omitempty"`
	Image          *float64 `json:"image_price,omitempty"`
	Storage        *float64 `json:"cache_storage_price,omitempty"`
	Fast           *float64 `json:"fast_multiplier,omitempty"`
	Threshold      int      `json:"threshold,omitempty"`
	LongInput      *float64 `json:"long_input_multiplier,omitempty"`
	LongOutput     *float64 `json:"long_output_multiplier,omitempty"`
	PriorityInput  *float64 `json:"priority_input_price,omitempty"`
	PriorityOutput *float64 `json:"priority_output_price,omitempty"`
	PriorityRead   *float64 `json:"priority_read_price,omitempty"`
	PriorityWrite  *float64 `json:"priority_write_price,omitempty"`
}

type siteCatalogPrice struct {
	name, revision string
	card           *LiteLLMModelPricing
}

type CatalogPriceItem struct {
	PeakSchedule *TimePricingSchedule `json:"peak_schedule,omitempty"`
	Source       string               `json:"source"`
	Provider     string               `json:"provider,omitempty"`
	Mode         string               `json:"mode,omitempty"`
	Base         CatalogPrices        `json:"base"`
	Prices       CatalogPrices        `json:"prices"`
	BaseHash     string               `json:"base_hash,omitempty"`
	Revision     string               `json:"revision,omitempty"`
}

type CatalogPriceChange struct {
	Name             string              `json:"name"`
	Provider         string              `json:"provider"`
	Mode             string              `json:"mode"`
	Prices           *CatalogPrices      `json:"prices"`
	Revision         string              `json:"revision"`
	BaseHash         string              `json:"base_hash"`
	Reset            bool                `json:"reset"`
	Confirmed        bool                `json:"confirmed"`
	Metadata         *PlazaModelMetadata `json:"metadata,omitempty"`
	MetadataRevision string              `json:"metadata_revision,omitempty"`
}

func (p CatalogPrices) validate(provider, mode string) error {
	bad := func(message string) error { return apperrors.BadRequest("MODEL_PRICE_INVALID", message) }
	if provider == "" || len(provider) > 128 || mode == "" || len(mode) > 64 || strings.IndexFunc(provider+mode, unicode.IsControl) >= 0 {
		return bad("请填写有效的模型提供商和模型类型")
	}
	if p.Input == nil && p.Output == nil {
		if p.Image == nil || p.Read != nil || p.Write != nil || p.Write1h != nil || p.Write12h != nil || p.Threshold != 0 || p.Fast != nil || p.PriorityInput != nil || p.PriorityOutput != nil || p.PriorityRead != nil || p.PriorityWrite != nil || p.Storage != nil || p.ImageInput != nil || p.ImageOutput != nil || p.ImageRead != nil {
			return bad("请完整填写输入和输出单价，纯按张模型请单独填写图片单价")
		}
	} else if p.Input == nil || p.Output == nil || (*p.Input == 0 && *p.Output == 0 && catalogDeref(p.ImageOutput) == 0 && catalogDeref(p.ImageInput) == 0) {
		return bad("请明确填写输入和输出单价，不能全部免费")
	}
	for _, v := range []*float64{p.Input, p.Output, p.Read, p.Write, p.Write1h, p.Write12h, p.ImageInput, p.ImageOutput, p.ImageRead, p.Storage, p.PriorityInput, p.PriorityOutput, p.PriorityRead, p.PriorityWrite} {
		if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0 || *v > 1) {
			return bad("每百万 Token 的单价须在 0 到 100 万美元之间")
		}
	}
	for _, v := range []*float64{p.ImageRead, p.ImageInput, p.Storage, p.PriorityInput, p.PriorityOutput, p.PriorityRead, p.PriorityWrite} {
		if v != nil && *v <= 0 {
			return bad("图片输入、图片缓存、缓存存储与优先档单价须大于零或留空")
		}
	}
	if p.Image != nil && (!(*p.Image > 0 && *p.Image <= 1_000_000)) {
		return bad("图片单价须大于 0 且不超过 100 万美元")
	}
	if p.Write1h != nil && (p.Write == nil || *p.Write1h <= *p.Write) {
		return bad("1 小时缓存写入价必须高于基础写入价")
	}
	if p.Write12h != nil && p.Write == nil {
		return bad("请同时填写基础缓存写入价")
	}
	if p.Fast != nil && (!(*p.Fast > 0 && *p.Fast <= 1000) || p.PriorityInput != nil || p.PriorityOutput != nil || p.PriorityRead != nil || p.PriorityWrite != nil) {
		return bad("Fast 倍率须大于 0 且不超过 1000，不能与独立优先档价格同时使用")
	}
	if (p.PriorityInput != nil || p.PriorityOutput != nil || p.PriorityRead != nil || p.PriorityWrite != nil) && (p.PriorityInput == nil || p.PriorityOutput == nil) {
		return bad("请完整填写优先档输入、输出价格，或改用 Fast 倍率")
	}
	if p.Threshold < 0 || p.Threshold > 1_000_000_000 || p.Threshold == 0 && (p.LongInput != nil || p.LongOutput != nil) {
		return bad("请填写正确的长上下文阈值")
	}
	if !p.contextSteps.valid(p.Threshold) || (p.LongReadMultiplier != 0 && p.Read == nil) {
		return bad("请核对缓存读取价和长上下文倍率。第二阈值须高于第一阈值，并填写完整的输入、输出倍率")
	}
	if p.PeakMultiplier != 0 && !(p.PeakMultiplier >= 1 && p.PeakMultiplier <= 1000 && p.Input != nil && p.Output != nil) {
		return bad("高峰倍率须为 1 至 1000，留空表示不启用")
	}
	if p.Threshold > 0 && (p.LongInput == nil || p.LongOutput == nil || !(*p.LongInput >= 1 && *p.LongInput <= 1000 && *p.LongOutput >= 1 && *p.LongOutput <= 1000)) {
		return bad("请填写 1 至 1000 之间的长上下文输入和输出倍率")
	}
	return nil
}

// 手动价是完整的默认价卡，精确 ID 优先；不按子串或模型系列猜测手动价格。
func (s *PricingService) siteCardLocked(key string, candidates []string) *LiteLLMModelPricing {
	if len(s.sitePrices) == 0 {
		return nil
	}
	if entry, ok := s.sitePrices[key]; ok {
		return entry.withSpecs(s.pricingData[key])
	}
	if s.pricingData[key] != nil {
		return nil
	}
	for _, name := range candidates {
		if entry, ok := s.sitePrices[name]; ok {
			return entry.withSpecs(s.pricingData[name])
		}
		if s.pricingData[name] != nil {
			break
		}
	}
	return nil
}

func (p CatalogPrices) card(provider, mode string) *LiteLLMModelPricing {
	card := &LiteLLMModelPricing{
		contextSteps:        p.contextSteps,
		SupportsServiceTier: p.Fast != nil || p.PriorityInput != nil, LiteLLMProvider: provider, Mode: mode, manual: &p, TokenPricingAbsent: p.Input == nil && p.Output == nil,
		InputCostPerToken: catalogDeref(p.Input), OutputCostPerToken: catalogDeref(p.Output),
		CacheCreationInputTokenCost: catalogDeref(p.Write), CacheReadInputTokenCost: catalogDeref(p.Read),
		CacheCreationInputTokenCostAbove1hr: catalogDeref(p.Write1h), CacheCreationInputTokenCostAbove12hr: p.Write12h,
		CacheCreationInputTokenCostExplicit: p.Write != nil, SupportsPromptCaching: p.Read != nil || p.Write != nil,
		InputCostPerImageToken: catalogDeref(p.ImageInput), OutputCostPerImageToken: catalogDeref(p.ImageOutput),
		CacheReadInputImageTokenCost: catalogDeref(p.ImageRead), OutputCostPerImage: catalogDeref(p.Image),
		CacheStorageCostPerTokenPerHour: catalogDeref(p.Storage),
		LongContextInputTokenThreshold:  p.Threshold, LongContextInputCostMultiplier: catalogDeref(p.LongInput),
		LongContextOutputCostMultiplier: catalogDeref(p.LongOutput),
		InputCostPerTokenPriority:       catalogDeref(p.PriorityInput), OutputCostPerTokenPriority: catalogDeref(p.PriorityOutput),
		CacheReadInputTokenCostPriority: catalogDeref(p.PriorityRead), CacheCreationInputTokenCostPriority: catalogDeref(p.PriorityWrite),
		priceOverrides: tokenPriceOverrides{input: true, output: true, cacheRead: true},
	}
	return card
}

func catalogDeref(v *float64) float64 {
	if v != nil {
		return *v
	}
	return 0
}

func (e siteCatalogPrice) withSpecs(base *LiteLLMModelPricing) *LiteLLMModelPricing {
	if base == nil {
		return e.card
	}
	c := *e.card
	c.ContextWindow, c.MaxInputTokens, c.MaxOutputTokens = base.ContextWindow, base.MaxInputTokens, base.MaxOutputTokens
	c.SupportsVision, c.SupportsAudioInput, c.SupportsAudioOutput = base.SupportsVision, base.SupportsAudioInput, base.SupportsAudioOutput
	c.SupportsFunctionCalling, c.SupportsReasoning, c.SupportsResponseSchema = base.SupportsFunctionCalling, base.SupportsReasoning, base.SupportsResponseSchema
	c.SupportsPromptCaching = c.SupportsPromptCaching || base.SupportsPromptCaching
	return &c
}

func (s *PricingService) startSitePrices(db *sql.DB) error {
	s.priceDB = db
	s.siteVersion = -1
	if err := s.refreshSitePrices(); err != nil {
		return err
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-s.stopCh:
				return
			case <-tick.C:
				if err := s.refreshSitePrices(); err != nil {
					logger.LegacyPrintf("service.pricing", "刷新站点默认定价，保留上次快照: %v", err)
				}
			}
		}
	}()
	return nil
}

func (s *PricingService) refreshSitePrices() error {
	s.siteSync.Lock()
	defer s.siteSync.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var version int64
	if err := s.priceDB.QueryRowContext(ctx, "SELECT version FROM model_catalog_version WHERE singleton").Scan(&version); err != nil {
		return err
	}
	if version == s.siteVersion {
		return nil
	}
	entries, err := loadSitePrices(ctx, s.priceDB)
	if err != nil {
		return err
	}
	// 先读版本再读数据。期间若有其他实例提交，下次检查会再取一次，不会漏更新。
	s.publishSitePrices(entries, version)
	return nil
}

type catalogReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadSitePrices(ctx context.Context, db catalogReader) (map[string]siteCatalogPrice, error) {
	rows, err := db.QueryContext(ctx, "SELECT model_key,name,provider,mode,revision,prices FROM model_catalog_prices")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := make(map[string]siteCatalogPrice)
	for rows.Next() {
		var key, name, provider, mode, revision string
		var raw []byte
		if err := rows.Scan(&key, &name, &provider, &mode, &revision, &raw); err != nil {
			return nil, err
		}
		var prices CatalogPrices
		if err := json.Unmarshal(raw, &prices); err != nil {
			return nil, err
		}
		if err := prices.validate(provider, mode); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		entries[key] = siteCatalogPrice{name, revision, prices.card(provider, mode)}
	}
	return entries, rows.Err()
}

func (s *PricingService) publishSitePrices(entries map[string]siteCatalogPrice, version int64) {
	s.mu.Lock()
	s.sitePrices, s.siteVersion = entries, version
	s.mu.Unlock()
}

// 目录原价不查站点手动价，也不按模型系列猜价，确保还原预览与编辑基线独立。
func (s *ModelPlazaService) catalogPrice(key string) CatalogPriceItem {
	var base *LiteLLMModelPricing
	var manual siteCatalogPrice
	if p := s.pricingService; p != nil {
		p.mu.RLock()
		base, manual = p.pricingData[key], p.sitePrices[key]
		p.mu.RUnlock()
	}
	item := CatalogPriceItem{Source: "missing"}
	if base != nil {
		item.Provider, item.Mode = base.LiteLLMProvider, base.Mode
		item.Base.Image = nonZeroPtr(base.OutputCostPerImage)
		item.Base.Storage = nonZeroPtr(base.CacheStorageCostPerTokenPerHour)
	}
	var token *ModelPricing
	if base != nil && !base.TokenPricingAbsent {
		token = s.billingService.tokenPricingFromCard(key, base, time.Now())
	} else if b := s.billingService; b != nil && b.fallbackPrices[key] != nil {
		token = b.applyModelSpecificPricingPolicyEx(key, b.fallbackPrices[key], true, time.Now())
	}
	if token != nil {
		p := &item.Base
		if factor := catalogPeakFactor(key, token); factor > 1 && token.priceOverrides == (tokenPriceOverrides{}) {
			p.PeakMultiplier = factor
		}
		p.Input, p.Output = nonZeroPtr(token.InputPricePerToken), nonZeroPtr(token.OutputPricePerToken)
		if base != nil && base.catalogInput {
			p.Input = &token.InputPricePerToken
		}
		if base != nil && base.catalogOutput {
			p.Output = &token.OutputPricePerToken
		}
		p.Read, p.Write = nonZeroPtr(token.CacheReadPricePerToken), nonZeroPtr(token.CacheCreationPricePerToken)
		if base != nil && base.catalogRead {
			p.Read = &token.CacheReadPricePerToken
		}
		if token.CacheCreationPriceExplicit || base != nil && base.CacheCreationInputTokenCostExplicit {
			p.Write = &token.CacheCreationPricePerToken
		}
		if token.SupportsCacheBreakdown {
			p.Write1h = nonZeroPtr(token.CacheCreation1hPrice)
		}
		p.Write12h = token.CacheCreation12hPricePerToken
		p.Threshold = token.LongContextInputThreshold
		p.contextSteps = token.contextSteps
		if p.Threshold > 0 {
			p.LongInput, p.LongOutput = nonZeroPtr(token.LongContextInputMultiplier), nonZeroPtr(token.LongContextOutputMultiplier)
		}
		p.ImageInput, p.ImageOutput, p.ImageRead = nonZeroPtr(token.ImageInputPricePerToken), nonZeroPtr(token.ImageOutputPricePerToken), nonZeroPtr(token.ImageCacheReadPricePerToken)
		p.Fast = token.FastMultiplier
		if p.Fast == nil {
			p.PriorityInput, p.PriorityOutput = nonZeroPtr(token.InputPricePerTokenPriority), nonZeroPtr(token.OutputPricePerTokenPriority)
			p.PriorityRead, p.PriorityWrite = nonZeroPtr(token.CacheReadPricePerTokenPriority), nonZeroPtr(token.CacheCreationPricePerTokenPriority)
		}
	}
	if item.Base != (CatalogPrices{}) {
		item.Source = "catalog"
		raw, _ := json.Marshal(item)
		hash := sha256.Sum256(raw)
		item.BaseHash = hex.EncodeToString(hash[:])
		item.Prices = item.Base
	}
	if manual.card != nil {
		item.Source, item.Revision = "manual", manual.revision
		item.Provider, item.Mode = manual.card.LiteLLMProvider, manual.card.Mode
		item.Prices = *manual.card.manual
	}
	if isDeepSeekModel(lastSegment(key)) {
		// 旧手动价没有高峰档时仍返回可选时段，不代表正在加价。
		factor := item.Prices.PeakMultiplier
		if factor <= 1 {
			factor = 2
		}
		item.PeakSchedule = catalogPeakSchedule(factor)
	}
	return item
}

func (s *ModelPlazaService) addCatalogPrices(items map[string]*ModelMetadataItem) {
	add := func(key, name string) {
		if items[key] == nil {
			items[key] = &ModelMetadataItem{Name: name, Groups: []string{}}
		}
	}
	if p := s.pricingService; p != nil {
		p.mu.RLock()
		for key, entry := range p.sitePrices {
			add(key, entry.name)
		}
		for key := range p.pricingData {
			add(key, key)
		}
		p.mu.RUnlock()
	}
	if b := s.billingService; b != nil {
		for key := range b.fallbackPrices {
			add(key, key)
		}
	}
	for key, item := range items {
		item.Pricing = s.catalogPrice(key)
	}
}

// 审批预览与提交使用同一套价格单位、必填和互斥规则，预览不会写入目录。
func (req *CatalogPriceChange) Validate() error {
	req.Name, req.Provider, req.Mode = strings.TrimSpace(req.Name), strings.TrimSpace(req.Provider), strings.TrimSpace(req.Mode)
	if err := validateMetadataName(req.Name); err != nil {
		return err
	}
	if req.Reset {
		if req.Prices != nil || req.Metadata != nil || req.Revision == "" {
			return apperrors.BadRequest("MODEL_PRICE_RESET", "请选择要恢复的手动价，资料不随价格恢复")
		}
	} else {
		if req.Prices == nil {
			return apperrors.BadRequest("MODEL_PRICE_EMPTY", "请填写默认价格")
		}
		if req.Prices.PeakMultiplier != 0 && !isDeepSeekModel(lastSegment(req.Name)) {
			return apperrors.BadRequest("MODEL_PRICE_INVALID", "该时段倍率仅适用于 DeepSeek 模型")
		}
		if err := req.Prices.validate(req.Provider, req.Mode); err != nil {
			return err
		}
	}
	return nil
}

func (s *ModelPlazaService) SaveCatalogPrice(ctx context.Context, adminID int64, req CatalogPriceChange) error {
	if !req.Confirmed || adminID <= 0 {
		return apperrors.BadRequest("MODEL_PRICE_CONFIRM", "请确认本次系统默认计费价变更")
	}
	if err := req.Validate(); err != nil {
		return err
	}
	p := s.pricingService
	if p == nil || s.db == nil {
		return fmt.Errorf("站点定价服务尚未就绪")
	}
	p.siteSync.Lock()
	defer p.siteSync.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 版本行串行化多实例写入；同事务读取提交后的全量快照，避免不同实例的修改互相覆盖。
	var version int64
	if err = tx.QueryRowContext(ctx, "UPDATE model_catalog_version SET version=version+1 WHERE singleton RETURNING version").Scan(&version); err != nil {
		return err
	}
	key := metadataKey(req.Name)
	var revision string
	if err = tx.QueryRowContext(ctx, "SELECT revision FROM model_catalog_prices WHERE model_key=$1", key).Scan(&revision); err != nil && err != sql.ErrNoRows {
		return err
	}
	if revision != req.Revision || req.BaseHash != s.catalogPrice(key).BaseHash {
		return apperrors.Conflict("MODEL_PRICE_CONFLICT", "价格已变更，请刷新后重新核对")
	}
	if req.Reset {
		_, err = tx.ExecContext(ctx, "DELETE FROM model_catalog_prices WHERE model_key=$1", key)
	} else {
		if req.Metadata != nil {
			if err = s.saveMetadata(ctx, tx, req.Name, req.MetadataRevision, *req.Metadata, true); err != nil {
				return err
			}
		}
		raw, e := json.Marshal(req.Prices)
		if e != nil {
			return e
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO model_catalog_prices (model_key,name,provider,mode,prices,revision,updated_by)
            VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (model_key) DO UPDATE SET
            provider=EXCLUDED.provider,mode=EXCLUDED.mode,prices=EXCLUDED.prices,revision=EXCLUDED.revision,
            updated_by=EXCLUDED.updated_by,updated_at=NOW()`, key, req.Name, req.Provider, req.Mode, string(raw), uuid.NewString(), adminID)
	}
	if err != nil {
		return err
	}
	entries, err := loadSitePrices(ctx, tx)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	p.publishSitePrices(entries, version)
	return nil
}
