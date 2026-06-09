package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv                            string
	HTTPAddr                          string
	HTTPRequestTimeout                time.Duration
	OperatorAdminToken                string
	DatabaseURL                       string
	DBMaxConns                        int
	DBMinConns                        int
	LogLevelValue                     string
	ShutdownTimeout                   time.Duration
	EnableBackgroundJobs              bool
	DiscoveryInterval                 time.Duration
	WebDiscoveryInterval              time.Duration
	DiscoveryRunOnStartup             bool
	ScoutRunLimit                     int
	ArchitectRunLimit                 int
	ReviewRunLimit                    int
	CouncilRunLimit                   int
	EngineerDispatchLimit             int
	EngineerSyncLimit                 int
	MemoryEmbedLimit                  int
	MemoryEmbeddingProvider           string
	MemoryEmbeddingModel              string
	MemoryEmbeddingDimensions         int
	MemoryEmbeddingVersion            string
	MemoryEmbeddingTimeout            time.Duration
	StrategicCouncilLimit             int
	DefaultAnalysisProvider           string
	DefaultComputeProvider            string
	AutoLabResearchRoot               string
	AutoLabMCPEnabled                 bool
	AutoLabMCPMountPath               string
	OpencodeBinary                    string
	OpencodeVersionPin                string
	OpencodeServerPort                int
	OpencodeServerHost                string
	OpencodeServerUsername            string
	OpencodeServerPassword            string
	EngineerSessionsEnabled           bool
	EngineerSessionTimeout            time.Duration
	EngineerIterationCap              int
	EngineerTurnsPerIteration         int
	EngineerTokensPerTurn             int
	EngineerTokensPerIteration        int
	EngineerDollarsPerExperimentCents int64
	EngineerDiskSoftQuotaMB           int64
	EngineerDiskHardQuotaMB           int64
	EngineerPlanProvider              string
	EngineerPlanModel                 string
	EngineerBuildProvider             string
	EngineerBuildModel                string
	CriticProvider                    string
	CriticModel                       string
	CriticReviseRateAlert             float64
	OpenAIAPIKey                      string
	OpenAIAPIBaseURL                  string
	OpenAIAnalysisModel               string
	OpenAIAnalysisReasoningEffort     string
	OpenAIScoutReasoningEffort        string
	OpenAIArchitectReasoningEffort    string
	OpenAIReviewerReasoningEffort     string
	OpenAIAnalysisTimeout             time.Duration
	AnthropicAPIKey                   string
	AnthropicAPIBaseURL               string
	AnthropicAnalysisTimeout          time.Duration
	AnthropicCouncilModel             string
	AnthropicCouncilThinkingType      string
	AnthropicCouncilThinkingEffort    string
	AnthropicCouncilThinkingBudget    int
	GeminiAPIKey                      string
	GeminiAPIBaseURL                  string
	GeminiAnalysisTimeout             time.Duration
	GeminiCouncilModel                string
	GeminiCouncilThinkingLevel        string
	GeminiCouncilThinkingBudget       int
	DeepSeekAPIKey                    string
	DeepSeekAPIBaseURL                string
	DeepSeekAnalysisTimeout           time.Duration
	DeepSeekStrategicModel            string
	KimiAPIKey                        string
	KimiAPIBaseURL                    string
	KimiAnalysisTimeout               time.Duration
	KimiStrategicModel                string
	ModalTokenID                      string
	ModalTokenSecret                  string
	ModalEnvironment                  string
	ModalAppName                      string
	ModalBaseImage                    string
	ModalCPU                          float64
	ModalMemoryMiB                    int
	EnableOpenAlexDiscovery           bool
	OpenAlexAPIURL                    string
	OpenAlexHTTPTimeout               time.Duration
	OpenAlexQuery                     string
	OpenAlexMaxResults                int
	EnableSemanticScholarDiscovery    bool
	SemanticScholarAPIURL             string
	SemanticScholarHTTPTimeout        time.Duration
	SemanticScholarQuery              string
	SemanticScholarMaxResults         int
	SemanticScholarAPIKey             string
	EnablePapersWithCodeDiscovery     bool
	PapersWithCodeAPIURL              string
	PapersWithCodeHTTPTimeout         time.Duration
	PapersWithCodeQuery               string
	PapersWithCodeMaxResults          int
	EnableGitHubDiscovery             bool
	GitHubAPIURL                      string
	GitHubHTTPTimeout                 time.Duration
	GitHubQuery                       string
	GitHubMaxResults                  int
	GitHubToken                       string
	EnableHuggingFaceDiscovery        bool
	HuggingFaceAPIURL                 string
	HuggingFaceHTTPTimeout            time.Duration
	HuggingFaceQuery                  string
	HuggingFaceMaxResults             int
	HuggingFaceToken                  string
	EnableReleaseFeedsDiscovery       bool
	ReleaseFeedsHTTPTimeout           time.Duration
	ReleaseFeedsQuery                 string
	ReleaseFeedsMaxResults            int
	EnableWebDiscovery                bool
	WebSearchQuery                    string
	WebSearchMaxResults               int
	EnableSocialNewsDiscovery         bool
	SocialNewsQuery                   string
	SocialNewsMaxResults              int
	DiscoveryTopicShards              []string
	BrowserUsePythonBin               string
	BrowserUseWorkerPath              string
	BrowserUseSearchEngine            string
	BrowserUseAllowlistProfilePath    string
	BrowserUseAuthProfileDir          string
	BrowserUseTaskTimeout             time.Duration
	BrowserUseMaxPagesPerTask         int
	OpenAICouncilPrimaryModel         string
	OpenAICouncilPrimaryReasoning     string
	StrategicCouncilInterval          time.Duration
	StrategicPrimaryAxisWeight        float64
	StrategicDisagreementThreshold    float64
	StrategicMoonshotTargetPct        int
	StrategicCoreTargetPct            int
	StrategicMicroTargetPct           int
	StrategicMinActiveMoonshots       int
	TasteConvergenceInterval          time.Duration
	TasteOutcomeBackfillInterval      time.Duration
	TasteBacktestSampleLimit          int
	TasteHighThreshold                float64
	TasteHighConfidenceThreshold      float64
	TasteOutcomeHighThreshold         float64
	TasteConvergenceWindowDays        int
	TasteConvergenceMinMatches        int
	TasteInternalConsistencyDays      int
	ArxivAPIURL                       string
	ArxivCategories                   []string
	ArxivMaxResults                   int
	ArxivHTTPTimeout                  time.Duration
	PDFHTTPTimeout                    time.Duration
	PDFMaxBytes                       int64
	ArtifactsDir                      string
	WorkspacesDir                     string
	LocalPythonBin                    string
	LocalExecTimeout                  time.Duration
	LocalPromotionMaxRuntime          time.Duration
	LocalPromotionMaxBudgetCents      int64
	LocalCapabilityAutoDetect         bool
	LocalCapabilityAutoDetectSet      bool
	LocalCapabilityMaxCPU             *float64
	LocalCapabilityMaxMemoryMiB       *int
	LocalCapabilityGPUClasses         []string
	LocalCapabilityGPUClassesSet      bool
	LocalCapabilityMaxRuntime         *time.Duration
	LocalCapabilityMaxBudgetCents     *int64
}

func Load() (Config, error) {
	shutdownTimeout, err := time.ParseDuration(envOrDefault("SHUTDOWN_TIMEOUT", "10s"))
	if err != nil {
		return Config{}, fmt.Errorf("parse SHUTDOWN_TIMEOUT: %w", err)
	}

	httpRequestTimeout, err := time.ParseDuration(envOrDefault("HTTP_REQUEST_TIMEOUT", "15m"))
	if err != nil {
		return Config{}, fmt.Errorf("parse HTTP_REQUEST_TIMEOUT: %w", err)
	}

	discoveryInterval, err := time.ParseDuration(envOrDefault("DISCOVERY_INTERVAL", "30m"))
	if err != nil {
		return Config{}, fmt.Errorf("parse DISCOVERY_INTERVAL: %w", err)
	}
	webDiscoveryInterval, err := time.ParseDuration(envOrDefault("WEB_DISCOVERY_INTERVAL", "4h"))
	if err != nil {
		return Config{}, fmt.Errorf("parse WEB_DISCOVERY_INTERVAL: %w", err)
	}

	dbMaxConns, err := parsePositiveInt("DB_MAX_CONNS", 25)
	if err != nil {
		return Config{}, err
	}
	dbMinConns, err := parsePositiveInt("DB_MIN_CONNS", 5)
	if err != nil {
		return Config{}, err
	}
	if dbMinConns > dbMaxConns {
		return Config{}, fmt.Errorf("DB_MIN_CONNS (%d) must be <= DB_MAX_CONNS (%d)", dbMinConns, dbMaxConns)
	}

	scoutRunLimit, err := parsePositiveInt("SCOUT_RUN_LIMIT", 25)
	if err != nil {
		return Config{}, err
	}

	architectRunLimit, err := parsePositiveInt("ARCHITECT_RUN_LIMIT", 10)
	if err != nil {
		return Config{}, err
	}
	reviewRunLimit, err := parsePositiveInt("REVIEW_RUN_LIMIT", 10)
	if err != nil {
		return Config{}, err
	}
	councilRunLimit, err := parsePositiveInt("COUNCIL_RUN_LIMIT", 10)
	if err != nil {
		return Config{}, err
	}
	strategicCouncilLimit, err := parsePositiveInt("STRATEGIC_COUNCIL_LIMIT", 10)
	if err != nil {
		return Config{}, err
	}

	engineerDispatchLimit, err := parsePositiveInt("ENGINEER_DISPATCH_LIMIT", 10)
	if err != nil {
		return Config{}, err
	}

	engineerSyncLimit, err := parsePositiveInt("ENGINEER_SYNC_LIMIT", 25)
	if err != nil {
		return Config{}, err
	}

	opencodeServerPort, err := parseNonNegativeInt("OPENCODE_SERVER_PORT", 4096)
	if err != nil {
		return Config{}, err
	}

	engineerIterationCap, err := parsePositiveInt("ENGINEER_ITERATION_CAP", 4)
	if err != nil {
		return Config{}, err
	}
	engineerTurnsPerIteration, err := parsePositiveInt("ENGINEER_TURNS_PER_ITERATION", 30)
	if err != nil {
		return Config{}, err
	}
	engineerTokensPerTurn, err := parsePositiveInt("ENGINEER_TOKENS_PER_TURN", 20000)
	if err != nil {
		return Config{}, err
	}
	engineerTokensPerIteration, err := parsePositiveInt("ENGINEER_TOKENS_PER_ITERATION", 120000)
	if err != nil {
		return Config{}, err
	}

	memoryEmbedLimit, err := parsePositiveInt("MEMORY_EMBED_LIMIT", 50)
	if err != nil {
		return Config{}, err
	}
	memoryEmbeddingDimensions, err := parsePositiveInt("MEMORY_EMBEDDING_DIMENSIONS", 1536)
	if err != nil {
		return Config{}, err
	}
	memoryEmbeddingTimeout, err := time.ParseDuration(envOrDefault("MEMORY_EMBEDDING_TIMEOUT", "2m"))
	if err != nil {
		return Config{}, fmt.Errorf("parse MEMORY_EMBEDDING_TIMEOUT: %w", err)
	}

	arxivHTTPTimeout, err := time.ParseDuration(envOrDefault("ARXIV_HTTP_TIMEOUT", "20s"))
	if err != nil {
		return Config{}, fmt.Errorf("parse ARXIV_HTTP_TIMEOUT: %w", err)
	}
	openAlexHTTPTimeout, err := time.ParseDuration(envOrDefault("OPENALEX_HTTP_TIMEOUT", "20s"))
	if err != nil {
		return Config{}, fmt.Errorf("parse OPENALEX_HTTP_TIMEOUT: %w", err)
	}
	semanticScholarHTTPTimeout, err := time.ParseDuration(envOrDefault("SEMANTIC_SCHOLAR_HTTP_TIMEOUT", "20s"))
	if err != nil {
		return Config{}, fmt.Errorf("parse SEMANTIC_SCHOLAR_HTTP_TIMEOUT: %w", err)
	}
	papersWithCodeHTTPTimeout, err := time.ParseDuration(envOrDefault("PAPERSWITHCODE_HTTP_TIMEOUT", "20s"))
	if err != nil {
		return Config{}, fmt.Errorf("parse PAPERSWITHCODE_HTTP_TIMEOUT: %w", err)
	}
	gitHubHTTPTimeout, err := time.ParseDuration(envOrDefault("GITHUB_HTTP_TIMEOUT", "20s"))
	if err != nil {
		return Config{}, fmt.Errorf("parse GITHUB_HTTP_TIMEOUT: %w", err)
	}
	huggingFaceHTTPTimeout, err := time.ParseDuration(envOrDefault("HUGGINGFACE_HTTP_TIMEOUT", "20s"))
	if err != nil {
		return Config{}, fmt.Errorf("parse HUGGINGFACE_HTTP_TIMEOUT: %w", err)
	}
	releaseFeedsHTTPTimeout, err := time.ParseDuration(envOrDefault("RELEASEFEEDS_HTTP_TIMEOUT", "20s"))
	if err != nil {
		return Config{}, fmt.Errorf("parse RELEASEFEEDS_HTTP_TIMEOUT: %w", err)
	}

	arxivMaxResults, err := parsePositiveInt("ARXIV_MAX_RESULTS", 10)
	if err != nil {
		return Config{}, err
	}
	openAlexMaxResults, err := parsePositiveInt("OPENALEX_MAX_RESULTS", 10)
	if err != nil {
		return Config{}, err
	}
	semanticScholarMaxResults, err := parsePositiveInt("SEMANTIC_SCHOLAR_MAX_RESULTS", 10)
	if err != nil {
		return Config{}, err
	}
	papersWithCodeMaxResults, err := parsePositiveInt("PAPERSWITHCODE_MAX_RESULTS", 10)
	if err != nil {
		return Config{}, err
	}
	gitHubMaxResults, err := parsePositiveInt("GITHUB_MAX_RESULTS", 10)
	if err != nil {
		return Config{}, err
	}
	huggingFaceMaxResults, err := parsePositiveInt("HUGGINGFACE_MAX_RESULTS", 10)
	if err != nil {
		return Config{}, err
	}
	releaseFeedsMaxResults, err := parsePositiveInt("RELEASEFEEDS_MAX_RESULTS", 10)
	if err != nil {
		return Config{}, err
	}
	webSearchMaxResults, err := parsePositiveInt("WEB_DISCOVERY_MAX_RESULTS", 8)
	if err != nil {
		return Config{}, err
	}
	socialNewsMaxResults, err := parsePositiveInt("SOCIALNEWS_MAX_RESULTS", 8)
	if err != nil {
		return Config{}, err
	}
	browserUseMaxPagesPerTask, err := parsePositiveInt("BROWSER_USE_MAX_PAGES_PER_TASK", 5)
	if err != nil {
		return Config{}, err
	}

	pdfHTTPTimeout, err := time.ParseDuration(envOrDefault("PDF_HTTP_TIMEOUT", "60s"))
	if err != nil {
		return Config{}, fmt.Errorf("parse PDF_HTTP_TIMEOUT: %w", err)
	}

	openAIAnalysisTimeout, err := time.ParseDuration(envOrDefault("OPENAI_ANALYSIS_TIMEOUT", "10m"))
	if err != nil {
		return Config{}, fmt.Errorf("parse OPENAI_ANALYSIS_TIMEOUT: %w", err)
	}
	anthropicAnalysisTimeout, err := time.ParseDuration(envOrDefault("ANTHROPIC_ANALYSIS_TIMEOUT", "10m"))
	if err != nil {
		return Config{}, fmt.Errorf("parse ANTHROPIC_ANALYSIS_TIMEOUT: %w", err)
	}
	geminiAnalysisTimeout, err := time.ParseDuration(envOrDefault("GEMINI_ANALYSIS_TIMEOUT", "10m"))
	if err != nil {
		return Config{}, fmt.Errorf("parse GEMINI_ANALYSIS_TIMEOUT: %w", err)
	}
	deepSeekAnalysisTimeout, err := time.ParseDuration(envOrDefault("DEEPSEEK_ANALYSIS_TIMEOUT", "10m"))
	if err != nil {
		return Config{}, fmt.Errorf("parse DEEPSEEK_ANALYSIS_TIMEOUT: %w", err)
	}
	kimiAnalysisTimeout, err := time.ParseDuration(envOrDefault("KIMI_ANALYSIS_TIMEOUT", "10m"))
	if err != nil {
		return Config{}, fmt.Errorf("parse KIMI_ANALYSIS_TIMEOUT: %w", err)
	}
	engineerSessionTimeout, err := time.ParseDuration(envOrDefault("ENGINEER_SESSION_TIMEOUT", "2h"))
	if err != nil {
		return Config{}, fmt.Errorf("parse ENGINEER_SESSION_TIMEOUT: %w", err)
	}
	browserUseTaskTimeout, err := time.ParseDuration(envOrDefault("BROWSER_USE_TASK_TIMEOUT", "3m"))
	if err != nil {
		return Config{}, fmt.Errorf("parse BROWSER_USE_TASK_TIMEOUT: %w", err)
	}
	strategicCouncilInterval, err := time.ParseDuration(envOrDefault("STRATEGIC_COUNCIL_INTERVAL", "6h"))
	if err != nil {
		return Config{}, fmt.Errorf("parse STRATEGIC_COUNCIL_INTERVAL: %w", err)
	}
	tasteConvergenceInterval, err := time.ParseDuration(envOrDefault("TASTE_CONVERGENCE_INTERVAL", "24h"))
	if err != nil {
		return Config{}, fmt.Errorf("parse TASTE_CONVERGENCE_INTERVAL: %w", err)
	}
	tasteOutcomeBackfillInterval, err := time.ParseDuration(envOrDefault("TASTE_OUTCOME_BACKFILL_INTERVAL", "24h"))
	if err != nil {
		return Config{}, fmt.Errorf("parse TASTE_OUTCOME_BACKFILL_INTERVAL: %w", err)
	}

	openAIAnalysisReasoningEffort, err := parseOpenAIReasoningEffort("OPENAI_ANALYSIS_REASONING_EFFORT", "xhigh")
	if err != nil {
		return Config{}, err
	}
	openAIScoutReasoningEffort, err := parseOpenAIReasoningEffort("OPENAI_SCOUT_REASONING_EFFORT", "medium")
	if err != nil {
		return Config{}, err
	}
	openAIArchitectReasoningEffort, err := parseOpenAIReasoningEffort("OPENAI_ARCHITECT_REASONING_EFFORT", openAIAnalysisReasoningEffort)
	if err != nil {
		return Config{}, err
	}
	openAIReviewerReasoningEffort, err := parseOpenAIReasoningEffort("OPENAI_REVIEWER_REASONING_EFFORT", openAIAnalysisReasoningEffort)
	if err != nil {
		return Config{}, err
	}
	openAICouncilPrimaryReasoning, err := parseOpenAIReasoningEffort("OPENAI_COUNCIL_PRIMARY_REASONING_EFFORT", "high")
	if err != nil {
		return Config{}, err
	}
	anthropicCouncilThinkingBudget, err := parseNonNegativeInt("ANTHROPIC_COUNCIL_THINKING_BUDGET_TOKENS", 0)
	if err != nil {
		return Config{}, err
	}
	geminiCouncilThinkingBudget, err := parseNonNegativeInt("GEMINI_COUNCIL_THINKING_BUDGET", 0)
	if err != nil {
		return Config{}, err
	}
	tasteBacktestSampleLimit, err := parsePositiveInt("TASTE_BACKTEST_SAMPLE_LIMIT", 200)
	if err != nil {
		return Config{}, err
	}
	tasteConvergenceWindowDays, err := parsePositiveInt("TASTE_CONVERGENCE_WINDOW_DAYS", 56)
	if err != nil {
		return Config{}, err
	}
	tasteConvergenceMinMatches, err := parsePositiveInt("TASTE_CONVERGENCE_MIN_MATCHES", 2)
	if err != nil {
		return Config{}, err
	}
	tasteInternalConsistencyDays, err := parsePositiveInt("TASTE_INTERNAL_CONSISTENCY_WINDOW_DAYS", 180)
	if err != nil {
		return Config{}, err
	}

	localExecTimeout, err := time.ParseDuration(envOrDefault("LOCAL_EXEC_TIMEOUT", "45m"))
	if err != nil {
		return Config{}, fmt.Errorf("parse LOCAL_EXEC_TIMEOUT: %w", err)
	}

	localPromotionMaxRuntime, err := time.ParseDuration(envOrDefault("LOCAL_PROMOTION_MAX_RUNTIME", "30m"))
	if err != nil {
		return Config{}, fmt.Errorf("parse LOCAL_PROMOTION_MAX_RUNTIME: %w", err)
	}
	localCapabilityMaxRuntime, localCapabilityMaxRuntimeSet, err := parseOptionalDuration("LOCAL_CAPABILITY_MAX_RUNTIME")
	if err != nil {
		return Config{}, err
	}

	pdfMaxBytes, err := parsePositiveInt64("PDF_MAX_BYTES", 50*1024*1024)
	if err != nil {
		return Config{}, err
	}

	localPromotionMaxBudgetCents, err := parsePositiveInt64("LOCAL_PROMOTION_MAX_BUDGET_CENTS", 2500)
	if err != nil {
		return Config{}, err
	}
	engineerDollarsPerExperimentCents, err := parsePositiveInt64("ENGINEER_DOLLARS_PER_EXPERIMENT_CENTS", 2500)
	if err != nil {
		return Config{}, err
	}
	engineerDiskSoftQuotaMB, err := parsePositiveInt64("ENGINEER_DISK_SOFT_QUOTA_MB", 10240)
	if err != nil {
		return Config{}, err
	}
	engineerDiskHardQuotaMB, err := parsePositiveInt64("ENGINEER_DISK_HARD_QUOTA_MB", 20480)
	if err != nil {
		return Config{}, err
	}
	localCapabilityMaxBudgetCents, localCapabilityMaxBudgetCentsSet, err := parseOptionalPositiveInt64("LOCAL_CAPABILITY_MAX_BUDGET_CENTS")
	if err != nil {
		return Config{}, err
	}

	modalMemoryMiB, err := parsePositiveInt("MODAL_MEMORY_MIB", 4096)
	if err != nil {
		return Config{}, err
	}

	modalCPU, err := parsePositiveFloat64("MODAL_CPU", 2)
	if err != nil {
		return Config{}, err
	}
	localCapabilityMaxCPU, localCapabilityMaxCPUSet, err := parseOptionalPositiveFloat64("LOCAL_CAPABILITY_MAX_CPU")
	if err != nil {
		return Config{}, err
	}
	localCapabilityMaxMemoryMiB, localCapabilityMaxMemoryMiBSet, err := parseOptionalPositiveInt("LOCAL_CAPABILITY_MAX_MEMORY_MIB")
	if err != nil {
		return Config{}, err
	}
	tasteHighThreshold, err := parsePositiveFloat64("TASTE_HIGH_THRESHOLD", 70)
	if err != nil {
		return Config{}, err
	}
	tasteHighConfidenceThreshold, err := parsePositiveFloat64("TASTE_HIGH_CONFIDENCE_THRESHOLD", 60)
	if err != nil {
		return Config{}, err
	}
	tasteOutcomeHighThreshold, err := parsePositiveFloat64("TASTE_OUTCOME_HIGH_THRESHOLD", 0.65)
	if err != nil {
		return Config{}, err
	}
	strategicPrimaryAxisWeight, err := parsePositiveFloat64("STRATEGIC_PRIMARY_AXIS_WEIGHT", 2)
	if err != nil {
		return Config{}, err
	}
	strategicDisagreementThreshold, err := parsePositiveFloat64("STRATEGIC_DISAGREEMENT_THRESHOLD", 25)
	if err != nil {
		return Config{}, err
	}
	criticReviseRateAlert, err := parsePositiveFloat64("CRITIC_REVISE_RATE_ALERT", 0.3)
	if err != nil {
		return Config{}, err
	}
	strategicMoonshotTargetPct, err := parsePositiveInt("STRATEGIC_MOONSHOT_TARGET_PCT", 15)
	if err != nil {
		return Config{}, err
	}
	strategicCoreTargetPct, err := parsePositiveInt("STRATEGIC_CORE_TARGET_PCT", 65)
	if err != nil {
		return Config{}, err
	}
	strategicMicroTargetPct, err := parsePositiveInt("STRATEGIC_MICRO_TARGET_PCT", 20)
	if err != nil {
		return Config{}, err
	}
	strategicMinActiveMoonshots, err := parsePositiveInt("STRATEGIC_MIN_ACTIVE_MOONSHOTS", 1)
	if err != nil {
		return Config{}, err
	}

	localCapabilityGPUClasses, localCapabilityGPUClassesSet := parseOptionalCSV("LOCAL_CAPABILITY_GPU_CLASSES")
	localCapabilityAutoDetect, localCapabilityAutoDetectSet, err := parseOptionalBool("LOCAL_CAPABILITY_AUTO_DETECT")
	if err != nil {
		return Config{}, err
	}

	autoLabResearchRoot := envOrDefault("AUTOLAB_RESEARCH_ROOT", os.ExpandEnv("$HOME/research/autolab"))
	autoLabMCPEnabled := parseBool("AUTOLAB_MCP_ENABLED", true)
	autoLabMCPMountPath := envOrDefault("AUTOLAB_MCP_MOUNT_PATH", "/api/v1/mcp/engineer")
	opencodeBinary := envOrDefault("OPENCODE_BINARY", "opencode")
	opencodeVersionPin := envOrDefault("OPENCODE_VERSION_PIN", "v1.4.11")
	opencodeServerHost := envOrDefault("OPENCODE_SERVER_HOST", "127.0.0.1")
	opencodeServerUsername := envOrDefault("OPENCODE_SERVER_USERNAME", "autolab")
	opencodeServerPassword := strings.TrimSpace(os.Getenv("OPENCODE_SERVER_PASSWORD"))
	engineerSessionsEnabled := parseBool("ENGINEER_SESSIONS_ENABLED", true)
	engineerPlanProvider := envOrDefault("ENGINEER_PLAN_PROVIDER", "anthropic")
	engineerPlanModel := envOrDefault("ENGINEER_PLAN_MODEL", "claude-haiku-4-5-20251001")
	engineerBuildProvider := envOrDefault("ENGINEER_BUILD_PROVIDER", "anthropic")
	engineerBuildModel := envOrDefault("ENGINEER_BUILD_MODEL", "claude-sonnet-4-6")
	criticProvider := envOrDefault("CRITIC_PROVIDER", "anthropic")
	criticModel := envOrDefault("CRITIC_MODEL", "claude-sonnet-4-6")

	return Config{
		AppEnv:                            envOrDefault("APP_ENV", "development"),
		HTTPAddr:                          envOrDefault("HTTP_ADDR", ":8080"),
		HTTPRequestTimeout:                httpRequestTimeout,
		OperatorAdminToken:                strings.TrimSpace(os.Getenv("OPERATOR_ADMIN_TOKEN")),
		DatabaseURL:                       strings.TrimSpace(os.Getenv("DATABASE_URL")),
		DBMaxConns:                        dbMaxConns,
		DBMinConns:                        dbMinConns,
		LogLevelValue:                     envOrDefault("LOG_LEVEL", "info"),
		ShutdownTimeout:                   shutdownTimeout,
		EnableBackgroundJobs:              parseBool("ENABLE_BACKGROUND_JOBS", true),
		DiscoveryInterval:                 discoveryInterval,
		WebDiscoveryInterval:              webDiscoveryInterval,
		DiscoveryRunOnStartup:             parseBool("DISCOVERY_RUN_ON_STARTUP", true),
		ScoutRunLimit:                     scoutRunLimit,
		ArchitectRunLimit:                 architectRunLimit,
		ReviewRunLimit:                    reviewRunLimit,
		CouncilRunLimit:                   councilRunLimit,
		StrategicCouncilLimit:             strategicCouncilLimit,
		EngineerDispatchLimit:             engineerDispatchLimit,
		EngineerSyncLimit:                 engineerSyncLimit,
		MemoryEmbedLimit:                  memoryEmbedLimit,
		MemoryEmbeddingProvider:           envOrDefault("MEMORY_EMBEDDING_PROVIDER", "gemini"),
		MemoryEmbeddingModel:              envOrDefault("MEMORY_EMBEDDING_MODEL", "gemini-embeddings-2"),
		MemoryEmbeddingDimensions:         memoryEmbeddingDimensions,
		MemoryEmbeddingVersion:            envOrDefault("MEMORY_EMBEDDING_VERSION", "text-chunk-v1"),
		MemoryEmbeddingTimeout:            memoryEmbeddingTimeout,
		DefaultAnalysisProvider:           envOrDefault("DEFAULT_ANALYSIS_PROVIDER", "mock"),
		DefaultComputeProvider:            envOrDefault("DEFAULT_COMPUTE_PROVIDER", "mock"),
		AutoLabResearchRoot:               autoLabResearchRoot,
		AutoLabMCPEnabled:                 autoLabMCPEnabled,
		AutoLabMCPMountPath:               autoLabMCPMountPath,
		OpencodeBinary:                    opencodeBinary,
		OpencodeVersionPin:                opencodeVersionPin,
		OpencodeServerPort:                opencodeServerPort,
		OpencodeServerHost:                opencodeServerHost,
		OpencodeServerUsername:            opencodeServerUsername,
		OpencodeServerPassword:            opencodeServerPassword,
		EngineerSessionsEnabled:           engineerSessionsEnabled,
		EngineerSessionTimeout:            engineerSessionTimeout,
		EngineerIterationCap:              engineerIterationCap,
		EngineerTurnsPerIteration:         engineerTurnsPerIteration,
		EngineerTokensPerTurn:             engineerTokensPerTurn,
		EngineerTokensPerIteration:        engineerTokensPerIteration,
		EngineerDollarsPerExperimentCents: engineerDollarsPerExperimentCents,
		EngineerDiskSoftQuotaMB:           engineerDiskSoftQuotaMB,
		EngineerDiskHardQuotaMB:           engineerDiskHardQuotaMB,
		EngineerPlanProvider:              engineerPlanProvider,
		EngineerPlanModel:                 engineerPlanModel,
		EngineerBuildProvider:             engineerBuildProvider,
		EngineerBuildModel:                engineerBuildModel,
		CriticProvider:                    criticProvider,
		CriticModel:                       criticModel,
		CriticReviseRateAlert:             criticReviseRateAlert,
		OpenAIAPIKey:                      strings.TrimSpace(os.Getenv("OPENAI_API_KEY")),
		OpenAIAPIBaseURL:                  envOrDefault("OPENAI_API_BASE_URL", "https://api.openai.com/v1"),
		OpenAIAnalysisModel:               envOrDefault("OPENAI_ANALYSIS_MODEL", "gpt-5.4"),
		OpenAIAnalysisReasoningEffort:     openAIAnalysisReasoningEffort,
		OpenAIScoutReasoningEffort:        openAIScoutReasoningEffort,
		OpenAIArchitectReasoningEffort:    openAIArchitectReasoningEffort,
		OpenAIReviewerReasoningEffort:     openAIReviewerReasoningEffort,
		OpenAIAnalysisTimeout:             openAIAnalysisTimeout,
		AnthropicAPIKey:                   strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")),
		AnthropicAPIBaseURL:               envOrDefault("ANTHROPIC_API_BASE_URL", "https://api.anthropic.com/v1"),
		AnthropicAnalysisTimeout:          anthropicAnalysisTimeout,
		AnthropicCouncilModel:             envOrDefault("ANTHROPIC_COUNCIL_MODEL", "claude-sonnet-4-5"),
		AnthropicCouncilThinkingType:      envOrDefault("ANTHROPIC_COUNCIL_THINKING_TYPE", "adaptive"),
		AnthropicCouncilThinkingEffort:    strings.ToLower(strings.TrimSpace(os.Getenv("ANTHROPIC_COUNCIL_THINKING_EFFORT"))),
		AnthropicCouncilThinkingBudget:    anthropicCouncilThinkingBudget,
		GeminiAPIKey:                      strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		GeminiAPIBaseURL:                  envOrDefault("GEMINI_API_BASE_URL", "https://generativelanguage.googleapis.com/v1beta"),
		GeminiAnalysisTimeout:             geminiAnalysisTimeout,
		GeminiCouncilModel:                envOrDefault("GEMINI_COUNCIL_MODEL", "gemini-2.5-pro"),
		GeminiCouncilThinkingLevel:        strings.ToLower(strings.TrimSpace(os.Getenv("GEMINI_COUNCIL_THINKING_LEVEL"))),
		GeminiCouncilThinkingBudget:       geminiCouncilThinkingBudget,
		DeepSeekAPIKey:                    strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY")),
		DeepSeekAPIBaseURL:                envOrAliasDefault([]string{"DEEPSEEK_API_BASE_URL"}, "https://api.deepseek.com"),
		DeepSeekAnalysisTimeout:           deepSeekAnalysisTimeout,
		DeepSeekStrategicModel:            envOrDefault("DEEPSEEK_STRATEGIC_MODEL", "deepseek-reasoner"),
		KimiAPIKey:                        strings.TrimSpace(envOrAliasDefault([]string{"MOONSHOT_API_KEY", "KIMI_API_KEY"}, "")),
		KimiAPIBaseURL:                    envOrAliasDefault([]string{"MOONSHOT_API_BASE_URL", "KIMI_API_BASE_URL"}, "https://api.moonshot.ai/v1"),
		KimiAnalysisTimeout:               kimiAnalysisTimeout,
		KimiStrategicModel:                envOrAliasDefault([]string{"MOONSHOT_STRATEGIC_MODEL", "KIMI_STRATEGIC_MODEL"}, "kimi-k2.5"),
		ModalTokenID:                      strings.TrimSpace(os.Getenv("MODAL_TOKEN_ID")),
		ModalTokenSecret:                  strings.TrimSpace(os.Getenv("MODAL_TOKEN_SECRET")),
		ModalEnvironment:                  strings.TrimSpace(os.Getenv("MODAL_ENVIRONMENT")),
		ModalAppName:                      envOrDefault("MODAL_APP_NAME", "autolab-engineer"),
		ModalBaseImage:                    envOrDefault("MODAL_BASE_IMAGE", "python:3.11-slim"),
		ModalCPU:                          modalCPU,
		ModalMemoryMiB:                    modalMemoryMiB,
		EnableOpenAlexDiscovery:           parseBool("ENABLE_OPENALEX_DISCOVERY", false),
		OpenAlexAPIURL:                    envOrDefault("OPENALEX_API_URL", "https://api.openalex.org/works"),
		OpenAlexHTTPTimeout:               openAlexHTTPTimeout,
		OpenAlexQuery:                     envOrDefault("OPENALEX_QUERY", "artificial intelligence machine learning language model agents multimodal"),
		OpenAlexMaxResults:                openAlexMaxResults,
		EnableSemanticScholarDiscovery:    parseBool("ENABLE_SEMANTIC_SCHOLAR_DISCOVERY", false),
		SemanticScholarAPIURL:             envOrDefault("SEMANTIC_SCHOLAR_API_URL", "https://api.semanticscholar.org/graph/v1/paper/search/bulk"),
		SemanticScholarHTTPTimeout:        semanticScholarHTTPTimeout,
		SemanticScholarQuery:              envOrDefault("SEMANTIC_SCHOLAR_QUERY", "artificial intelligence machine learning language model agents multimodal"),
		SemanticScholarMaxResults:         semanticScholarMaxResults,
		SemanticScholarAPIKey:             strings.TrimSpace(os.Getenv("SEMANTIC_SCHOLAR_API_KEY")),
		EnablePapersWithCodeDiscovery:     parseBool("ENABLE_PAPERSWITHCODE_DISCOVERY", false),
		PapersWithCodeAPIURL:              envOrDefault("PAPERSWITHCODE_API_URL", "https://huggingface.co/papers/trending"),
		PapersWithCodeHTTPTimeout:         papersWithCodeHTTPTimeout,
		PapersWithCodeQuery:               envOrDefault("PAPERSWITHCODE_QUERY", "benchmark leaderboard sota evaluation"),
		PapersWithCodeMaxResults:          papersWithCodeMaxResults,
		EnableGitHubDiscovery:             parseBool("ENABLE_GITHUB_DISCOVERY", false),
		GitHubAPIURL:                      envOrDefault("GITHUB_API_URL", "https://api.github.com/search/repositories"),
		GitHubHTTPTimeout:                 gitHubHTTPTimeout,
		GitHubQuery:                       envOrDefault("GITHUB_QUERY", "llm agents"),
		GitHubMaxResults:                  gitHubMaxResults,
		GitHubToken:                       strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
		EnableHuggingFaceDiscovery:        parseBool("ENABLE_HUGGINGFACE_DISCOVERY", false),
		HuggingFaceAPIURL:                 envOrDefault("HUGGINGFACE_API_URL", "https://huggingface.co/api/models"),
		HuggingFaceHTTPTimeout:            huggingFaceHTTPTimeout,
		HuggingFaceQuery:                  envOrDefault("HUGGINGFACE_QUERY", "agent"),
		HuggingFaceMaxResults:             huggingFaceMaxResults,
		HuggingFaceToken:                  strings.TrimSpace(os.Getenv("HUGGINGFACE_TOKEN")),
		EnableReleaseFeedsDiscovery:       parseBool("ENABLE_RELEASEFEEDS_DISCOVERY", false),
		ReleaseFeedsHTTPTimeout:           releaseFeedsHTTPTimeout,
		ReleaseFeedsQuery:                 envOrDefault("RELEASEFEEDS_QUERY", "model release benchmark evaluation launch"),
		ReleaseFeedsMaxResults:            releaseFeedsMaxResults,
		EnableWebDiscovery:                parseBool("ENABLE_WEB_DISCOVERY", false),
		WebSearchQuery:                    envOrDefault("WEB_DISCOVERY_QUERY", "latest ai research releases benchmarks model announcements"),
		WebSearchMaxResults:               webSearchMaxResults,
		EnableSocialNewsDiscovery:         parseBool("ENABLE_SOCIALNEWS_DISCOVERY", false),
		SocialNewsQuery:                   envOrDefault("SOCIALNEWS_QUERY", "latest ai release benchmark discussion"),
		SocialNewsMaxResults:              socialNewsMaxResults,
		DiscoveryTopicShards:              parseCSV(envOrDefault("DISCOVERY_TOPIC_SHARDS", "agents,foundation_models,multimodal,ml_systems,open_source_repos,model_releases")),
		BrowserUsePythonBin:               envOrDefault("BROWSER_USE_PYTHON_BIN", "python3"),
		BrowserUseWorkerPath:              envOrDefault("BROWSER_USE_WORKER_PATH", "workers/browser_use_scout/worker.py"),
		BrowserUseSearchEngine:            envOrDefault("BROWSER_USE_SEARCH_ENGINE", "DuckDuckGo"),
		BrowserUseAllowlistProfilePath:    envOrDefault("BROWSER_USE_ALLOWLIST_PROFILE_PATH", "workers/browser_use_scout/allowlists/default.json"),
		BrowserUseAuthProfileDir:          envOrDefault("BROWSER_USE_AUTH_PROFILE_DIR", ".data/browser_profiles"),
		BrowserUseTaskTimeout:             browserUseTaskTimeout,
		BrowserUseMaxPagesPerTask:         browserUseMaxPagesPerTask,
		OpenAICouncilPrimaryModel:         envOrDefault("OPENAI_COUNCIL_PRIMARY_MODEL", envOrDefault("OPENAI_ANALYSIS_MODEL", "gpt-5.4")),
		OpenAICouncilPrimaryReasoning:     openAICouncilPrimaryReasoning,
		StrategicCouncilInterval:          strategicCouncilInterval,
		StrategicPrimaryAxisWeight:        strategicPrimaryAxisWeight,
		StrategicDisagreementThreshold:    strategicDisagreementThreshold,
		StrategicMoonshotTargetPct:        strategicMoonshotTargetPct,
		StrategicCoreTargetPct:            strategicCoreTargetPct,
		StrategicMicroTargetPct:           strategicMicroTargetPct,
		StrategicMinActiveMoonshots:       strategicMinActiveMoonshots,
		TasteConvergenceInterval:          tasteConvergenceInterval,
		TasteOutcomeBackfillInterval:      tasteOutcomeBackfillInterval,
		TasteBacktestSampleLimit:          tasteBacktestSampleLimit,
		TasteHighThreshold:                tasteHighThreshold,
		TasteHighConfidenceThreshold:      tasteHighConfidenceThreshold,
		TasteOutcomeHighThreshold:         tasteOutcomeHighThreshold,
		TasteConvergenceWindowDays:        tasteConvergenceWindowDays,
		TasteConvergenceMinMatches:        tasteConvergenceMinMatches,
		TasteInternalConsistencyDays:      tasteInternalConsistencyDays,
		ArxivAPIURL:                       envOrDefault("ARXIV_API_URL", "https://export.arxiv.org/api/query"),
		ArxivCategories:                   parseCSV(envOrDefault("ARXIV_CATEGORIES", "cs.AI,cs.LG,cs.CL,stat.ML")),
		ArxivMaxResults:                   arxivMaxResults,
		ArxivHTTPTimeout:                  arxivHTTPTimeout,
		PDFHTTPTimeout:                    pdfHTTPTimeout,
		PDFMaxBytes:                       pdfMaxBytes,
		ArtifactsDir:                      envOrDefault("ARTIFACTS_DIR", ".data/artifacts"),
		WorkspacesDir:                     envOrDefault("WORKSPACES_DIR", ".data/workspaces"),
		LocalPythonBin:                    envOrDefault("LOCAL_PYTHON_BIN", "python3"),
		LocalExecTimeout:                  localExecTimeout,
		LocalPromotionMaxRuntime:          localPromotionMaxRuntime,
		LocalPromotionMaxBudgetCents:      localPromotionMaxBudgetCents,
		LocalCapabilityAutoDetect:         boolOrDefault(localCapabilityAutoDetect, localCapabilityAutoDetectSet, true),
		LocalCapabilityAutoDetectSet:      localCapabilityAutoDetectSet,
		LocalCapabilityMaxCPU:             optionalFloat64Ptr(localCapabilityMaxCPU, localCapabilityMaxCPUSet),
		LocalCapabilityMaxMemoryMiB:       optionalIntPtr(localCapabilityMaxMemoryMiB, localCapabilityMaxMemoryMiBSet),
		LocalCapabilityGPUClasses:         localCapabilityGPUClasses,
		LocalCapabilityGPUClassesSet:      localCapabilityGPUClassesSet,
		LocalCapabilityMaxRuntime:         optionalDurationPtr(localCapabilityMaxRuntime, localCapabilityMaxRuntimeSet),
		LocalCapabilityMaxBudgetCents:     optionalInt64Ptr(localCapabilityMaxBudgetCents, localCapabilityMaxBudgetCentsSet),
	}, nil
}

func (c Config) LogLevel() slog.Level {
	switch strings.ToLower(strings.TrimSpace(c.LogLevelValue)) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func envOrDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	return value
}

func envOrAliasDefault(keys []string, fallback string) string {
	for _, key := range keys {
		value := strings.TrimSpace(os.Getenv(key))
		if value != "" {
			return value
		}
	}

	return fallback
}

func parseCSV(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}

	return out
}

func parsePositiveInt(key string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("%s must be positive", key)
	}

	return parsed, nil
}

func parseOptionalPositiveInt(key string) (int, bool, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return 0, false, nil
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0, true, fmt.Errorf("parse %s: %w", key, err)
	}
	if parsed <= 0 {
		return 0, true, fmt.Errorf("%s must be positive", key)
	}
	return parsed, true, nil
}

func parseNonNegativeInt(key string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	if parsed < 0 {
		return 0, fmt.Errorf("%s must be non-negative", key)
	}

	return parsed, nil
}

func parsePositiveInt64(key string, fallback int64) (int64, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("%s must be positive", key)
	}

	return parsed, nil
}

func parseOptionalPositiveInt64(key string) (int64, bool, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return 0, false, nil
	}
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0, true, fmt.Errorf("parse %s: %w", key, err)
	}
	if parsed <= 0 {
		return 0, true, fmt.Errorf("%s must be positive", key)
	}
	return parsed, true, nil
}

func parsePositiveFloat64(key string, fallback float64) (float64, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("%s must be positive", key)
	}

	return parsed, nil
}

func parseOptionalPositiveFloat64(key string) (float64, bool, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return 0, false, nil
	}
	parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return 0, true, fmt.Errorf("parse %s: %w", key, err)
	}
	if parsed <= 0 {
		return 0, true, fmt.Errorf("%s must be positive", key)
	}
	return parsed, true, nil
}

func parseOptionalDuration(key string) (time.Duration, bool, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return 0, false, nil
	}
	parsed, err := time.ParseDuration(strings.TrimSpace(value))
	if err != nil {
		return 0, true, fmt.Errorf("parse %s: %w", key, err)
	}
	if parsed <= 0 {
		return 0, true, fmt.Errorf("%s must be positive", key)
	}
	return parsed, true, nil
}

func parseOpenAIReasoningEffort(key, fallback string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if value == "" {
		value = fallback
	}

	switch value {
	case "none", "low", "medium", "high", "xhigh":
		return value, nil
	default:
		return "", fmt.Errorf("%s must be one of none, low, medium, high, or xhigh", key)
	}
}

func parseBool(key string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	switch strings.ToLower(value) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func parseOptionalBool(key string) (bool, bool, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return false, false, nil
	}

	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true, true, nil
	case "0", "false", "no", "off":
		return false, true, nil
	default:
		return false, true, fmt.Errorf("%s must be a boolean", key)
	}
}

func parseOptionalCSV(key string) ([]string, bool) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return nil, false
	}
	return parseCSV(value), true
}

func optionalFloat64Ptr(value float64, ok bool) *float64 {
	if !ok {
		return nil
	}
	return &value
}

func optionalIntPtr(value int, ok bool) *int {
	if !ok {
		return nil
	}
	return &value
}

func optionalInt64Ptr(value int64, ok bool) *int64 {
	if !ok {
		return nil
	}
	return &value
}

func optionalDurationPtr(value time.Duration, ok bool) *time.Duration {
	if !ok {
		return nil
	}
	return &value
}

func boolOrDefault(value bool, ok bool, fallback bool) bool {
	if !ok {
		return fallback
	}
	return value
}
