package com.arkgateway.billing.persistence;

import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.GeneratedValue;
import jakarta.persistence.GenerationType;
import jakarta.persistence.Id;
import jakarta.persistence.Table;

import java.time.LocalDateTime;

@Entity
@Table(name = "billing_ledger")
public class BillingLedger {

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @Column(name = "ledger_no", nullable = false, unique = true, length = 64)
    private String ledgerNo;

    @Column(name = "ledger_type", nullable = false, length = 32)
    private String ledgerType;

    @Column(name = "tenant_id", nullable = false)
    private Long tenantId;

    @Column(name = "api_key_id", nullable = false)
    private Long apiKeyId;

    @Column(name = "channel_id", nullable = false)
    private Long channelId;

    @Column(name = "model_name", nullable = false, length = 128)
    private String modelName;

    @Column(name = "date_hour", nullable = false, length = 13)
    private String dateHour;

    @Column(name = "prompt_tokens", nullable = false)
    private Long promptTokens;

    @Column(name = "completion_tokens", nullable = false)
    private Long completionTokens;

    @Column(name = "total_tokens", nullable = false)
    private Long totalTokens;

    @Column(name = "prompt_cache_hit_tokens", nullable = false)
    private Long promptCacheHitTokens;

    @Column(name = "prompt_cache_miss_tokens", nullable = false)
    private Long promptCacheMissTokens;

    @Column(name = "prompt_cache_write_tokens", nullable = false)
    private Long promptCacheWriteTokens;

    @Column(name = "request_count", nullable = false)
    private Long requestCount;

    @Column(name = "cost_units", nullable = false)
    private Long costUnits;

    @Column(name = "balance_entity_type", nullable = false, length = 16)
    private String balanceEntityType;

    @Column(name = "balance_entity_id", nullable = false)
    private Long balanceEntityId;

    @Column(name = "created_at", nullable = false, insertable = false, updatable = false)
    private LocalDateTime createdAt;

    public Long getId() {
        return id;
    }

    public String getLedgerNo() {
        return ledgerNo;
    }

    public void setLedgerNo(String ledgerNo) {
        this.ledgerNo = ledgerNo;
    }

    public String getLedgerType() {
        return ledgerType;
    }

    public void setLedgerType(String ledgerType) {
        this.ledgerType = ledgerType;
    }

    public Long getTenantId() {
        return tenantId;
    }

    public void setTenantId(Long tenantId) {
        this.tenantId = tenantId;
    }

    public Long getApiKeyId() {
        return apiKeyId;
    }

    public void setApiKeyId(Long apiKeyId) {
        this.apiKeyId = apiKeyId;
    }

    public Long getChannelId() {
        return channelId;
    }

    public void setChannelId(Long channelId) {
        this.channelId = channelId;
    }

    public String getModelName() {
        return modelName;
    }

    public void setModelName(String modelName) {
        this.modelName = modelName;
    }

    public String getDateHour() {
        return dateHour;
    }

    public void setDateHour(String dateHour) {
        this.dateHour = dateHour;
    }

    public Long getPromptTokens() {
        return promptTokens;
    }

    public void setPromptTokens(Long promptTokens) {
        this.promptTokens = promptTokens;
    }

    public Long getCompletionTokens() {
        return completionTokens;
    }

    public void setCompletionTokens(Long completionTokens) {
        this.completionTokens = completionTokens;
    }

    public Long getTotalTokens() {
        return totalTokens;
    }

    public void setTotalTokens(Long totalTokens) {
        this.totalTokens = totalTokens;
    }

    public Long getPromptCacheHitTokens() {
        return promptCacheHitTokens;
    }

    public void setPromptCacheHitTokens(Long promptCacheHitTokens) {
        this.promptCacheHitTokens = promptCacheHitTokens;
    }

    public Long getPromptCacheMissTokens() {
        return promptCacheMissTokens;
    }

    public void setPromptCacheMissTokens(Long promptCacheMissTokens) {
        this.promptCacheMissTokens = promptCacheMissTokens;
    }

    public Long getPromptCacheWriteTokens() {
        return promptCacheWriteTokens;
    }

    public void setPromptCacheWriteTokens(Long promptCacheWriteTokens) {
        this.promptCacheWriteTokens = promptCacheWriteTokens;
    }

    public Long getRequestCount() {
        return requestCount;
    }

    public void setRequestCount(Long requestCount) {
        this.requestCount = requestCount;
    }

    public Long getCostUnits() {
        return costUnits;
    }

    public void setCostUnits(Long costUnits) {
        this.costUnits = costUnits;
    }

    public String getBalanceEntityType() {
        return balanceEntityType;
    }

    public void setBalanceEntityType(String balanceEntityType) {
        this.balanceEntityType = balanceEntityType;
    }

    public Long getBalanceEntityId() {
        return balanceEntityId;
    }

    public void setBalanceEntityId(Long balanceEntityId) {
        this.balanceEntityId = balanceEntityId;
    }
}
