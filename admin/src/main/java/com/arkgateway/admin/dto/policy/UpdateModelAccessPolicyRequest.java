package com.arkgateway.admin.dto.policy;

import java.util.List;

public record UpdateModelAccessPolicyRequest(
        String name,
        List<String> allowedModels,
        List<String> deniedModels,
        Integer isEnabled
) {
}
