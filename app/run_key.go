package app

import (
	"bytes"
	"encoding/json"
	"strings"

	"api-z/httpclient"
)

// RunHint carries the identifiers that group multiple requests into one Agent
// run. ThreadID wins over RunID because a thread spans multiple turns.
type RunHint struct {
	RunID              string
	ThreadID           string
	PreviousResponseID string
}

func (h RunHint) Empty() bool {
	return h.RunID == "" && h.ThreadID == "" && h.PreviousResponseID == ""
}

func MergeRunHints(base, next RunHint) RunHint {
	out := base
	if out.RunID == "" {
		out.RunID = next.RunID
	}
	if out.ThreadID == "" {
		out.ThreadID = next.ThreadID
	}
	if out.PreviousResponseID == "" {
		out.PreviousResponseID = next.PreviousResponseID
	}
	return out
}

// RunGroupID is the stable grouping key; an empty result means the request has
// no explicit run identity.
func RunGroupID(h RunHint) string {
	if id := cleanRunID(h.ThreadID); id != "" {
		return "thread:" + id
	}
	if id := cleanRunID(h.RunID); id != "" {
		return "run:" + id
	}
	return ""
}

func RunHintFromMeta(metaJSON string) RunHint {
	var meta struct {
		RunID     string `json:"runId"`
		RunKey    string `json:"runKey"`
		ThreadID  string `json:"threadId"`
		ThreadKey string `json:"threadKey"`
		Previous  string `json:"previousResponseId"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta)
	return RunHint{
		RunID:              firstNonEmpty(meta.RunKey, meta.RunID),
		ThreadID:           firstNonEmpty(meta.ThreadKey, meta.ThreadID),
		PreviousResponseID: meta.Previous,
	}
}

func RunHintFromSpec(spec httpclient.Spec) RunHint {
	var h RunHint
	for _, header := range spec.Headers {
		switch strings.ToLower(strings.TrimSpace(header.Name)) {
		case "x-thread-id", "x-conversation-id", "x-session-id":
			if h.ThreadID == "" {
				h.ThreadID = strings.TrimSpace(header.Value)
			}
		case "x-run-id":
			if h.RunID == "" {
				h.RunID = strings.TrimSpace(header.Value)
			}
		}
	}
	body := bytes.TrimSpace(spec.Body)
	if len(body) == 0 || body[0] != '{' {
		return h
	}
	if !bytes.Contains(body, []byte("thread")) && !bytes.Contains(body, []byte("conversation")) &&
		!bytes.Contains(body, []byte("session")) && !bytes.Contains(body, []byte("previous_response")) {
		return h
	}
	var root map[string]any
	if json.Unmarshal(body, &root) != nil {
		return h
	}
	h.ThreadID = firstNonEmpty(h.ThreadID,
		anyString(root["threadId"]), anyString(root["thread_id"]),
		anyString(root["conversationId"]), anyString(root["conversation_id"]),
		anyString(root["sessionId"]), anyString(root["session_id"]))
	if meta, ok := root["metadata"].(map[string]any); ok {
		h.ThreadID = firstNonEmpty(h.ThreadID,
			anyString(meta["threadId"]), anyString(meta["thread_id"]),
			anyString(meta["conversationId"]), anyString(meta["conversation_id"]),
			anyString(meta["sessionId"]), anyString(meta["session_id"]))
	}
	h.PreviousResponseID = firstNonEmpty(anyString(root["previous_response_id"]), anyString(root["previousResponseId"]))
	return h
}

func RunHintFromAgent(runID, threadID string) RunHint {
	return RunHint{RunID: strings.TrimSpace(runID), ThreadID: strings.TrimSpace(threadID)}
}

func RunDisplayID(groupID string) string {
	if _, id, ok := strings.Cut(groupID, ":"); ok {
		return id
	}
	return groupID
}

func cleanRunID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) > 200 {
		id = id[:200]
	}
	return id
}

func anyString(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return x.String()
	default:
		return ""
	}
}
