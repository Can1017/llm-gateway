package router

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

const maxHashMaterialBytes = 4096

// ExtractHashKey derives a stable affinity key for consistent-hash routing.
// Strategy A (preferred): SHA256(tenantId:agentId:sessionId) when X-Agent-Id and X-Session-Id are set.
// Strategy B (fallback): SHA256(truncate(systemPrompt,4096) + ":" + truncate(toolsJSON,4096)).
func ExtractHashKey(r *http.Request, body []byte, tenantID int64) string {
	var request struct {
		Messages []json.RawMessage `json:"messages"`
		Tools    json.RawMessage   `json:"tools"`
	}
	_ = json.Unmarshal(body, &request)
	return AffinityKey(r, request.Messages, request.Tools, tenantID)
}

// AffinityKey reuses the parsed request and returns "" if no stable prefix exists.
func AffinityKey(r *http.Request, messages []json.RawMessage, toolsJSON json.RawMessage, tenantID int64) string {
	if r != nil {
		agentID := strings.TrimSpace(r.Header.Get("X-Agent-Id"))
		sessionID := strings.TrimSpace(r.Header.Get("X-Session-Id"))
		if agentID != "" && sessionID != "" {
			material := strconv.FormatInt(tenantID, 10) + ":" + agentID + ":" + sessionID
			return sha256Hex(material)
		}
	}

	systemPrompt := firstSystemContent(messages)
	if bytes.Equal(toolsJSON, []byte("null")) || bytes.Equal(toolsJSON, []byte("[]")) {
		toolsJSON = nil
	}
	if len(systemPrompt) == 0 && len(toolsJSON) == 0 {
		return ""
	}
	material := string(truncateBytes(systemPrompt, maxHashMaterialBytes)) + ":" +
		string(truncateBytes(toolsJSON, maxHashMaterialBytes))
	return sha256Hex(material)
}

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func truncateBytes(value []byte, limit int) []byte {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

func firstSystemContent(messages []json.RawMessage) []byte {
	for _, raw := range messages {
		var message struct {
			Role string `json:"role"`
		}
		if json.Unmarshal(raw, &message) != nil || message.Role != "system" {
			continue
		}
		var system struct {
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(raw, &system) != nil || bytes.Equal(system.Content, []byte("null")) || bytes.Equal(system.Content, []byte(`""`)) {
			return nil
		}
		return system.Content
	}
	return nil
}
