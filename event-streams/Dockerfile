FROM registry.redhat.io/ubi9/openjdk-17 as builder
USER root

# Mitigate the eMudhra intermediate CA compromise (RHSB-2026-012) by
# distrusting the affected root CAs - see https://access.redhat.com/solutions/7149312
COPY scripts/disable-compromised-ca-certs.sh /tmp/disable-compromised-ca-certs.sh
RUN /tmp/disable-compromised-ca-certs.sh

ENV EXTRA_PLUGINS=/deps/plugins \
  EXTRA_LIBS=/deps/libs \
  DEBEZIUM_VERSION=3.4.0.Final \
  DEBEZIUM_CHECKSUM=e1c358fa209b5d779e4f6b866265bf43a4f9a8da678b747ed68a28df0d0d9d90d8c0daf4b893d13f850c075c3543fd45a211767f2d43b3f974058936eae6b097 \
  CONFIG_PROVIDERS_VERSION=0.1.0 \
  CONFIG_PROVIDERS_CHECKSUM=3eb1a5e8cca640c33176d2d7c2fca6e8d103095a6d13eaa608608df00e65c1faaef8f6abd35205e6463bf1a4ac93ea5c9f2e16eab079fdd4eccf14975b359687

WORKDIR /src
ADD event-streams /src
ADD schema/run.event.yaml /src
ADD schema/run.host.event.yaml /src

RUN microdnf update -y && microdnf install -y jq && microdnf install -y gzip

# SHA-512 integrity checks for the Maven Central artifacts downloaded below.
# Debezium: io/debezium/debezium-connector-postgres/${DEBEZIUM_VERSION}-plugin.tar.gz
# config-providers: com/redhat/insights/kafka/config-providers/${CONFIG_PROVIDERS_VERSION}.jar
RUN mkdir -p $EXTRA_PLUGINS $EXTRA_LIBS && \
  MAVEN_DEP_DESTINATION=$EXTRA_PLUGINS /src/docker-maven-download.sh debezium postgres ${DEBEZIUM_VERSION} ${DEBEZIUM_CHECKSUM} && \
  MAVEN_DEP_DESTINATION=$EXTRA_LIBS /src/docker-maven-download.sh central com/redhat/insights/kafka config-providers ${CONFIG_PROVIDERS_VERSION} ${CONFIG_PROVIDERS_CHECKSUM}

RUN ./mvnw -Dschema.event.run=/src/run.event.yaml -Dschema.event.run.host=/src/run.host.event.yaml clean package && \
  mv target/playbook-dispatcher-smt-*.jar target/playbook-dispatcher-smt.jar


# https://access.redhat.com/documentation/en-us/red_hat_amq/2021.q3/html-single/deploying_and_upgrading_amq_streams_on_openshift/index#creating-new-image-from-base-str
FROM registry.redhat.io/amq-streams/kafka-41-rhel9:3.2.2-10
ARG BUILD_COMMIT=unknown

ENV CONNECT_PLUGIN_PATH=/opt/kafka/plugins \
  CONNECT_LIB_PATH=/opt/kafka/libs \
  BUILD_COMMIT=${BUILD_COMMIT}

USER root

# Mitigate the eMudhra intermediate CA compromise (RHSB-2026-012) by
# distrusting the affected root CAs - see https://access.redhat.com/solutions/7149312
COPY scripts/disable-compromised-ca-certs.sh /tmp/disable-compromised-ca-certs.sh
RUN /tmp/disable-compromised-ca-certs.sh

COPY event-streams/check-connectors.sh /
COPY examples/connector-local.json /
COPY event-streams/build_kafka_consumer_config.sh /

RUN mkdir -p ${CONNECT_PLUGIN_PATH} /opt/kafka/custom-config/

COPY --from=builder /src/target/playbook-dispatcher-smt.jar $CONNECT_PLUGIN_PATH
COPY --from=builder /deps/plugins $CONNECT_PLUGIN_PATH

COPY --from=builder /deps/libs $CONNECT_LIB_PATH

COPY event-streams/log4j.properties /opt/kafka/custom-config

COPY licenses/LICENSE /licenses/LICENSE

# removes unused cruise control files
RUN rm -rf /opt/kafka-exporter

USER 1001

