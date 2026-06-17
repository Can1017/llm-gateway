package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.AdminUserContextHolder;
import com.arkgateway.admin.dto.auth.LoginRequest;
import com.arkgateway.admin.dto.auth.LoginResponse;
import com.arkgateway.admin.entity.AdminUser;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.mapper.AdminUserMapper;
import com.arkgateway.admin.security.AdminSessionService;
import com.arkgateway.admin.security.JwtTokenProvider;
import com.arkgateway.admin.security.JwtTokenProvider.TokenIssueResult;
import com.arkgateway.admin.service.AdminAuthService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.core.conditions.update.LambdaUpdateWrapper;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;

import java.time.Duration;
import java.time.LocalDateTime;

@Slf4j
@Service
public class AdminAuthServiceImpl implements AdminAuthService {

    private final AdminUserMapper adminUserMapper;
    private final PasswordEncoder passwordEncoder;
    private final JwtTokenProvider jwtTokenProvider;
    private final AdminSessionService adminSessionService;

    public AdminAuthServiceImpl(
            AdminUserMapper adminUserMapper,
            PasswordEncoder passwordEncoder,
            JwtTokenProvider jwtTokenProvider,
            AdminSessionService adminSessionService) {
        this.adminUserMapper = adminUserMapper;
        this.passwordEncoder = passwordEncoder;
        this.jwtTokenProvider = jwtTokenProvider;
        this.adminSessionService = adminSessionService;
    }

    @Override
    public LoginResponse login(LoginRequest request) {
        AdminUser adminUser = adminUserMapper.selectOne(new LambdaQueryWrapper<AdminUser>()
                .eq(AdminUser::getUsername, request.username()));

        if (adminUser == null || adminUser.getStatus() == null
                || adminUser.getStatus() != EntityStatus.ENABLED.getCode()) {
            throw new AdminException(
                    HttpStatus.UNAUTHORIZED.value(),
                    "invalid_credentials",
                    "用户名或密码不正确/账号状态异常"
            );
        }

        if (!passwordEncoder.matches(request.password(), adminUser.getPasswordHash())) {
            throw new AdminException(
                    HttpStatus.UNAUTHORIZED.value(),
                    "invalid_credentials",
                    "用户名或密码不正确"
            );
        }

        TokenIssueResult tokenIssueResult = jwtTokenProvider.issueToken(adminUser);
        adminSessionService.bindActiveSession(
                adminUser.getId(),
                tokenIssueResult.tokenId(),
                Duration.ofSeconds(tokenIssueResult.expirationSeconds())
        );
        
        LambdaUpdateWrapper<AdminUser> updateWrapper = new LambdaUpdateWrapper<>();
        updateWrapper.eq(AdminUser::getId, adminUser.getId());
        updateWrapper.set(AdminUser::getLastLoginAt, LocalDateTime.now());
        adminUserMapper.update(updateWrapper);
        log.info("Admin login: userId={}, username={}, role={}, tenantId={}",
                adminUser.getId(), adminUser.getUsername(), adminUser.getRole(), adminUser.getTenantId());
        return new LoginResponse(
                tokenIssueResult.token(),
                adminUser.getId(),
                adminUser.getUsername(),
                adminUser.getRole(),
                adminUser.getTenantId()
        );
    }

    @Override
    public AdminUserContext requireCurrentAdmin() {
        AdminUserContext context = AdminUserContextHolder.get();
        if (context == null) {
            throw new AdminException(HttpStatus.UNAUTHORIZED.value(), "unauthorized", "Unauthorized");
        }
        return context;
    }
}
