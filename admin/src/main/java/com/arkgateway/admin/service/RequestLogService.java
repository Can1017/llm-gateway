package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.requestlog.RequestLogQuery;
import com.arkgateway.admin.dto.requestlog.RequestLogResponse;

public interface RequestLogService {

    PageResult<RequestLogResponse> list(RequestLogQuery query, AdminUserContext operator);

    RequestLogResponse getByTraceId(String traceId, AdminUserContext operator);
}
