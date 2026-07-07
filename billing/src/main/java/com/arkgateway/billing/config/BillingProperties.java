package com.arkgateway.billing.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "ark.billing")
public class BillingProperties {

    private final Kafka kafka = new Kafka();
    private final Aggregate aggregate = new Aggregate();

    public Kafka getKafka() {
        return kafka;
    }

    public Aggregate getAggregate() {
        return aggregate;
    }

    public static class Kafka {
        private String topic = "ark.billing.events";

        public String getTopic() {
            return topic;
        }

        public void setTopic(String topic) {
            this.topic = topic;
        }
    }

    public static class Aggregate {
        private long maxIdleMillis = 5_000L;
        private int maxKeys = 1_000;
        private long maxPendingEvents = 10_000L;
        private long flushCheckIntervalMillis = 1_000L;

        public long getMaxIdleMillis() {
            return maxIdleMillis;
        }

        public void setMaxIdleMillis(long maxIdleMillis) {
            this.maxIdleMillis = maxIdleMillis;
        }

        public int getMaxKeys() {
            return maxKeys;
        }

        public void setMaxKeys(int maxKeys) {
            this.maxKeys = maxKeys;
        }

        public long getMaxPendingEvents() {
            return maxPendingEvents;
        }

        public void setMaxPendingEvents(long maxPendingEvents) {
            this.maxPendingEvents = maxPendingEvents;
        }

        public long getFlushCheckIntervalMillis() {
            return flushCheckIntervalMillis;
        }

        public void setFlushCheckIntervalMillis(long flushCheckIntervalMillis) {
            this.flushCheckIntervalMillis = flushCheckIntervalMillis;
        }
    }
}
