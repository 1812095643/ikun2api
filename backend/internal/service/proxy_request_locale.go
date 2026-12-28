package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"net"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const requestLocaleProxy = "proxy"

type proxyLocaleContextKey struct{}
type ProxyRequestLocale struct {
	IP        string    `json:"ip"`
	Country   string    `json:"country"`
	Timezone  string    `json:"timezone"`
	CheckedAt time.Time `json:"checked_at"`
}
type proxyLocaleEntry struct {
	value   ProxyRequestLocale
	expires time.Time
	err     error
}
type ProxyLocaleResolver struct {
	prober  ProxyExitInfoProber
	mu      sync.Mutex
	cache   map[[32]byte]proxyLocaleEntry
	flights singleflight.Group
}

func NewProxyLocaleResolver(prober ProxyExitInfoProber) *ProxyLocaleResolver {
	return &ProxyLocaleResolver{prober: prober, cache: make(map[[32]byte]proxyLocaleEntry)}
}
func ContextWithProxyLocaleResolver(ctx context.Context, r *ProxyLocaleResolver) context.Context {
	return context.WithValue(ctx, proxyLocaleContextKey{}, r)
}
func ResolveRequestProxyLocale(ctx context.Context, proxyURL string) (ProxyRequestLocale, error) {
	r, _ := ctx.Value(proxyLocaleContextKey{}).(*ProxyLocaleResolver)
	if r == nil || r.prober == nil {
		return ProxyRequestLocale{}, errors.New("proxy locale resolver unavailable")
	}
	return r.resolve(ctx, proxyURL)
}
func (r *ProxyLocaleResolver) cached(key [32]byte) (proxyLocaleEntry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.cache[key]
	return v, ok && time.Now().Before(v.expires)
}
func (r *ProxyLocaleResolver) resolve(ctx context.Context, proxyURL string) (ProxyRequestLocale, error) {
	key := sha256.Sum256([]byte(proxyURL))
	if v, ok := r.cached(key); ok {
		return v.value, v.err
	}
	ch := r.flights.DoChan(string(key[:]), func() (any, error) {
		if v, ok := r.cached(key); ok {
			return v, nil
		}
		// 同一出口共用有时限的探测，单个请求取消不影响其他调用方。
		probeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		info, _, err := r.prober.ProbeProxy(probeCtx, proxyURL)
		now := time.Now()
		v := proxyLocaleEntry{expires: now.Add(30 * time.Second)}
		if err == nil && info != nil && net.ParseIP(info.IP) != nil && isAllowedOpenAIRequestCountry(info.CountryCode) && info.CountryCode != "XX" && isAllowedOpenAIRequestTimezone(info.Timezone) {
			v.value = ProxyRequestLocale{info.IP, info.CountryCode, info.Timezone, now}
			v.expires = now.Add(5 * time.Minute)
		} else {
			v.err = errors.New("proxy exit country or timezone could not be resolved")
		}
		r.mu.Lock()
		if len(r.cache) >= 1024 {
			for k, e := range r.cache {
				if !now.Before(e.expires) {
					delete(r.cache, k)
				}
			}
			if len(r.cache) >= 1024 {
				for k := range r.cache {
					delete(r.cache, k)
					break
				}
			}
		}
		r.cache[key] = v
		r.mu.Unlock()
		return v, nil
	})
	select {
	case <-ctx.Done():
		return ProxyRequestLocale{}, ctx.Err()
	case result := <-ch:
		if result.Err != nil {
			return ProxyRequestLocale{}, result.Err
		}
		v := result.Val.(proxyLocaleEntry)
		return v.value, v.err
	}
}

// 按本次请求复制账号，避免重试和并发请求污染缓存；无法解析时只省略自动字段。
func resolveAccountRequestLocale(ctx context.Context, a *Account) *Account {
	if a == nil {
		return a
	}
	tzKey, countryKey := openAIRequestTimezoneModeExtraKey, openAIRequestCountryModeExtraKey
	if a.Platform == PlatformAnthropic {
		tzKey = claudeRequestTimezoneModeKey
		countryKey = ""
	} else if !a.IsOpenAI() {
		return a
	}
	tzAuto := a.getExtraString(tzKey) == requestLocaleProxy
	countryAuto := countryKey != "" && a.getExtraString(countryKey) == requestLocaleProxy
	if !tzAuto && !countryAuto {
		return a
	}
	var value ProxyRequestLocale
	var err error
	if a.ProxyID != nil && (a.Proxy == nil || a.Proxy.ID != *a.ProxyID) {
		err = errors.New("configured proxy unavailable")
	} else {
		value, err = ResolveRequestProxyLocale(ctx, resolveAccountProxyURL(a))
	}
	copy := *a
	copy.Extra = maps.Clone(a.Extra)
	mode := openAIRequestLocaleOverride
	if err != nil {
		mode = openAIRequestLocaleOmit
	}
	if tzAuto {
		copy.Extra[tzKey] = mode
		if a.Platform == PlatformAnthropic {
			copy.Extra[claudeRequestTimezoneKey] = value.Timezone
		} else {
			copy.Extra[openAIRequestTimezoneExtraKey] = value.Timezone
		}
	}
	if countryAuto {
		copy.Extra[countryKey] = mode
		copy.Extra[openAIRequestCountryExtraKey] = value.Country
	}
	return &copy
}

func ValidateClaudeRequestTimezoneExtra(platform string, extra map[string]any) error {
	raw, present := extra[claudeRequestTimezoneModeKey]
	zone, zonePresent := extra[claudeRequestTimezoneKey]
	if !present && !zonePresent {
		return nil
	}
	if platform != PlatformAnthropic {
		return fmt.Errorf("Claude request timezone requires an Anthropic account")
	}
	mode, ok := raw.(string)
	if !ok || (mode != "preserve" && mode != "omit" && mode != "override" && mode != requestLocaleProxy) {
		return fmt.Errorf("invalid Claude request timezone mode")
	}
	if zone != nil {
		v, ok := zone.(string)
		if !ok || (v != "" && !isAllowedOpenAIRequestTimezone(v)) {
			return fmt.Errorf("invalid Claude request timezone")
		}
	}
	if mode == "override" {
		v, _ := zone.(string)
		if !isAllowedOpenAIRequestTimezone(v) {
			return fmt.Errorf("Claude request timezone required for override")
		}
	}
	return nil
}
