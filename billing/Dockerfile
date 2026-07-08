# ArkGateway Java Billing — Multi-stage Docker build
#
# Build from project root:
#   docker build -f billing/Dockerfile -t ark-billing .
#
# Context must be the project root because billing depends on parent pom.xml.

FROM maven:3.9-eclipse-temurin-21-alpine AS builder

WORKDIR /app

# Layer 1: parent pom
COPY pom.xml .
# Layer 2: module poms (dependency resolution)
COPY admin/pom.xml admin/
COPY billing/pom.xml billing/

# Download dependencies (cache-friendly)
RUN mvn dependency:go-offline -pl billing -B -q

# Layer 3: source code
COPY billing/src billing/src/

# Build
RUN mvn -pl billing -DskipTests package -B -q

FROM eclipse-temurin:21-jre-alpine

RUN apk add --no-cache curl tzdata
COPY --from=builder /app/billing/target/billing-0.1.0-SNAPSHOT.jar /app.jar

ENV BILLING_PORT=8082
EXPOSE 8082

HEALTHCHECK --interval=15s --timeout=5s --retries=5 \
  CMD curl -f http://localhost:8082/actuator/health || exit 1

ENTRYPOINT ["java", "-XX:+UseZGC", "-XX:MaxRAMPercentage=75.0", "-jar", "/app.jar"]
