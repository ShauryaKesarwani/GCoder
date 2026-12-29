package config

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"gcoder/internal/metrics"
	"gcoder/internal/provider/deepseek"
)

const endpoint = "https://api.deepseek.com"
const RespanGateway = "https://gateway.respan.ai/v1"
const RespanPassThrough = "https://api.respan.ai/api/deepseek/v1"
const RespanModel = "deepseek/deepseek-flash"
const DefaultWorkspace = "./work"

type Config struct {
	Workspace       string
	State           string
	LedgerDir       string
	Prompt          string
	Interactive     bool
	UI              bool
	Decisions       string
	Respan          bool
	CommandTimeout  time.Duration
	AllowedCommands []string
	StrictShell     bool

	URL            string
	Key            string
	Model          string
	Effort         string
	MaxTurns       int
	MaxWebRequests int
	ContextLimit   int
	Redactions     []string
	SearchProvider string
	SearchKey      string

	MCPServers   []MCPServer
	MCPTimeout   time.Duration
	Paid         bool
	FlashPricing bool
	Budget       int64 // billionths of a US dollar
}

// MCPServer describes one stdio MCP server launched for the session. Its
// tools reach the model as mcp_<server>_<tool>. Servers run on this machine
// with the parent environment plus Env overrides; only configure servers you
// trust.
type MCPServer struct {
	Name    string // tool prefix; defaults to the sanitized command basename
	Command string // executable to spawn (no shell)
	Args    []string
	Env     []string // extra NAME=VALUE entries for the child process
}

// Parse resolves the CLI before opening a workspace or making any requests.
// Priority: explicit flag, process environment, selected env file, built-in default.
func Parse(args []string, input io.Reader) (Config, error) {
	return ParseWithSetup(args, input, nil)
}

// ParseWithSetup can request approval for a missing custom workspace before
// the terminal UI starts. Piped and one-shot tasks never call the callback.
func ParseWithSetup(args []string, input io.Reader, confirmCreate func(string) (bool, error)) (Config, error) {
	var settings Config
	if len(args) == 0 || args[0] != "run" {
		return settings, errors.New("usage: harness run [PATH | --workspace DIR] [--env-file FILE] [--prompt TEXT | --prompt-file FILE]")
	}
	// flag stops at the first positional argument. Allow PATH before flags too.
	args = args[1:]
	var paths []string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		paths = append(paths, args[0])
		args = args[1:]
	}
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	envPath := flags.String("env-file", "", "configuration file (default: launch .env, then ~/.gcoder/.env; GCODER_ENV_FILE overrides discovery)")
	workspace := flags.String("workspace", DefaultWorkspace, "root for file tools (or pass PATH)")
	state := flags.String("state-dir", "", "private state outside the workspace")
	flags.StringVar(&settings.Prompt, "prompt", "", "one task (default: terminal conversation or piped stdin)")
	file := flags.String("prompt-file", "", "task file")
	flags.StringVar(&settings.URL, "base-url", RespanGateway, "OpenAI-compatible base URL, including /v1 if required")
	flags.BoolVar(&settings.UI, "ui", false, "use the full-screen interactive terminal")
	flags.BoolVar(&settings.StrictShell, "strict-shell", false, "require approval for project commands and local HTTP probes")
	decisions := flags.String("decisions", "", "ask or auto (default: ask in chat, auto in one-shot)")
	model := flags.String("model", deepseek.Model, "chat completion model ID")
	flags.BoolVar(&settings.Paid, "allow-paid", false, "authorize live HTTPS requests for a one-shot task")
	effort := flags.String("thinking", "auto", "auto, none, low, high, max")
	turns := flags.String("max-turns", "", "maximum model calls per prompt (chat 60, one-shot 150)")
	webLimit := flags.String("max-web-requests", "10", "session web provider calls (1–100)")
	contextLimit := flags.String("context-limit", "", "model context window in tokens (default: model-specific)")
	timeout := flags.String("command-timeout", "10m", "default and maximum timed command duration; background start may request session lifetime")
	flags.Func("allow-command", "preapprove one exact shell command (repeatable)", func(command string) error {
		settings.AllowedCommands = append(settings.AllowedCommands, command)
		return nil
	})
	flags.Func("mcp", "launch an MCP stdio server: NAME=COMMAND [ARGS...] (repeatable); MCP_SERVERS env accepts JSON or a single NAME=COMMAND", func(spec string) error {
		server, err := parseMCPSpec(spec)
		if err != nil {
			return err
		}
		settings.MCPServers = append(settings.MCPServers, server)
		return nil
	})
	mcpTimeout := flags.String("mcp-timeout", "2m", "per-call timeout for MCP servers")
	budget := flags.String("budget-usd", "5", "cumulative USD cap (max 5)")
	if err := flags.Parse(args); err != nil {
		return settings, err
	}
	set := make(map[string]bool)
	flags.Visit(func(f *flag.Flag) { set[f.Name] = true })
	paths = append(paths, flags.Args()...)
	if len(paths) > 1 || len(paths) == 1 && set["workspace"] {
		return settings, errors.New("specify one workspace via PATH or --workspace")
	}
	if err := settings.selectInput(set, *file, input); err != nil {
		return settings, err
	}
	// Resolve configuration before selecting a project. Never auto-load
	// a different project's .env merely because it is the target workspace.
	if !set["env-file"] {
		*envPath = os.Getenv("GCODER_ENV_FILE")
	}
	optional := !set["env-file"] && *envPath == ""
	if optional {
		path, err := defaultEnvPath()
		if err != nil {
			return settings, err
		}
		*envPath = path
	}
	defaults, err := envFile(*envPath)
	if err != nil && !(optional && errors.Is(err, os.ErrNotExist)) {
		return settings, err
	}
	get := func(name, fallback string) string {
		if v, ok := os.LookupEnv(name); ok {
			return v
		}
		if v, ok := defaults[name]; ok {
			return v
		}
		return fallback
	}
	value := func(flagName, name, arg string) string {
		if set[flagName] {
			return arg
		}
		return get(name, arg)
	}
	settings.Workspace = value("workspace", "WORKSPACE", *workspace)
	if len(paths) == 1 {
		settings.Workspace = paths[0]
	}
	settings.State = value("state-dir", "STATE_DIR", *state)
	if settings.UI && !settings.Interactive {
		return settings, errors.New("--ui requires interactive terminal input")
	}
	settings.Decisions = value("decisions", "DECISIONS", *decisions)
	if settings.Decisions == "" {
		settings.Decisions = "auto"
		if settings.Interactive {
			settings.Decisions = "ask"
		}
	}
	if settings.Decisions != "auto" && (settings.Decisions != "ask" || !settings.Interactive) {
		return settings, errors.New("decisions must be auto or, in interactive mode, ask")
	}
	base := strings.TrimRight(get("MODEL_BASE_URL", RespanGateway), "/")
	if !set["base-url"] {
		settings.URL = base
	}
	settings.Effort = value("thinking", "THINKING", *effort)
	settings.URL = strings.TrimRight(settings.URL, "/")
	settings.Respan = settings.URL == RespanGateway || settings.URL == RespanPassThrough
	if settings.URL == RespanGateway && !set["model"] {
		*model = RespanModel
	}
	settings.Model = strings.TrimSpace(value("model", "MODEL_NAME", *model))
	if settings.Model == "" || strings.ContainsAny(settings.Model, "\r\n\t") {
		return settings, errors.New("provide a nonempty model ID via MODEL_NAME or --model")
	}
	if _, err := deepseek.NewRequest(settings.Model, settings.Effort, 8192); err != nil {
		return settings, err
	}
	if !set["max-turns"] {
		*turns = "150"
		if settings.Interactive {
			*turns = "60"
		}
	}
	settings.MaxTurns, err = strconv.Atoi(value("max-turns", "MAX_TURNS", *turns))
	if err != nil || settings.MaxTurns < 1 {
		return settings, errors.New("max-turns must be positive")
	}
	settings.MaxWebRequests, err = strconv.Atoi(value("max-web-requests", "MAX_WEB_REQUESTS", *webLimit))
	if err != nil || settings.MaxWebRequests < 1 || settings.MaxWebRequests > 100 {
		return settings, errors.New("max-web-requests must be 1–100; use SEARCH_PROVIDER=off to disable web access")
	}
	if !set["context-limit"] {
		*contextLimit = get("CONTEXT_LIMIT", strconv.Itoa(defaultContext(settings.Model)))
	}
	settings.ContextLimit, err = strconv.Atoi(*contextLimit)
	if err != nil || settings.ContextLimit < 1 {
		return settings, errors.New("context-limit must be a positive token count")
	}
	settings.ContextLimit = min(settings.ContextLimit, metrics.Context)
	settings.CommandTimeout, err = time.ParseDuration(value("command-timeout", "COMMAND_TIMEOUT", *timeout))
	if err != nil || settings.CommandTimeout < time.Second {
		return settings, errors.New("command-timeout must be a duration of at least 1s")
	}
	settings.MCPTimeout, err = time.ParseDuration(value("mcp-timeout", "MCP_TIMEOUT", *mcpTimeout))
	if err != nil || settings.MCPTimeout < time.Second {
		return settings, errors.New("mcp-timeout must be a duration of at least 1s")
	}
	// Explicit --mcp flags win over the MCP_SERVERS environment value.
	if !set["mcp"] {
		if env := strings.TrimSpace(get("MCP_SERVERS", "")); env != "" {
			servers, envErr := parseMCPServers(env)
			if envErr != nil {
				return settings, envErr
			}
			settings.MCPServers = servers
		}
	}
	settings.Budget, err = parseBudget(value("budget-usd", "BUDGET_USD", *budget))
	if err != nil {
		return settings, err
	}
	key := strings.TrimSpace(get("MODEL_API_KEY", ""))
	legacyKey := strings.TrimSpace(get("DEEPSEEK_API_KEY", ""))
	firecrawl := strings.TrimSpace(get("FIRECRAWL_API_KEY", ""))
	searchKey := strings.TrimSpace(get("DEEPSEEK_SEARCH_API_KEY", ""))
	respanKey := strings.TrimSpace(get("RESPAN_API_KEY", ""))
	settings.Redactions = []string{key, legacyKey, firecrawl, searchKey, respanKey}
	if err := settings.configureEndpoint(base, key, legacyKey); err != nil {
		return settings, err
	}
	// A loopback model must never be able to trigger a live search.
	if settings.Paid {
		if settings.Respan {
			expected := deepseek.Model
			if settings.URL == RespanGateway {
				expected = RespanModel
			}
			if settings.Model != expected {
				return settings, fmt.Errorf("Respan Flash route requires --model %s", expected)
			}
			if respanKey == "" {
				return settings, errors.New("Respan requires RESPAN_API_KEY")
			}
			settings.Key = respanKey
			settings.FlashPricing = true
		}
		searchErr := settings.configureSearch(get("SEARCH_PROVIDER", "off"), firecrawl, searchKey, legacyKey)
		var modelErr error
		if settings.Key == "" {
			modelErr = errors.New("missing model key: set MODEL_API_KEY for your provider or DEEPSEEK_API_KEY for DeepSeek")
		}
		if err := errors.Join(modelErr, searchErr); err != nil {
			return settings, err
		}
	}
	if !settings.Interactive && settings.Prompt == "" {
		settings.Prompt, err = readPrompt(*file, input)
		if err != nil {
			return settings, err
		}
	}
	if settings.Interactive && confirmCreate != nil && settings.Workspace != DefaultWorkspace {
		if err := offerWorkspace(settings.Workspace, confirmCreate); err != nil {
			return settings, err
		}
	}
	err = settings.prepareDirectories()
	return settings, err
}

func offerWorkspace(path string, confirm func(string) (bool, error)) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("workspace path must not be empty")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err = os.Lstat(absolute); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	ok, err := confirm(absolute)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("workspace creation declined")
	}
	return os.MkdirAll(absolute, 0700)
}

func defaultContext(model string) int {
	switch model {
	case "gpt-4o", "gpt-4o-mini":
		return 128_000
	default:
		return metrics.Context
	}
}

// Explicit task flags and pipes stay one-shot. Only a bare terminal gets a chat loop.
func (settings *Config) selectInput(set map[string]bool, file string, input io.Reader) error {
	promptSet, fileSet := set["prompt"], set["prompt-file"]
	if promptSet && fileSet {
		return errors.New("specify a single task source via flags or stdin")
	}
	if (promptSet && strings.TrimSpace(settings.Prompt) == "") || (fileSet && file == "") {
		return errors.New("empty prompt or prompt file name")
	}
	settings.Interactive = !promptSet && !fileSet && isTerminal(input)
	return nil
}

func (settings *Config) configureEndpoint(base, key, legacyKey string) error {
	settings.URL = strings.TrimRight(settings.URL, "/")
	address, err := url.Parse(settings.URL)
	if err != nil || address.Hostname() == "" || address.User != nil || address.RawQuery != "" || address.ForceQuery || strings.Contains(settings.URL, "#") {
		return errors.New("invalid base URL: provide a host and optional path without credentials, query or fragment")
	}
	// In a terminal the user submits each prompt directly. Piped input and
	// one-shot scripts still require --allow-paid before any live request.
	if settings.Interactive && address.Scheme == "https" {
		settings.Paid = true
	}
	official := strings.EqualFold(address.Hostname(), "api.deepseek.com")
	settings.FlashPricing = (official || !settings.Paid) && deepseek.IsFlash(settings.Model)
	if !settings.Paid {
		if address.Scheme != "http" || !net.ParseIP(address.Hostname()).IsLoopback() {
			return errors.New("provide a loopback mock --base-url (one-shot live requests require --allow-paid)")
		}
		return nil
	}
	if address.Scheme != "https" {
		return errors.New("live requests require an HTTPS base URL")
	}
	settings.Key = key
	// Don't forward the default provider's credential to a CLI override.
	if settings.Key == "" && (settings.URL == base || official && base == endpoint) {
		settings.Key = legacyKey
	}
	return nil
}

func (settings *Config) configureSearch(provider, firecrawl, searchKey, deepseekKey string) error {
	settings.SearchProvider = strings.ToLower(strings.TrimSpace(provider))
	if settings.SearchProvider == "auto" {
		switch {
		case firecrawl != "":
			settings.SearchProvider = "firecrawl"
		case searchKey != "":
			settings.SearchProvider = "deepseek"
		default:
			settings.SearchProvider = "keyless"
		}
	}
	switch settings.SearchProvider {
	case "keyless":
		// No model or search credential is sent.
	case "", "off":
		settings.SearchProvider = ""
	case "firecrawl":
		if firecrawl == "" {
			return errors.New("Firecrawl search: set FIRECRAWL_API_KEY or use SEARCH_PROVIDER=off")
		}
		settings.SearchKey = firecrawl
	case "deepseek":
		if searchKey == "" {
			searchKey = deepseekKey
		}
		if searchKey == "" {
			return errors.New("DeepSeek search: set DEEPSEEK_SEARCH_API_KEY or DEEPSEEK_API_KEY, or use SEARCH_PROVIDER=off")
		}
		// Older configs may store a gateway's model key in DEEPSEEK_API_KEY.
		address, _ := url.Parse(settings.URL) // validated by configureEndpoint
		if !strings.EqualFold(address.Hostname(), "api.deepseek.com") && searchKey == settings.Key {
			return errors.New("DeepSeek search: use MODEL_API_KEY for your gateway and a separate DeepSeek key in DEEPSEEK_API_KEY or DEEPSEEK_SEARCH_API_KEY")
		}
		settings.SearchKey = searchKey
	default:
		return errors.New("SEARCH_PROVIDER must be off, auto, keyless, firecrawl or deepseek")
	}
	return nil
}

func readPrompt(path string, input io.Reader) (string, error) {
	if path != "" {
		file, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer file.Close()
		input = file
	}
	data, err := io.ReadAll(io.LimitReader(input, metrics.Context+1))
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(data)) == "" {
		return "", errors.New("empty prompt")
	}
	return string(data), nil
}

func (settings *Config) prepareDirectories() error {
	var err error
	settings.Workspace, err = workspacePath(settings.Workspace)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	defaultState := filepath.Join(home, ".gcoder")
	if settings.State == "" {
		settings.State = defaultState
	}
	if !settings.Paid {
		settings.State = filepath.Join(settings.State, "mock")
	}
	settings.State, err = privateDir(settings.Workspace, settings.State)
	if err != nil {
		return err
	}
	settings.LedgerDir = settings.State
	if settings.Paid && (settings.FlashPricing || settings.SearchProvider == "deepseek") {
		// Changing the log directory must not reset the cumulative paid budget.
		settings.LedgerDir, err = privateDir(settings.Workspace, defaultState)
		if err == nil && settings.Respan {
			settings.LedgerDir, err = privateDir(settings.Workspace, filepath.Join(defaultState, "respan"))
		}
	}
	return err
}

func isTerminal(input io.Reader) bool {
	file, ok := input.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// Create only the default workspace. Reject a symlink here: resolving it
// silently could make a bare "harness run" grant access to a different tree.
func workspacePath(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("workspace path must not be empty")
	}
	if path == DefaultWorkspace {
		if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", errors.New("./work must be a directory, not a symlink or file")
		}
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("workspace must be a directory")
	}
	return resolved, nil
}

func privateDir(workspace, path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return "", err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(workspace, path); err == nil && filepath.IsLocal(rel) {
		return "", errors.New("state directory must be outside workspace")
	}
	return path, nil
}

func parseBudget(s string) (int64, error) {
	whole, fraction, _ := strings.Cut(s, ".")
	bad := errors.New("budget must be $0.01 to $5.00 with at most two decimal places")
	if whole == "" || len(fraction) > 2 || strings.Trim(s, "0123456789.") != "" {
		return 0, bad
	}
	cents, err := strconv.Atoi(whole + fraction + strings.Repeat("0", 2-len(fraction)))
	if err != nil || cents < 1 || cents > 500 {
		return 0, bad
	}
	return int64(cents) * (metrics.Dollar / 100), nil
}

// Select one file, not a merged set: a launch-directory config wins over home.
// Never search a separately selected workspace or arbitrary parent directories.
func defaultEnvPath() (string, error) {
	paths := []string{".env"}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".gcoder", ".env"), filepath.Join(home, ".gcoder", "harness.env"))
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return path, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return ".env", nil
}

func envFile(path string) (map[string]string, error) {
	m := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for line := 1; s.Scan(); line++ {
		text := strings.TrimSpace(s.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		k, v, ok := strings.Cut(text, "=")
		if !ok {
			return nil, fmt.Errorf("expected KEY=value in %s line %d", path, line)
		}
		m[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return m, s.Err()
}

// parseMCPSpec parses NAME=COMMAND [ARGS...] with whitespace-split args.
// For quoted or complex arguments use the JSON form of MCP_SERVERS.
func parseMCPSpec(spec string) (MCPServer, error) {
	name, rest, ok := strings.Cut(strings.TrimSpace(spec), "=")
	if !ok || strings.TrimSpace(name) == "" || strings.TrimSpace(rest) == "" {
		return MCPServer{}, errors.New("mcp: expected NAME=COMMAND [ARGS...]")
	}
	fields := strings.Fields(strings.TrimSpace(rest))
	return MCPServer{Name: strings.TrimSpace(name), Command: fields[0], Args: fields[1:]}, nil
}

// parseMCPServers reads the MCP_SERVERS value: a JSON array of server
// objects, a JSON object mapping name to "command args", or a single
// plain NAME=COMMAND value.
func parseMCPServers(raw string) ([]MCPServer, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if raw[0] != '[' && raw[0] != '{' {
		server, err := parseMCPSpec(raw)
		if err != nil {
			return nil, fmt.Errorf("mcp: MCP_SERVERS: %w", err)
		}
		return []MCPServer{server}, nil
	}
	var entries []MCPServer
	if raw[0] == '[' {
		var list []struct {
			Name    string   `json:"name"`
			Command string   `json:"command"`
			Args    []string `json:"args"`
			Env     []string `json:"env"`
		}
		if err := json.Unmarshal([]byte(raw), &list); err != nil {
			return nil, fmt.Errorf("mcp: MCP_SERVERS: %w", err)
		}
		for _, entry := range list {
			if entry.Name == "" || strings.TrimSpace(entry.Command) == "" {
				return nil, errors.New("mcp: MCP_SERVERS: every server needs name and command")
			}
			entries = append(entries, MCPServer{Name: entry.Name, Command: entry.Command, Args: entry.Args, Env: entry.Env})
		}
	} else {
		var object map[string]json.RawMessage
		if err := json.Unmarshal([]byte(raw), &object); err != nil {
			return nil, fmt.Errorf("mcp: MCP_SERVERS: %w", err)
		}
		names := make([]string, 0, len(object))
		for name := range object {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			var text string
			if err := json.Unmarshal(object[name], &text); err == nil {
				server, err := parseMCPSpec(name + "=" + text)
				if err != nil {
					return nil, fmt.Errorf("mcp: MCP_SERVERS %q: %w", name, err)
				}
				entries = append(entries, server)
				continue
			}
			var detailed struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
				Env     []string `json:"env"`
			}
			if err := json.Unmarshal(object[name], &detailed); err != nil || strings.TrimSpace(detailed.Command) == "" {
				return nil, fmt.Errorf("mcp: MCP_SERVERS: server %q needs a command", name)
			}
			entries = append(entries, MCPServer{Name: name, Command: detailed.Command, Args: detailed.Args, Env: detailed.Env})
		}
	}
	return entries, nil
}
