package com.arkgateway.admin.enums;

public enum ChannelApiKeyStatus {
    ENABLED(1),
    DISABLED(2),
    REVOKED(3),
    EXPIRED(4);

    private final int code;

    ChannelApiKeyStatus(int code) {
        this.code = code;
    }

    public int getCode() {
        return code;
    }
}
