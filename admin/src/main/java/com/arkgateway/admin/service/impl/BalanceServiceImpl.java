package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.RedisKeyConstants;
import com.arkgateway.admin.dto.balance.BalanceResponse;
import com.arkgateway.admin.dto.balance.BalanceTopUpRequest;
import com.arkgateway.admin.entity.Balance;
import com.arkgateway.admin.entity.InternalUser;
import com.arkgateway.admin.entity.Tenant;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.BalanceEntityType;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.mapper.BalanceMapper;
import com.arkgateway.admin.mapper.InternalUserMapper;
import com.arkgateway.admin.mapper.TenantMapper;
import com.arkgateway.admin.service.BalanceService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import java.util.Objects;

@Slf4j
@Service
public class BalanceServiceImpl implements BalanceService {

    private static final String DEFAULT_CURRENCY = "CNY";

    private final BalanceMapper balanceMapper;
    private final TenantMapper tenantMapper;
    private final InternalUserMapper internalUserMapper;
    private final StringRedisTemplate stringRedisTemplate;

    public BalanceServiceImpl(
            BalanceMapper balanceMapper,
            TenantMapper tenantMapper,
            InternalUserMapper internalUserMapper,
            StringRedisTemplate stringRedisTemplate) {
        this.balanceMapper = balanceMapper;
        this.tenantMapper = tenantMapper;
        this.internalUserMapper = internalUserMapper;
        this.stringRedisTemplate = stringRedisTemplate;
    }

    @Override
    public void initTenantBalance(Long tenantId) {
        Balance balance = getOrCreateBalance(BalanceEntityType.TENANT, tenantId);
        log.debug("Tenant balance initialized: tenantId={}, balanceUnits={}", tenantId, balance.getBalanceUnits());
    }

    @Override
    public void initUserBalance(Long userId) {
        Balance balance = getOrCreateBalance(BalanceEntityType.USER, userId);
        log.debug("User balance initialized: userId={}, balanceUnits={}", userId, balance.getBalanceUnits());
    }

    @Override
    public BalanceResponse getTenantBalance(Long tenantId, AdminUserContext operator) {
        assertCanReadTenantBalance(operator, tenantId);
        requireEnabledTenant(tenantId);
        return toResponseWithLiveBalance(requireBalance(BalanceEntityType.TENANT, tenantId));
    }

    @Override
    @Transactional
    public BalanceResponse topUpTenantBalance(Long tenantId, BalanceTopUpRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        requireEnabledTenant(tenantId);
        Balance balance = getOrCreateBalance(BalanceEntityType.TENANT, tenantId);
        long afterUnits = resolveLiveBalanceUnits(balance) + request.amountUnits();
        balance.setBalanceUnits(afterUnits);
        balanceMapper.updateById(balance);
        syncRedisSnapshot(balance);
        log.info("Tenant balance topped up: tenantId={}, amount={}, after={}, by={}",
                tenantId, request.amountUnits(), afterUnits, operator.username());
        return toResponseWithLiveBalance(balance);
    }

    @Override
    public BalanceResponse getUserBalance(Long userId, AdminUserContext operator) {
        InternalUser user = requireInternalUser(userId);
        assertCanManageUserBalance(operator, user.getTenantId());
        return toResponseWithLiveBalance(requireBalance(BalanceEntityType.USER, userId));
    }

    @Override
    @Transactional
    public BalanceResponse topUpUserBalance(Long userId, BalanceTopUpRequest request, AdminUserContext operator) {
        InternalUser user = requireInternalUser(userId);
        assertCanManageUserBalance(operator, user.getTenantId());
        Balance balance = getOrCreateBalance(BalanceEntityType.USER, userId);
        long afterUnits = resolveLiveBalanceUnits(balance) + request.amountUnits();
        balance.setBalanceUnits(afterUnits);
        balanceMapper.updateById(balance);
        syncRedisSnapshot(balance);
        log.info("User balance topped up: userId={}, amount={}, after={}, by={}",
                userId, request.amountUnits(), afterUnits, operator.username());
        return toResponseWithLiveBalance(balance);
    }

    private Balance getOrCreateBalance(BalanceEntityType entityType, Long entityId) {
        Balance existing = findBalance(entityType, entityId);
        if (existing != null) {
            ensureRedisInitialized(existing);
            return existing;
        }

        Balance balance = new Balance();
        balance.setEntityType(entityType.name());
        balance.setEntityId(entityId);
        balance.setBalanceUnits(0L);
        balance.setFrozenUnits(0L);
        balance.setCurrency(DEFAULT_CURRENCY);
        balanceMapper.insert(balance);
        syncRedisSnapshot(balance);
        return balance;
    }

    private Balance requireBalance(BalanceEntityType entityType, Long entityId) {
        Balance balance = findBalance(entityType, entityId);
        if (balance == null) {
            throw new AdminException(
                    HttpStatus.NOT_FOUND.value(),
                    "balance_not_found",
                    "Balance record not found"
            );
        }
        return balance;
    }

    private Balance findBalance(BalanceEntityType entityType, Long entityId) {
        return balanceMapper.selectOne(new LambdaQueryWrapper<Balance>()
                .eq(Balance::getEntityType, entityType.name())
                .eq(Balance::getEntityId, entityId));
    }

    private void ensureRedisInitialized(Balance balance) {
        String redisKey = resolveRedisKey(balance.getEntityType(), balance.getEntityId());
        if (redisKey == null) {
            return;
        }
        if (!Boolean.TRUE.equals(stringRedisTemplate.hasKey(redisKey))) {
            syncRedisSnapshot(balance);
        }
    }

    private long resolveLiveBalanceUnits(Balance balance) {
        String redisKey = resolveRedisKey(balance.getEntityType(), balance.getEntityId());
        if (redisKey == null) {
            return balance.getBalanceUnits();
        }
        String raw = stringRedisTemplate.opsForValue().get(redisKey);
        if (!StringUtils.hasText(raw)) {
            ensureRedisInitialized(balance);
            return balance.getBalanceUnits();
        }
        try {
            return Long.parseLong(raw.trim());
        } catch (NumberFormatException ex) {
            log.warn("Invalid balance in redis key={} value={}", redisKey, raw);
            return balance.getBalanceUnits();
        }
    }

    private void syncRedisSnapshot(Balance balance) {
        String redisKey = resolveRedisKey(balance.getEntityType(), balance.getEntityId());
        if (redisKey == null) {
            return;
        }
        stringRedisTemplate.opsForValue().set(redisKey, String.valueOf(balance.getBalanceUnits()));
    }

    private String resolveRedisKey(String entityType, Long entityId) {
        if (BalanceEntityType.TENANT.name().equals(entityType)) {
            return RedisKeyConstants.balanceTenant(entityId);
        }
        if (BalanceEntityType.USER.name().equals(entityType)) {
            return RedisKeyConstants.balanceUser(entityId);
        }
        return null;
    }

    private void assertSuperAdmin(AdminUserContext operator) {
        if (operator == null || !AdminRole.SUPER_ADMIN.name().equals(operator.role())) {
            throw new AdminException(HttpStatus.FORBIDDEN.value(), "forbidden", "Only SUPER_ADMIN can top up tenant balance");
        }
    }

    private void assertCanReadTenantBalance(AdminUserContext operator, Long tenantId) {
        if (isSuperAdmin(operator)) {
            return;
        }
        if (isTenantAdmin(operator) && Objects.equals(operator.tenantId(), tenantId)) {
            return;
        }
        throw new AdminException(HttpStatus.FORBIDDEN.value(), "forbidden", "Insufficient permission to view tenant balance");
    }

    private void assertCanManageUserBalance(AdminUserContext operator, Long tenantId) {
        if (isSuperAdmin(operator)) {
            return;
        }
        if (isTenantAdmin(operator) && Objects.equals(operator.tenantId(), tenantId)) {
            return;
        }
        throw new AdminException(HttpStatus.FORBIDDEN.value(), "forbidden", "Insufficient permission to manage user balance");
    }

    private boolean isSuperAdmin(AdminUserContext operator) {
        return operator != null && AdminRole.SUPER_ADMIN.name().equals(operator.role());
    }

    private boolean isTenantAdmin(AdminUserContext operator) {
        return operator != null && AdminRole.TENANT_ADMIN.name().equals(operator.role());
    }

    private void requireEnabledTenant(Long tenantId) {
        Tenant tenant = tenantMapper.selectById(tenantId);
        if (tenant == null || tenant.getStatus() == null
                || tenant.getStatus() != EntityStatus.ENABLED.getCode()) {
            throw new AdminException(HttpStatus.BAD_REQUEST.value(), "tenant_not_found", "Tenant not found or disabled");
        }
    }

    private InternalUser requireInternalUser(Long userId) {
        InternalUser user = internalUserMapper.selectById(userId);
        if (user == null) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "user_not_found", "Internal user not found");
        }
        return user;
    }

    private BalanceResponse toResponseWithLiveBalance(Balance balance) {
        return new BalanceResponse(
                balance.getEntityType(),
                balance.getEntityId(),
                resolveLiveBalanceUnits(balance),
                balance.getFrozenUnits(),
                balance.getCurrency(),
                balance.getUpdatedAt()
        );
    }
}
