#!/usr/bin/env bash

(
    until pg_isready -h 127.0.0.1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" >/dev/null 2>&1; do
        sleep 1
    done

    PGPASSWORD="$POSTGRES_PASSWORD" psql \
        -h 127.0.0.1 \
        -U "$POSTGRES_USER" \
        -d "$POSTGRES_DB" \
        -v ON_ERROR_STOP=1 \
        -f /migration.sql
) &

exec docker-entrypoint.sh "$@"
