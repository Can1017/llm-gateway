package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.dto.balance.BalanceResponse;
import com.arkgateway.admin.dto.balance.BalanceTopUpRequest;

public interface BalanceService {

    void initTenantBalance(Long tenantId);

    void initUserBalance(Long userId);

    BalanceResponse getTenantBalance(Long tenantId, AdminUserContext operator);

    BalanceResponse topUpTenantBalance(Long tenantId, BalanceTopUpRequest request, AdminUserContext operator);

    BalanceResponse getUserBalance(Long userId, AdminUserContext operator);

    BalanceResponse topUpUserBalance(Long userId, BalanceTopUpRequest request, AdminUserContext operator);
}
