package com.arkgateway.admin.gateway;

import org.springframework.stereotype.Component;

/**
 * Placeholder for Redis Pub/Sub notifications to Gateway config refresh (PLAN Day 14).
 */
@Component
public class GatewayConfigNotifier {

    public void notifyApiKeyChanged(Long apiKeyId) {
        // TODO(Day 14): publish config change event via Redis Pub/Sub for Gateway local cache invalidation.
    }
}
