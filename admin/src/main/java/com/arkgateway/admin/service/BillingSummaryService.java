package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.dto.billing.BillingSummaryResponse;

import java.time.LocalDate;

public interface BillingSummaryService {

    BillingSummaryResponse getSummary(
            Long tenantId,
            LocalDate start,
            LocalDate end,
            AdminUserContext operator);
}
