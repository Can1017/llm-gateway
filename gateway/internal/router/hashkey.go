package router

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
)

const maxHashMaterialBytes = 4096

// ExtractHashKey derives a stable affinity key for consistent-hash routing.
// Strategy A (preferred): SHA256(tenantId:agentId:sessionId) when X-Agent-Id and X-Session-Id are set.
// Strategy B (fallback): SHA256(truncate(systemPrompt,4096) + ":" + truncate(toolsJSON,4096)).
func ExtractHashKey(r *http.Request, body []byte, tenantID int64) string {
	if r != nil {
		agentID := strings.TrimSpace(r.Header.Get("X-Agent-Id"))
		sessionID := strings.TrimSpace(r.Header.Get("X-Session-Id"))
		if agentID != "" && sessionID != "" {
			material := strconv.FormatInt(tenantID, 10) + ":" + agentID + ":" + sessionID
			return sha256Hex(material)
		}
	}

	systemPrompt := extractSystemPromptContent(body)
	toolsJSON := extractToolsJSON(body)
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

func extractSystemPromptContent(body []byte) []byte {
	start := findSystemRoleIndex(body)
	if start < 0 {
		return nil
	}

	window := body[start:]
	if len(window) > 16*1024 {
		window = window[:16*1024]
	}

	contentKey := []byte(`"content"`)
	offset := bytes.Index(window, contentKey)
	if offset < 0 {
		return nil
	}
	return extractJSONValueAfterKey(window[offset+len(contentKey):])
}

func extractJSONValueAfterKey(body []byte) []byte {
	cursor := skipWhitespace(body, 0)
	if cursor >= len(body) || body[cursor] != ':' {
		return nil
	}
	cursor++
	cursor = skipWhitespace(body, cursor)
	return extractJSONValue(body[cursor:])
}

func findSystemRoleIndex(body []byte) int {
	markers := [][]byte{
		[]byte(`"role":"system"`),
		[]byte(`"role": "system"`),
	}
	start := -1
	for _, marker := range markers {
		if idx := bytes.Index(body, marker); idx >= 0 && (start < 0 || idx < start) {
			start = idx
		}
	}
	return start
}

func extractToolsJSON(body []byte) []byte {
	key := []byte(`"tools"`)
	idx := 0
	for {
		rel := bytes.Index(body[idx:], key)
		if rel < 0 {
			return nil
		}
		pos := idx + rel
		cursor := skipJSONKeyPrefix(body, pos, key)
		if cursor >= 0 {
			return extractJSONValue(body[cursor:])
		}
		idx = pos + len(key)
		if idx >= len(body) {
			return nil
		}
	}
}

func skipJSONKeyPrefix(body []byte, keyStart int, key []byte) int {
	cursor := keyStart + len(key)
	cursor = skipWhitespace(body, cursor)
	if cursor >= len(body) || body[cursor] != ':' {
		return -1
	}
	cursor++
	return skipWhitespace(body, cursor)
}

func extractJSONValue(body []byte) []byte {
	cursor := skipWhitespace(body, 0)
	if cursor >= len(body) {
		return nil
	}

	switch body[cursor] {
	case '"':
		return readJSONString(body[cursor:])
	case '[', '{':
		return readBalancedJSONSegment(body[cursor:])
	default:
		return readJSONLiteral(body[cursor:])
	}
}

func skipWhitespace(body []byte, start int) int {
	for start < len(body) {
		switch body[start] {
		case ' ', '\t', '\n', '\r':
			start++
		default:
			return start
		}
	}
	return start
}

func readJSONString(body []byte) []byte {
	if len(body) == 0 || body[0] != '"' {
		return nil
	}

	end := 1
	for end < len(body) {
		if body[end] == '\\' {
			end += 2
			continue
		}
		if body[end] == '"' {
			return body[:end+1]
		}
		end++
	}
	return body
}

func readBalancedJSONSegment(body []byte) []byte {
	if len(body) == 0 {
		return nil
	}

	open := body[0]
	close := byte(']')
	if open == '{' {
		close = '}'
	}

	depth := 0
	inString := false
	escaped := false

	for i := 0; i < len(body); i++ {
		ch := body[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inString = false
			}
			continue
		}

		switch ch {
		case '"':
			inString = true
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return body[:i+1]
			}
		}
	}
	return truncateBytes(body, maxHashMaterialBytes)
}

func readJSONLiteral(body []byte) []byte {
	end := 0
	for end < len(body) {
		switch body[end] {
		case ',', '}', ']', '\n', '\r', '\t', ' ':
			return body[:end]
		default:
			end++
		}
	}
	return body
}
