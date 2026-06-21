package com.arkgateway.admin.security;

import org.junit.jupiter.api.Test;

import java.util.Base64;

import static org.junit.jupiter.api.Assertions.assertEquals;

class UpstreamKeyCryptoServiceTest {

    private static final String TEST_MASTER_KEY =
            Base64.getEncoder().encodeToString(new byte[32]);

    @Test
    void decryptRestoresPlaintextFromEncrypt() {
        UpstreamKeyCryptoService cryptoService = new UpstreamKeyCryptoService(TEST_MASTER_KEY);
        String plaintext = "sk-test-upstream-secret";

        UpstreamKeyCryptoService.EncryptedUpstreamKey encrypted = cryptoService.encrypt(plaintext);

        assertEquals(plaintext, cryptoService.decrypt(encrypted.encryptedValue()));
    }
}
