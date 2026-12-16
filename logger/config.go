package logger

// Config describes logger initialization. DefaultName selects the instance
// returned by Default; every instance owns its routes and backend lifecycles.
type Config struct {
	DefaultName string           `json:"default" toml:"default"`
	Instances   []InstanceConfig `json:"instances" toml:"instances"`
}

// InstanceConfig describes one named logger and its output routes.
type InstanceConfig struct {
	Name     string          `json:"name" toml:"name"`
	Caller   bool            `json:"caller" toml:"caller"`
	Backends []BackendConfig `json:"backends" toml:"backends"`
}

// BackendConfig describes one output destination.
type BackendConfig struct {
	Name    string            `json:"name" toml:"name"`
	Adapter string            `json:"adapter" toml:"adapter"`
	Format  string            `json:"format" toml:"format"`
	Levels  []string          `json:"levels" toml:"levels"`
	Async   *AsyncConfig      `json:"async" toml:"async"`
	Limit   *LimitConfig      `json:"limit" toml:"limit"`
	Option  map[string]string `json:"option" toml:"option"`
}

// AsyncConfig controls the asynchronous queue for a backend.
type AsyncConfig struct {
	QueueSize int    `json:"queue_size" toml:"queue_size"`
	OnFull    string `json:"on_full" toml:"on_full"`
}

// LimitConfig controls per-message suppression for a backend.
type LimitConfig struct {
	Interval string `json:"interval" toml:"interval"`
	IdleTTL  string `json:"idle_ttl" toml:"idle_ttl"`
	MaxKeys  int    `json:"max_keys" toml:"max_keys"`
}
