package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.dto.auth.LoginRequest;
import com.arkgateway.admin.dto.auth.LoginResponse;

public interface AdminAuthService {

    LoginResponse login(LoginRequest request);

    AdminUserContext requireCurrentAdmin();
}
