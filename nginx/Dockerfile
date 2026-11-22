FROM node:22.23.5-alpine AS web
WORKDIR /web
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM nginx:1.30.7-alpine
# The image ships no conf.d/default.conf: the entrypoint renders the template directory named by
# NGINX_ENVSUBST_TEMPLATE_DIR into it at start (the TLS compose setup points that variable at templates-tls).
RUN rm -f /etc/nginx/conf.d/default.conf
COPY nginx/proxy.conf nginx/snippets/app-locations.conf nginx/snippets/security-headers.conf /etc/nginx/snippets/
COPY nginx/snippets/edge-limits.conf /etc/nginx/conf.d/00-edge-limits.conf
COPY nginx/templates/http/ /etc/nginx/templates-http/
COPY nginx/templates/tls/ /etc/nginx/templates-tls/
# TLS variant only: reloads nginx every 6 h so renewed certificates are picked up (a no-op over plain HTTP).
COPY --chmod=0755 nginx/reload-loop.sh /docker-entrypoint.d/90-reload-loop.sh
# BACKEND_PORT defaults to the backend's own default; compose overrides it from the deploy host's .env.
# NGINX_ENVSUBST_FILTER (an awk regex over variable names) limits envsubst to the two template variables, so
# no other environment variable can ever be substituted into an nginx $variable of the same name.
ENV NGINX_ENVSUBST_TEMPLATE_DIR=/etc/nginx/templates-http \
    NGINX_ENVSUBST_FILTER="^(BACKEND_PORT|SERVER_NAME)\$" \
    BACKEND_PORT=8080
COPY --from=web /web/dist /usr/share/nginx/html
