package config

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gcoder/internal/metrics"
	"gcoder/internal/provider/deepseek"
)

const endpoint = "https://api.deepseek.com"
const DefaultWorkspace = "./work"

type Config struct {
	Workspace       string
	State           string
	LedgerDir       string
	Prompt          string
	Interactive     bool
	CommandTimeout  time.Duration
	AllowedCommands []string

	URL            string
	Key            string
	Model          string
	Effort         string
	MaxTurns       int
	Redactions     []string
	SearchProvider string
	SearchKey      string

	Paid         bool
	FlashPricing bool
	Budget       int64 // billionths of a US dollar
}

// Parse resolves the CLI before opening a workspace or making any requests.
// Priority: explicit flag, process environment, .env, built-in default.
func Parse(args []string, input io.Reader) (Config, error) {
	var settings Config
	if len(args) == 0 || args[0] != "run" {
		return settings, errors.New("usage: harness run [--workspace DIR] [--prompt TEXT | --prompt-file FILE]")
	}
	defaults, err := envFile()
	if err != nil {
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
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	flags.StringVar(&settings.Workspace, "workspace", DefaultWorkspace, "root for file tools")
	flags.StringVar(&settings.State, "state-dir", get("STATE_DIR", ""), "private state outside the workspace")
	flags.StringVar(&settings.Prompt, "prompt", "", "one task (default: terminal conversation or piped stdin)")
	file := flags.String("prompt-file", "", "task file")
	base := strings.TrimRight(get("MODEL_BASE_URL", endpoint), "/")
	flags.StringVar(&settings.URL, "base-url", base, "OpenAI-compatible base URL, including /v1 if required")
	flags.StringVar(&settings.Model, "model", get("MODEL_NAME", deepseek.Model), "chat completion model ID")
	flags.BoolVar(&settings.Paid, "allow-paid", false, "authorize live HTTPS requests for a one-shot task")
	flags.StringVar(&settings.Effort, "thinking", get("THINKING", "auto"), "auto, none, low, high, max")
	turns := flags.String("max-turns", get("MAX_TURNS", "80"), "model call limit")
	timeout := flags.String("command-timeout", get("COMMAND_TIMEOUT", "10m"), "default and maximum timed command duration; background start may request session lifetime")
	flags.Func("allow-command", "preapprove one exact shell command (repeatable)", func(command string) error {
		settings.AllowedCommands = append(settings.AllowedCommands, command)
		return nil
	})
	budget := flags.String("budget-usd", get("BUDGET_USD", "5"), "cumulative USD cap (max 5)")
	if err := flags.Parse(args[1:]); err != nil {
		return settings, err
	}
	if err := settings.selectInput(flags, *file, input); err != nil {
		return settings, err
	}
	settings.Model = strings.TrimSpace(settings.Model)
	if settings.Model == "" || strings.ContainsAny(settings.Model, "\r\n\t") {
		return settings, errors.New("provide a nonempty model ID via MODEL_NAME or --model")
	}
	if _, err := deepseek.NewRequest(settings.Model, settings.Effort, 8192); err != nil {
		return settings, err
	}
	settings.MaxTurns, err = strconv.Atoi(*turns)
	if err != nil || settings.MaxTurns < 1 {
		return settings, errors.New("max-turns must be positive")
	}
	settings.CommandTimeout, err = time.ParseDuration(*timeout)
	if err != nil || settings.CommandTimeout < time.Second {
		return settings, errors.New("command-timeout must be a duration of at least 1s")
	}
	settings.Budget, err = parseBudget(*budget)
	if err != nil {
		return settings, err
	}
	key := strings.TrimSpace(get("MODEL_API_KEY", ""))
	legacyKey := strings.TrimSpace(get("DEEPSEEK_API_KEY", ""))
	firecrawl := strings.TrimSpace(get("FIRECRAWL_API_KEY", ""))
	searchKey := strings.TrimSpace(get("DEEPSEEK_SEARCH_API_KEY", ""))
	settings.Redactions = []string{key, legacyKey, firecrawl, searchKey}
	if err := settings.configureEndpoint(base, key, legacyKey); err != nil {
		return settings, err
	}
	// A loopback model must never be able to trigger a live search.
	if settings.Paid {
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
	err = settings.prepareDirectories()
	return settings, err
}

// Explicit task flags and pipes stay one-shot. Only a bare terminal gets a chat loop.
func (settings *Config) selectInput(flags *flag.FlagSet, file string, input io.Reader) error {
	promptSet, fileSet := false, false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "prompt" {
			promptSet = true
		}
		if f.Name == "prompt-file" {
			fileSet = true
		}
	})
	if flags.NArg() != 0 || (promptSet && fileSet) {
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
	switch settings.SearchProvider {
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
		return errors.New("SEARCH_PROVIDER must be off, firecrawl or deepseek")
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
	return filepath.EvalSymlinks(absolute)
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

func envFile() (map[string]string, error) {
	m := map[string]string{}
	f, err := os.Open(".env")
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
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
			return nil, fmt.Errorf("expected KEY=value in .env line %d", line)
		}
		m[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return m, s.Err()
}
