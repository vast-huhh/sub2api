package websearch

import "context"

// Provider is the interface every search backend must implement.
type Provider interface {
	// Name identifies the Brave, Tavily, DeepSeek or Exa provider.
	Name() string
	// Search executes a web search and returns results.
	Search(ctx context.Context, req SearchRequest) (*SearchResponse, error)
}
