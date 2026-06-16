package com.arkgateway.admin.security;

import com.arkgateway.admin.config.JwtProperties;
import com.arkgateway.admin.entity.AdminUser;
import com.arkgateway.admin.exception.AdminException;
import io.jsonwebtoken.Claims;
import io.jsonwebtoken.Jwts;
import io.jsonwebtoken.security.Keys;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Component;

import javax.crypto.SecretKey;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.Date;
import java.util.UUID;

@Component
public class JwtTokenProvider {

    private static final String CLAIM_USERNAME = "username";
    private static final String CLAIM_ROLE = "role";
    private static final String CLAIM_TENANT_ID = "tenantId";

    private final JwtProperties jwtProperties;
    private final SecretKey secretKey;

    public JwtTokenProvider(JwtProperties jwtProperties) {
        this.jwtProperties = jwtProperties;
        this.secretKey = Keys.hmacShaKeyFor(jwtProperties.getSecret().getBytes(StandardCharsets.UTF_8));
    }

    public TokenIssueResult issueToken(AdminUser adminUser) {
        String tokenId = UUID.randomUUID().toString().replace("-", "");
        Instant now = Instant.now();
        Instant expiresAt = now.plusSeconds(jwtProperties.getExpirationSeconds());

        String token = Jwts.builder()
                .id(tokenId)
                .subject(String.valueOf(adminUser.getId()))
                .claim(CLAIM_USERNAME, adminUser.getUsername())
                .claim(CLAIM_ROLE, adminUser.getRole())
                .claim(CLAIM_TENANT_ID, adminUser.getTenantId())
                .issuedAt(Date.from(now))
                .expiration(Date.from(expiresAt))
                .signWith(secretKey)
                .compact();

        return new TokenIssueResult(token, tokenId, jwtProperties.getExpirationSeconds());
    }

    public ParsedAdminToken parseToken(String token) {
        try {
            Claims claims = Jwts.parser()
                    .verifyWith(secretKey)
                    .build()
                    .parseSignedClaims(token)
                    .getPayload();

            Long adminUserId = Long.valueOf(claims.getSubject());
            String username = claims.get(CLAIM_USERNAME, String.class);
            String role = claims.get(CLAIM_ROLE, String.class);
            Long tenantId = claims.get(CLAIM_TENANT_ID, Long.class);
            String tokenId = claims.getId();

            return new ParsedAdminToken(adminUserId, username, role, tenantId, tokenId);
        } catch (Exception ex) {
            throw new AdminException(HttpStatus.UNAUTHORIZED.value(), "invalid_token", "Invalid or expired token");
        }
    }

    public record TokenIssueResult(String token, String tokenId, long expirationSeconds) {
    }

    public record ParsedAdminToken(
            Long adminUserId,
            String username,
            String role,
            Long tenantId,
            String tokenId
    ) {
    }
}
