package service

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// ApplyOpenAIChatCompletionsReasoningSuffix makes model-suffix aliases usable
// by clients that cannot send a separate reasoning effort field. The model is
// left unchanged here so routing and client-facing responses retain the alias;
// the selected upstream model is normalized later in the forwarding path.
func ApplyOpenAIChatCompletionsReasoningSuffix(body []byte) ([]byte, bool) {
	model := gjson.GetBytes(body, "model")
	if !model.Exists() || model.Type != gjson.String {
		return body, false
	}

	_, derivedEffort, ok := splitOpenAICompatReasoningModel(model.String())
	if !ok || derivedEffort == "" {
		return body, false
	}

	path := "reasoning_effort"
	if !gjson.GetBytes(body, "messages").Exists() && gjson.GetBytes(body, "input").Exists() {
		path = "reasoning.effort"
	}
	explicit := gjson.GetBytes(body, path)
	if explicit.Exists() && (explicit.Type != gjson.String || strings.TrimSpace(explicit.String()) != "") {
		return body, false
	}

	updated, err := sjson.SetBytes(body, path, derivedEffort)
	if err != nil {
		return body, false
	}
	return updated, true
}

func isOpenAIGPT6EffortSuffix(suffix string) bool {
	switch suffix {
	case "none", "minimal", "low", "medium", "high", "xhigh", "max":
		return true
	default:
		return false
	}
}

func NormalizeOpenAICompatRequestedModel(model string) string {
	if base := openai.GPT63ModelID(model); base != "" {
		canonical := openai.CanonicalizeOpenAIModelAliasSpelling(model)
		if suffix, ok := strings.CutPrefix(canonical, base+"-"); ok && !isOpenAIGPT6EffortSuffix(suffix) && suffix != "openai-compact" {
			return canonical
		}
		return base
	}
	if base := openai.GPT62ModelID(model); base != "" {
		return base
	}
	if openai.IsGPT61TerraModelSpelling(model) {
		return "gpt-6.1-terra"
	}
	if openai.IsGPT61SolModelSpelling(model) {
		return "gpt-6.1-sol"
	}
	trimmed := strings.TrimSpace(model)
	if trimmed == "" {
		return ""
	}

	normalized, _, ok := splitOpenAICompatReasoningModel(trimmed)
	if !ok || normalized == "" {
		return trimmed
	}
	return normalized
}

func applyOpenAICompatModelNormalization(req *apicompat.AnthropicRequest) {
	if req != nil && (openai.GPT63ModelID(req.Model) != "" || openai.GPT62ModelID(req.Model) != "" || openai.IsGPT61SolModelSpelling(req.Model) || openai.IsGPT61TerraModelSpelling(req.Model)) {
		canonical := openai.CanonicalizeOpenAIModelAliasSpelling(req.Model)
		baseModel := NormalizeOpenAICompatRequestedModel(req.Model)
		if effort, ok := strings.CutPrefix(canonical, baseModel+"-"); ok && isOpenAIGPT6EffortSuffix(effort) {
			req.Model = baseModel
			if req.OutputConfig == nil {
				req.OutputConfig = &apicompat.AnthropicOutputConfig{}
			}
			if req.OutputConfig.Effort == "" {
				req.OutputConfig.Effort = effort
			}
			return
		}
	}

	if req == nil {
		return
	}

	originalModel := strings.TrimSpace(req.Model)
	if originalModel == "" {
		return
	}

	normalizedModel, derivedEffort, hasReasoningSuffix := splitOpenAICompatReasoningModel(originalModel)
	if hasReasoningSuffix && normalizedModel != "" {
		req.Model = normalizedModel
	}

	if req.OutputConfig != nil && strings.TrimSpace(req.OutputConfig.Effort) != "" {
		return
	}

	claudeEffort := openAIReasoningEffortToClaudeOutputEffort(derivedEffort)
	if claudeEffort == "" {
		return
	}

	if req.OutputConfig == nil {
		req.OutputConfig = &apicompat.AnthropicOutputConfig{}
	}
	req.OutputConfig.Effort = claudeEffort
}

const cnDeepSeekV41FlashModel = "cn:deepseek-v4.1-flash"

// Keep the cn: namespace for routing. Only this known alias and its supported
// effort levels are recognized; arbitrary provider model IDs stay untouched.
func splitCNDeepSeekFlashReasoningModel(model string) (base, effort string, ok bool) {
	trimmed := strings.TrimSpace(model)
	separator := strings.LastIndexAny(trimmed, "-_ ")
	if separator < 0 || !strings.EqualFold(trimmed[:separator], cnDeepSeekV41FlashModel) {
		return trimmed, "", false
	}
	effort = strings.ToLower(trimmed[separator+1:])
	switch effort {
	case "low", "high", "max":
		return trimmed[:separator], effort, true
	default:
		return trimmed, "", false
	}
}

func splitOpenAICompatReasoningModel(model string) (normalizedModel string, reasoningEffort string, ok bool) {
	trimmed := strings.TrimSpace(model)
	if trimmed == "" {
		return "", "", false
	}
	if base, effort, ok := splitCNDeepSeekFlashReasoningModel(trimmed); ok {
		return base, effort, true
	}

	modelID := trimmed
	if strings.Contains(modelID, "/") {
		parts := strings.Split(modelID, "/")
		modelID = parts[len(parts)-1]
	}
	modelID = strings.TrimSpace(modelID)
	if !strings.HasPrefix(strings.ToLower(modelID), "gpt-") {
		return trimmed, "", false
	}

	separator := strings.LastIndexAny(modelID, "-_ ")
	if separator < 0 {
		return trimmed, "", false
	}
	base := strings.TrimRight(modelID[:separator], "-_ ")
	last := strings.ToLower(modelID[separator+1:])
	// Accept extra-high/x-high and underscore variants as a single effort.
	if last == "high" {
		if extra := strings.LastIndexAny(base, "-_ "); extra >= 0 {
			prefix := base[extra+1:]
			if strings.EqualFold(prefix, "extra") || strings.EqualFold(prefix, "x") {
				base = strings.TrimRight(base[:extra], "-_ ")
				last = "xhigh"
			}
		}
	}
	switch last {
	case "none", "minimal", "low", "medium", "high", "max":
		reasoningEffort = last
	case "xhigh", "extrahigh":
		reasoningEffort = "xhigh"
	default:
		return trimmed, "", false
	}
	if !strings.HasPrefix(strings.ToLower(base), "gpt-") || len(base) <= len("gpt-") {
		return trimmed, "", false
	}
	// codex-max is a model variant, not an effort suffix. Another suffix
	// after that variant (codex-max-high) can still specify the effort.
	if last == "max" && strings.HasSuffix(strings.ToLower(base), "-codex") {
		return trimmed, "", false
	}

	// Strip first. Never rely on the model catalog or fuzzy family matching
	// to remove the suffix: new models must retain their own base model ID.
	return normalizeOpenAICompatBaseModel(base), reasoningEffort, true
}

// normalizeOpenAICompatBaseModel applies explicit legacy aliases only. Fuzzy
// Codex matching would turn an unlisted GPT-5.x model into an older model.
func normalizeOpenAICompatBaseModel(model string) string {
	canonical := canonicalizeOpenAIModelAliasSpelling(model)
	if mapped := getNormalizedCodexModel(canonical); mapped != "" {
		return mapped
	}
	switch canonical {
	case "gpt-6":
		return "gpt-6-astra"
	case "gpt-5.6":
		return "gpt-5.6-sol"
	case "gpt-5.5-codex":
		return "gpt-5.5"
	default:
		return strings.TrimSpace(model)
	}
}

func openAIReasoningEffortToClaudeOutputEffort(effort string) string {
	switch strings.TrimSpace(effort) {
	case "low", "medium", "high", "max":
		return effort
	case "xhigh":
		return "max"
	default:
		return ""
	}
}

// 协议转换后按最终上游模型恢复客户端显式指定的 max，旧模型继续使用 xhigh。
func openAICompatAnthropicReasoningEffort(req *apicompat.AnthropicRequest, upstreamModel, convertedEffort string) string {
	if convertedEffort == "none" {
		return convertedEffort
	}
	if req == nil || req.OutputConfig == nil || strings.TrimSpace(req.OutputConfig.Effort) == "" {
		// Without a client preference the bridge sends medium. DeepSeek's scale
		// is low/high/max and has no medium, so send DeepSeek's default instead.
		if convertedEffort == "medium" && isDeepSeekCodexModel(upstreamModel) {
			return deepSeekDefaultReasoningEffort
		}
		return convertedEffort
	}
	if !strings.EqualFold(strings.TrimSpace(req.OutputConfig.Effort), "max") {
		return convertedEffort
	}
	if normalized := normalizeOpenAIReasoningEffortForModel(req.OutputConfig.Effort, upstreamModel); normalized != "" {
		return normalized
	}
	return convertedEffort
}
