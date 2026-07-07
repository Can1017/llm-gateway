package com.arkgateway.admin.dto.stats;

import lombok.Getter;
import lombok.Setter;

@Getter
@Setter
public class StatsUsageAggregateRow {

    private String dimensionKey;
    private String dimensionLabel;
    private Long totalTokens;
    private Long costUnits;
    private Long requestCount;
}
