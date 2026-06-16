package com.arkgateway.admin.common;

public final class AdminUserContextHolder {

    private static final ThreadLocal<AdminUserContext> CONTEXT = new ThreadLocal<>();

    private AdminUserContextHolder() {
    }

    public static void set(AdminUserContext context) {
        CONTEXT.set(context);
    }

    public static AdminUserContext get() {
        return CONTEXT.get();
    }

    public static void clear() {
        CONTEXT.remove();
    }
}
