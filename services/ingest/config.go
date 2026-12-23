package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAPIURL      = "http://127.0.0.1:3000"
	defaultInterval    = 10 * time.Second
	defaultStatePath   = ".arus-ingest-state.json"
	defaultLoaderName  = "textFile"
	defaultSplitter    = `{"name":"recursiveCharacterTextSplitter","config":{"chunkSize":1000,"chunkOverlap":200}}`
	defaultMetadata    = `{}`
	defaultTimeout     = 5 * time.Minute
	defaultMaxAttempts = 5
)

// Config holds every runtime setting of the ingest worker. Values come from
// flags first, then environment variables, then the built-in defaults.
type Config struct {
	Dir         string
	APIURL      string
	APIKey      string
	StoreID     string
	Interval    time.Duration
	StatePath   string
	MetricsAddr string

	DocID             string
	LoaderName        string
	LoaderConfig      string
	Splitter          string
	VectorStore       string
	Embedding         string
	RecordManager     string
	LoaderDisplayName string
	Metadata          string
	ReplaceExisting   bool

	MaxAttempts int
	Timeout     time.Duration
	Once        bool
	Verbose     bool
	ShowVersion bool
}

// parseConfig builds a Config from command-line arguments and environment
// variables. Explicit flags win over environment values.
func parseConfig(args []string, getenv func(string) string, out io.Writer) (Config, error) {
	interval, err := envDuration(getenv, "ARUS_INGEST_INTERVAL", defaultInterval)
	if err != nil {
		return Config{}, err
	}
	timeout, err := envDuration(getenv, "ARUS_INGEST_TIMEOUT", defaultTimeout)
	if err != nil {
		return Config{}, err
	}
	maxAttempts, err := envInt(getenv, "ARUS_INGEST_MAX_ATTEMPTS", defaultMaxAttempts)
	if err != nil {
		return Config{}, err
	}
	replaceExisting, err := envBool(getenv, "ARUS_INGEST_REPLACE_EXISTING", false)
	if err != nil {
		return Config{}, err
	}
	once, err := envBool(getenv, "ARUS_INGEST_ONCE", false)
	if err != nil {
		return Config{}, err
	}
	verbose, err := envBool(getenv, "ARUS_INGEST_VERBOSE", false)
	if err != nil {
		return Config{}, err
	}

	var cfg Config
	fs := flag.NewFlagSet("arus-ingest", flag.ContinueOnError)
	fs.SetOutput(out)

	fs.StringVar(&cfg.Dir, "dir", getenv("ARUS_INGEST_DIR"), "folder to scan recursively for documents (required)")
	fs.StringVar(&cfg.APIURL, "api-url", envOr(getenv, "ARUS_API_URL", defaultAPIURL), "Arus server base URL")
	fs.StringVar(&cfg.APIKey, "api-key", getenv("ARUS_API_KEY"), "Arus API key sent as Authorization: Bearer <key> (required)")
	fs.StringVar(&cfg.StoreID, "store-id", getenv("ARUS_DOCUMENT_STORE_ID"), "target document store id (required)")
	fs.DurationVar(&cfg.Interval, "interval", interval, "scan interval, e.g. 10s or 1m")
	fs.StringVar(&cfg.StatePath, "state", envOr(getenv, "ARUS_INGEST_STATE", defaultStatePath), "state file path")
	fs.StringVar(&cfg.MetricsAddr, "metrics-addr", getenv("ARUS_INGEST_METRICS_ADDR"), "address for the Prometheus /metrics endpoint, e.g. :9091 (empty disables it)")
	fs.StringVar(&cfg.DocID, "doc-id", getenv("ARUS_INGEST_DOC_ID"), "existing loader id whose configuration is reused")
	fs.StringVar(&cfg.LoaderName, "loader", envOr(getenv, "ARUS_INGEST_LOADER", defaultLoaderName), "loader component name used when the store has no loaders")
	fs.StringVar(&cfg.LoaderConfig, "loader-config", envOr(getenv, "ARUS_INGEST_LOADER_CONFIG", "{}"), "JSON object merged into the loader configuration")
	fs.StringVar(&cfg.Splitter, "splitter", envOr(getenv, "ARUS_INGEST_SPLITTER", defaultSplitter), "JSON text splitter configuration")
	fs.StringVar(&cfg.VectorStore, "vector-store", getenv("ARUS_INGEST_VECTOR_STORE"), "JSON vector store configuration (defaults to the store's)")
	fs.StringVar(&cfg.Embedding, "embedding", getenv("ARUS_INGEST_EMBEDDING"), "JSON embedding configuration (defaults to the store's)")
	fs.StringVar(&cfg.RecordManager, "record-manager", getenv("ARUS_INGEST_RECORD_MANAGER"), "JSON record manager configuration (defaults to the store's)")
	fs.StringVar(&cfg.LoaderDisplayName, "loader-name", getenv("ARUS_INGEST_LOADER_NAME"), "optional display name for created loaders")
	fs.StringVar(&cfg.Metadata, "metadata", envOr(getenv, "ARUS_INGEST_METADATA", defaultMetadata), "JSON metadata added to every chunk")
	fs.BoolVar(&cfg.ReplaceExisting, "replace-existing", replaceExisting, "replace the document referenced by --doc-id instead of creating a new loader")
	fs.IntVar(&cfg.MaxAttempts, "max-attempts", maxAttempts, "upload attempts before a file is given up")
	fs.DurationVar(&cfg.Timeout, "timeout", timeout, "HTTP timeout for a single upload")
	fs.BoolVar(&cfg.Once, "once", once, "scan once and exit")
	fs.BoolVar(&cfg.Verbose, "verbose", verbose, "enable debug logging")
	fs.BoolVar(&cfg.ShowVersion, "version", false, "print version and exit")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if fs.NArg() > 0 {
		return Config{}, fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) validate() error {
	if c.ShowVersion {
		return nil
	}

	var missing []string
	if c.Dir == "" {
		missing = append(missing, "--dir/ARUS_INGEST_DIR")
	}
	if c.APIKey == "" {
		missing = append(missing, "--api-key/ARUS_API_KEY")
	}
	if c.StoreID == "" {
		missing = append(missing, "--store-id/ARUS_DOCUMENT_STORE_ID")
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required configuration: %s", strings.Join(missing, ", "))
	}

	if c.Interval <= 0 {
		return errors.New("--interval must be greater than zero")
	}
	if c.Timeout <= 0 {
		return errors.New("--timeout must be greater than zero")
	}
	if c.MaxAttempts < 1 {
		return errors.New("--max-attempts must be at least 1")
	}

	u, err := url.Parse(c.APIURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("invalid --api-url %q: must be an absolute http(s) URL", c.APIURL)
	}

	jsonFields := []struct{ name, value string }{
		{"--loader-config", c.LoaderConfig},
		{"--splitter", c.Splitter},
		{"--vector-store", c.VectorStore},
		{"--embedding", c.Embedding},
		{"--record-manager", c.RecordManager},
		{"--metadata", c.Metadata},
	}
	for _, f := range jsonFields {
		if f.value == "" {
			continue
		}
		if !json.Valid([]byte(f.value)) {
			return fmt.Errorf("%s is not valid JSON", f.name)
		}
	}

	var loaderConfig map[string]json.RawMessage
	if err := json.Unmarshal([]byte(c.LoaderConfig), &loaderConfig); err != nil || loaderConfig == nil {
		return errors.New("--loader-config must be a JSON object")
	}
	return nil
}

func envOr(getenv func(string) string, key, def string) string {
	if v := getenv(key); v != "" {
		return v
	}
	return def
}

func envDuration(getenv func(string) string, key string, def time.Duration) (time.Duration, error) {
	v := getenv(key)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("invalid %s=%q: %w", key, v, err)
	}
	return d, nil
}

func envInt(getenv func(string) string, key string, def int) (int, error) {
	v := getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("invalid %s=%q: %w", key, v, err)
	}
	return n, nil
}

func envBool(getenv func(string) string, key string, def bool) (bool, error) {
	v := getenv(key)
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("invalid %s=%q: %w", key, v, err)
	}
	return b, nil
}
