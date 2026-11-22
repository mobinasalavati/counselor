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
# BACKEND_PORT defaults to the backend's own default; compose overrides it from the deploy host's .env.
ENV NGINX_ENVSUBST_TEMPLATE_DIR=/etc/nginx/templates-http \
    BACKEND_PORT=8080
COPY --from=web /web/dist /usr/share/nginx/html
