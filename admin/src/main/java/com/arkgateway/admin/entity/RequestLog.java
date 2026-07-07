package com.arkgateway.admin.entity;

import com.baomidou.mybatisplus.annotation.IdType;
import com.baomidou.mybatisplus.annotation.TableId;
import com.baomidou.mybatisplus.annotation.TableName;
import lombok.Getter;
import lombok.Setter;

import java.time.LocalDateTime;

@Getter
@Setter
@TableName("request_log")
public class RequestLog {

    @TableId(type = IdType.AUTO)
    private Long id;
    private String traceId;
    private String requestId;
    private Long tenantId;
    private Long apiKeyId;
    private String apiKeyPrefix;
    private String modelName;
    private Long channelId;
    private String upstreamProvider;
    private Integer stream;
    private Integer failover;
    private Integer promptTokens;
    private Integer completionTokens;
    private Integer totalTokens;
    private Integer httpStatus;
    private String errorCode;
    private Integer ttfbMs;
    private Integer durationMs;
    private LocalDateTime createdAt;
}
