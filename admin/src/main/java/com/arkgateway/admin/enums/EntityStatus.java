package com.arkgateway.admin.enums;

public enum EntityStatus {
    ENABLED(1),
    DISABLED(2);

    private final int code;

    EntityStatus(int code) {
        this.code = code;
    }

    public int getCode() {
        return code;
    }
}
