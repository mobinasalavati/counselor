#!/bin/sh
# Installed as /docker-entrypoint.d/90-reload-loop.sh: the image's entrypoint runs it before `exec nginx`.
# In the TLS variant it starts a background loop that reloads nginx every 6 hours, so a certificate renewed by
# the certbot service (or replaced in the `tls` volume) is picked up without restarting the container. A
# reload with a broken pair is refused by the master, which keeps serving the previous configuration.
# The plain-HTTP variant has no certificate to pick up and starts nothing.

[ "${NGINX_ENVSUBST_TEMPLATE_DIR:-}" = /etc/nginx/templates-tls ] || exit 0

interval="${NGINX_TLS_RELOAD_INTERVAL:-6h}"
echo "$0: reloading nginx every $interval to pick up renewed certificates"
# After the entrypoint execs nginx this subshell is re-parented to the nginx master and ends with the container.
(
  while sleep "$interval"; do
    nginx -s reload || true
  done
) </dev/null &

exit 0
