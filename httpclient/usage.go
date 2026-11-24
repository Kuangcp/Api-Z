package httpclient

import "encoding/json"

func (s *AguiState) applyModelLocked(obj map[string]any) {
	if v := str(obj["model"]); v != "" {
		s.model = v
	}
	if msg, ok := obj["message"].(map[string]any); ok {
		if v := str(msg["model"]); v != "" {
			s.model = v
		}
	}
	if resp, ok := obj["response"].(map[string]any); ok {
		if v := str(resp["model"]); v != "" {
			s.model = v
		}
	}
}

// applyUsageLocked folds provider usage objects into the normalized counters.
// It runs for every event because Chat Completions sends usage on a final
// chunk, Responses nests it under response.completed, and Anthropic splits it
// between message_start and message_delta.
func (s *AguiState) applyUsageLocked(obj map[string]any) {
	if u, ok := obj["usage"].(map[string]any); ok {
		s.mergeUsage(u)
	}
	if msg, ok := obj["message"].(map[string]any); ok {
		if u, ok := msg["usage"].(map[string]any); ok {
			s.mergeUsage(u)
		}
	}
	if resp, ok := obj["response"].(map[string]any); ok {
		if u, ok := resp["usage"].(map[string]any); ok {
			s.mergeUsage(u)
		}
	}
}

func (s *AguiState) mergeUsage(u map[string]any) {
	if v, ok := usageInt(u, "prompt_tokens", "input_tokens"); ok {
		// Anthropic reports input_tokens separately from cache read/write;
		// normalize PromptTokens to total input so cost math is consistent
		// with OpenAI, where prompt_tokens already includes cached tokens.
		if cached, ok := usageInt(u, "cache_read_input_tokens"); ok {
			v += cached
		}
		if written, ok := usageInt(u, "cache_creation_input_tokens"); ok {
			v += written
		}
		s.usage.PromptTokens = v
	}
	if v, ok := usageInt(u, "completion_tokens", "output_tokens"); ok {
		s.usage.CompletionTokens = v
	}
	if v, ok := usageInt(u, "total_tokens"); ok {
		s.usage.TotalTokens = v
	} else if s.usage.PromptTokens > 0 || s.usage.CompletionTokens > 0 {
		s.usage.TotalTokens = s.usage.PromptTokens + s.usage.CompletionTokens
	}
	if v, ok := usageInt(u, "cache_read_input_tokens", "cached_tokens", "prompt_cache_hit_tokens"); ok {
		s.usage.CachedTokens = v
	} else if v, ok := usageDetailInt(u, "prompt_tokens_details", "cached_tokens"); ok {
		s.usage.CachedTokens = v
	} else if v, ok := usageDetailInt(u, "input_tokens_details", "cached_tokens"); ok {
		s.usage.CachedTokens = v
	}
	if v, ok := usageDetailInt(u, "completion_tokens_details", "reasoning_tokens"); ok {
		s.usage.ReasoningTokens = v
	} else if v, ok := usageDetailInt(u, "output_tokens_details", "reasoning_tokens"); ok {
		s.usage.ReasoningTokens = v
	}
}

func usageInt(m map[string]any, keys ...string) (int, bool) {
	for _, key := range keys {
		v, ok := m[key]
		if !ok {
			continue
		}
		switch v.(type) {
		case json.Number, float64:
			return intValue(v), true
		}
	}
	return 0, false
}

func usageDetailInt(m map[string]any, objectKey, field string) (int, bool) {
	detail, ok := m[objectKey].(map[string]any)
	if !ok {
		return 0, false
	}
	return usageInt(detail, field)
}
