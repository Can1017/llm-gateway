package com.arkgateway.admin.dto.apikey;

public record CreateApiKeyResult(
        ApiKeyResponse apiKey,
        String plaintextKey
) {
}
