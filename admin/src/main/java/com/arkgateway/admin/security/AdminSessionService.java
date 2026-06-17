package com.arkgateway.admin.security;

import com.arkgateway.admin.common.RedisKeyConstants;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;

import java.time.Duration;

@Service
public class AdminSessionService {

    private final StringRedisTemplate stringRedisTemplate;

    public AdminSessionService(StringRedisTemplate stringRedisTemplate) {
        this.stringRedisTemplate = stringRedisTemplate;
    }

    /**
     * Single sign-on: overwrite previous session so only the latest login remains valid.
     */
    public void bindActiveSession(Long adminUserId, String tokenId, Duration ttl) {
        stringRedisTemplate.opsForValue().set(
                RedisKeyConstants.adminSession(adminUserId),
                tokenId,
                ttl
        );
    }

    public boolean isActiveSession(Long adminUserId, String tokenId) {
        String activeTokenId = stringRedisTemplate.opsForValue().get(RedisKeyConstants.adminSession(adminUserId));
        return tokenId != null && tokenId.equals(activeTokenId);
    }

    public void revokeSession(Long adminUserId) {
        stringRedisTemplate.delete(RedisKeyConstants.adminSession(adminUserId));
    }
}
