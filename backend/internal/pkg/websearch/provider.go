package websearch

import "context"

// Provider is the interface every search backend must implement.
type Provider interface {
	// Name returns the provider identifier ("brave", "tavily", "exa" or "searchapi").
	Name() string
	// Search executes a web search and returns results.
	Search(ctx context.Context, req SearchRequest) (*SearchResponse, error)
}

// FetchProvider 表示可替调用方读取公开网页的供应商。
type FetchProvider interface {
	Provider
	Fetch(context.Context, FetchRequest) (*FetchResponse, error)
}
