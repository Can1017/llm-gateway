# ArkGateway Java Admin — Multi-stage Docker build
#
# Build from project root:
#   docker build -f admin/Dockerfile -t ark-admin .
#
# Context must be the project root because admin depends on parent pom.xml.

FROM maven:3.9-eclipse-temurin-21-alpine AS builder

WORKDIR /app

# Layer 1: parent pom
COPY pom.xml .
# Layer 2: module poms (dependency resolution)
COPY admin/pom.xml admin/
COPY billing/pom.xml billing/

# Download dependencies (cache-friendly — invalidates only when poms change)
RUN mvn dependency:go-offline -pl admin -B -q

# Layer 3: source code
COPY admin/src admin/src/

# Build (skip tests for image size/speed; run tests separately in CI)
RUN mvn -pl admin -DskipTests package -B -q

FROM eclipse-temurin:21-jre-alpine

RUN apk add --no-cache curl tzdata
COPY --from=builder /app/admin/target/admin-0.1.0-SNAPSHOT.jar /app.jar

ENV ADMIN_PORT=8081
EXPOSE 8081

HEALTHCHECK --interval=15s --timeout=5s --retries=5 \
  CMD curl -f http://localhost:8081/actuator/health || exit 1

ENTRYPOINT ["java", "-XX:+UseZGC", "-XX:MaxRAMPercentage=75.0", "-jar", "/app.jar"]
