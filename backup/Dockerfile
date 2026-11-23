# Nightly pg_dump -> restic backup. Same PostgreSQL minor as the postgres service, so pg_dump/pg_restore
# match the server. restic, rclone and tzdata come from the Alpine release the base tag fixes (3.24). They are
# not pinned to exact versions: an Alpine stable branch keeps only its newest build of a package (tzdata moves
# with every IANA release), so an exact pin breaks the build as soon as it is bumped. restic >= 0.17 is required:
# `backup --stdin-from-command` fails (exit 1, no snapshot) when pg_dump exits non-zero.
FROM postgres:16.16-alpine
RUN apk add --no-cache "restic>=0.17" rclone tzdata bash
ENV TZ=Asia/Tehran \
    RESTIC_CACHE_DIR=/state/cache
COPY --chmod=0755 backup/entrypoint.sh backup/backup.sh backup/restore.sh backup/healthcheck.sh backup/log.sh /usr/local/bin/
COPY --chmod=0600 backup/crontab /etc/crontabs/root
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
CMD ["cron"]
