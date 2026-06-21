package com.arkgateway.admin.security;

import com.arkgateway.admin.exception.AdminException;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import javax.crypto.Cipher;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.util.Base64;
import java.util.HexFormat;

@Service
public class UpstreamKeyCryptoService {

    private static final String CIPHER_ALGORITHM = "AES/GCM/NoPadding";
    private static final String KEY_ALGORITHM = "AES";
    private static final int GCM_TAG_LENGTH_BITS = 128;
    private static final int NONCE_LENGTH_BYTES = 12;
    private static final int AES_256_KEY_LENGTH_BYTES = 32;
    private static final String CIPHERTEXT_VERSION = "v1";

    private final SecureRandom secureRandom = new SecureRandom();
    private final String base64MasterKey;

    public UpstreamKeyCryptoService(
            @Value("${ark.admin.crypto.upstream-key-base64:}") String base64MasterKey) {
        this.base64MasterKey = base64MasterKey;
    }

    public EncryptedUpstreamKey encrypt(String plaintextKey) {
        if (!StringUtils.hasText(plaintextKey)) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "upstream_key_required",
                    "Upstream API key is required"
            );
        }

        byte[] keyBytes = resolveMasterKey();
        byte[] nonce = new byte[NONCE_LENGTH_BYTES];
        secureRandom.nextBytes(nonce);

        try {
            Cipher cipher = Cipher.getInstance(CIPHER_ALGORITHM);
            cipher.init(Cipher.ENCRYPT_MODE, new SecretKeySpec(keyBytes, KEY_ALGORITHM), new GCMParameterSpec(GCM_TAG_LENGTH_BITS, nonce));
            byte[] ciphertext = cipher.doFinal(plaintextKey.getBytes(StandardCharsets.UTF_8));
            String encoded = CIPHERTEXT_VERSION + ":"
                    + Base64.getEncoder().encodeToString(nonce) + ":"
                    + Base64.getEncoder().encodeToString(ciphertext);
            return new EncryptedUpstreamKey(encoded, sha256Hex(plaintextKey), keyPrefix(plaintextKey));
        } catch (Exception ex) {
            throw new AdminException(
                    HttpStatus.INTERNAL_SERVER_ERROR.value(),
                    "upstream_key_encrypt_failed",
                    "Failed to encrypt upstream API key"
            );
        }
    }

    public String decrypt(String encryptedValue) {
        if (!StringUtils.hasText(encryptedValue)) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "upstream_key_ciphertext_required",
                    "Encrypted upstream API key is required"
            );
        }

        String[] parts = encryptedValue.split(":", 3);
        if (parts.length != 3 || !CIPHERTEXT_VERSION.equals(parts[0])) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "upstream_key_ciphertext_invalid",
                    "Encrypted upstream API key format is invalid"
            );
        }

        byte[] keyBytes = resolveMasterKey();
        try {
            byte[] nonce = Base64.getDecoder().decode(parts[1]);
            byte[] ciphertext = Base64.getDecoder().decode(parts[2]);
            Cipher cipher = Cipher.getInstance(CIPHER_ALGORITHM);
            cipher.init(
                    Cipher.DECRYPT_MODE,
                    new SecretKeySpec(keyBytes, KEY_ALGORITHM),
                    new GCMParameterSpec(GCM_TAG_LENGTH_BITS, nonce)
            );
            return new String(cipher.doFinal(ciphertext), StandardCharsets.UTF_8);
        } catch (IllegalArgumentException ex) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "upstream_key_ciphertext_invalid",
                    "Encrypted upstream API key format is invalid"
            );
        } catch (Exception ex) {
            throw new AdminException(
                    HttpStatus.INTERNAL_SERVER_ERROR.value(),
                    "upstream_key_decrypt_failed",
                    "Failed to decrypt upstream API key"
            );
        }
    }

    private byte[] resolveMasterKey() {
        if (!StringUtils.hasText(base64MasterKey)) {
            throw new AdminException(
                    HttpStatus.INTERNAL_SERVER_ERROR.value(),
                    "upstream_key_crypto_not_configured",
                    "Upstream key encryption master key is not configured"
            );
        }
        try {
            byte[] keyBytes = Base64.getDecoder().decode(base64MasterKey);
            if (keyBytes.length != AES_256_KEY_LENGTH_BYTES) {
                throw new IllegalArgumentException("AES-256 key must be 32 bytes");
            }
            return keyBytes;
        } catch (IllegalArgumentException ex) {
            throw new AdminException(
                    HttpStatus.INTERNAL_SERVER_ERROR.value(),
                    "upstream_key_crypto_invalid",
                    "Upstream key encryption master key must be a Base64-encoded 32-byte AES key"
            );
        }
    }

    private String sha256Hex(String value) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            return HexFormat.of().formatHex(digest.digest(value.getBytes(StandardCharsets.UTF_8)));
        } catch (Exception ex) {
            throw new IllegalStateException("SHA-256 not available", ex);
        }
    }

    private String keyPrefix(String plaintextKey) {
        int visibleLength = Math.min(7, plaintextKey.length());
        return plaintextKey.substring(0, visibleLength) + "...";
    }

    public record EncryptedUpstreamKey(
            String encryptedValue,
            String keyHash,
            String keyPrefix
    ) {
    }
}
