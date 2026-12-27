package com.arkgateway.billing.kafka;

import com.arkgateway.billing.aggregate.BillingAggregator;
import com.arkgateway.billing.domain.BillingEvent;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.apache.kafka.clients.consumer.Consumer;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.context.event.EventListener;
import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.kafka.event.ListenerContainerIdleEvent;
import org.springframework.stereotype.Component;
import org.springframework.util.StringUtils;

@Component
public class BillingEventConsumer {

    private static final Logger log = LoggerFactory.getLogger(BillingEventConsumer.class);

    private final ObjectMapper objectMapper;
    private final BillingAggregator billingAggregator;
    private final BillingOffsetTracker billingOffsetTracker;

    public BillingEventConsumer(
            ObjectMapper objectMapper,
            BillingAggregator billingAggregator,
            BillingOffsetTracker billingOffsetTracker
    ) {
        this.objectMapper = objectMapper;
        this.billingAggregator = billingAggregator;
        this.billingOffsetTracker = billingOffsetTracker;
    }

    @KafkaListener(
            topics = "${ark.billing.kafka.topic}",
            groupId = "${spring.kafka.consumer.group-id}",
            containerFactory = "billingKafkaListenerContainerFactory"
    )
    public void consume(ConsumerRecord<String, String> record, Consumer<?, ?> consumer) {
        billingOffsetTracker.tryCommitOnConsumerThread(consumer);

        if (!StringUtils.hasText(record.value())) {
            log.warn("skip empty billing kafka record partition={} offset={}", record.partition(), record.offset());
            billingAggregator.recordSkippedOffset(record, "empty_payload");
            return;
        }

        try {
            BillingEvent event = objectMapper.readValue(record.value(), BillingEvent.class);
            if (!StringUtils.hasText(event.eventId())) {
                log.warn("skip billing event without eventId partition={} offset={}", record.partition(), record.offset());
                billingAggregator.recordSkippedOffset(record, "missing_event_id");
            } else if (!event.isBillable()) {
                log.warn("audit-only non-billable event eventId={} billingState={} usageStatus={} responseComplete={}",
                        event.eventId(), event.billingState(), event.usageStatus(), event.responseComplete());
                billingAggregator.recordAuditOnly(event, record);
            } else {
                billingAggregator.accumulate(event, record);
            }
        } catch (Exception ex) {
            log.error("failed to consume billing event partition={} offset={}", record.partition(), record.offset(), ex);
            billingAggregator.recordSkippedOffset(record, "deserialization_error");
        }
    }

    @EventListener
    public void onIdle(ListenerContainerIdleEvent event) {
        if (event.getConsumer() != null) {
            billingOffsetTracker.tryCommitOnConsumerThread(event.getConsumer());
        }
    }
}
