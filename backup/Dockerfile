# Nightly pg_dump -> restic backup. Same PostgreSQL minor as the postgres service, so pg_dump/pg_restore
# match the server. restic, rclone and tzdata come from this Alpine release (3.24); the versions are pinned
# to the upstream release (`~X.Y.Z` accepts only Alpine rebuilds -rN of it). restic >= 0.17 is required:
# `backup --stdin-from-command` fails (exit 1, no snapshot) when pg_dump exits non-zero.
FROM postgres:16.16-alpine
RUN apk add --no-cache "restic~0.18.1" "rclone~1.75.2" "tzdata~2026f" "bash~5.3"
ENV TZ=Asia/Tehran \
    RESTIC_CACHE_DIR=/state/cache
COPY --chmod=0755 backup/entrypoint.sh backup/backup.sh backup/restore.sh backup/healthcheck.sh backup/log.sh /usr/local/bin/
COPY --chmod=0600 backup/crontab /etc/crontabs/root
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
CMD ["cron"]
