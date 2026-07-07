package com.arkgateway.admin.dto.stats;

import lombok.Getter;
import lombok.Setter;

@Getter
@Setter
public class StatsCacheHitAggregateRow {

    private String dimensionKey;
    private String dimensionLabel;
    private Long cacheHitTokens;
    private Long cacheMissTokens;
    private Long cacheWriteTokens;
}
