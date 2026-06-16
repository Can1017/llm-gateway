package com.arkgateway.admin;

import org.junit.jupiter.api.Test;
import org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder;

import static org.junit.jupiter.api.Assertions.assertTrue;

class BcryptCheckTest {

    private static final String PASSWORD123_HASH = "$2a$10$hE4qy1BCFbcUn3dy1pAXLuU13CKk5JXWFVpyT/nBNnyC7EV8N5aZK";

    @Test
    void seedHashMatchesPassword123() {
        BCryptPasswordEncoder encoder = new BCryptPasswordEncoder();
        assertTrue(encoder.matches("password123", PASSWORD123_HASH));
    }
}
