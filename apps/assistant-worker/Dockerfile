FROM node:24-alpine@sha256:deb5d6677935319519001805859a80efb24b45a7e9e291f574809f3b938eba6f AS build
WORKDIR /opt/assistant
COPY package.json package-lock.json ./
RUN npm ci --omit=dev --ignore-scripts --no-audit --no-fund && npm cache clean --force && test "$(du -sk /opt/assistant | cut -f1)" -lt 300000
COPY worker.mjs ./
RUN mkdir -p /mounts/run/assistant /mounts/proc /mounts/sys /mounts/dev && node --disable-proto=throw --input-type=module -e "await import('@earendil-works/pi-ai/api/openai-completions'); await import('@earendil-works/pi-ai/utils/transcript')"

FROM scratch
COPY --from=build /usr/local/bin/node /usr/local/bin/node
COPY --from=build /lib/ /lib/
COPY --from=build /usr/lib/ /usr/lib/
COPY --from=build /mounts/ /
COPY --from=build /opt/assistant/ /opt/assistant/
WORKDIR /opt/assistant
USER 11001:11001
ENTRYPOINT ["/usr/local/bin/node","--max-old-space-size=128","--disable-proto=throw","worker.mjs"]
