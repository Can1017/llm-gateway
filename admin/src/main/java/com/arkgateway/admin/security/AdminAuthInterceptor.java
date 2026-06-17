package com.arkgateway.admin.security;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.AdminUserContextHolder;
import com.arkgateway.admin.common.AuthConstants;
import com.arkgateway.admin.entity.AdminUser;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.mapper.AdminUserMapper;
import com.arkgateway.admin.security.JwtTokenProvider.ParsedAdminToken;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Component;
import org.springframework.web.method.HandlerMethod;
import org.springframework.web.servlet.HandlerInterceptor;

import java.util.Arrays;
import java.util.Set;
import java.util.stream.Collectors;

@Slf4j
@Component
public class AdminAuthInterceptor implements HandlerInterceptor {

    private final JwtTokenProvider jwtTokenProvider;
    private final AdminSessionService adminSessionService;
    private final AdminUserMapper adminUserMapper;

    public AdminAuthInterceptor(
            JwtTokenProvider jwtTokenProvider,
            AdminSessionService adminSessionService,
            AdminUserMapper adminUserMapper) {
        this.jwtTokenProvider = jwtTokenProvider;
        this.adminSessionService = adminSessionService;
        this.adminUserMapper = adminUserMapper;
    }

    @Override
    public boolean preHandle(HttpServletRequest request, HttpServletResponse response, Object handler) {
        if (!(handler instanceof HandlerMethod handlerMethod)) {
            return true;
        }

        String token = extractBearerToken(request);
        ParsedAdminToken parsedToken = jwtTokenProvider.parseToken(token);

        if (!adminSessionService.isActiveSession(parsedToken.adminUserId(), parsedToken.tokenId())) {
            throw new AdminException(HttpStatus.UNAUTHORIZED.value(), "session_expired", "Session expired, please login again");
        }

        AdminUser adminUser = adminUserMapper.selectById(parsedToken.adminUserId());
        if (adminUser == null || adminUser.getStatus() == null
                || adminUser.getStatus() != EntityStatus.ENABLED.getCode()) {
            throw new AdminException(HttpStatus.UNAUTHORIZED.value(), "account_disabled", "Admin account is unavailable");
        }

        AdminUserContext context = new AdminUserContext(
                adminUser.getId(),
                adminUser.getUsername(),
                adminUser.getRole(),
                adminUser.getTenantId()
        );
        AdminUserContextHolder.set(context);
        assertRoleAllowed(handlerMethod, context);
        log.debug("Auth OK: userId={}, username={}, role={}, path={}",
                context.adminUserId(), context.username(), context.role(), request.getRequestURI());
        return true;
    }

    @Override
    public void afterCompletion(
            HttpServletRequest request,
            HttpServletResponse response,
            Object handler,
            Exception ex) {
        AdminUserContextHolder.clear();
    }

    private void assertRoleAllowed(HandlerMethod handlerMethod, AdminUserContext context) {
        RequireRole requireRole = handlerMethod.getMethodAnnotation(RequireRole.class);
        if (requireRole == null) {
            requireRole = handlerMethod.getBeanType().getAnnotation(RequireRole.class);
        }
        if (requireRole == null) {
            return;
        }

        Set<String> allowedRoles = Arrays.stream(requireRole.value())
                .map(AdminRole::name)
                .collect(Collectors.toSet());
        if (!allowedRoles.contains(context.role())) {
            throw new AdminException(HttpStatus.FORBIDDEN.value(), "forbidden", "Insufficient admin role");
        }
    }

    private String extractBearerToken(HttpServletRequest request) {
        String authorization = request.getHeader(AuthConstants.AUTHORIZATION_HEADER);
        if (authorization == null || !authorization.startsWith(AuthConstants.BEARER_PREFIX)) {
            throw new AdminException(HttpStatus.UNAUTHORIZED.value(), "missing_token", "Missing Authorization Bearer token");
        }
        String token = authorization.substring(AuthConstants.BEARER_PREFIX.length()).trim();
        if (token.isEmpty()) {
            throw new AdminException(HttpStatus.UNAUTHORIZED.value(), "missing_token", "Missing Authorization Bearer token");
        }
        return token;
    }
}
