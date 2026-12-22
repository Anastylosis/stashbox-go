# Postgres with the extensions stash-box needs: bktree for phash distance and
# pg_search for full-text search. From docker/production/postgres/Dockerfile of
# stash-box v0.10.3 (MIT), with the two layers merged.
FROM postgres:18

RUN apt-get update \
    && apt-get install -y --no-install-recommends make gcc postgresql-server-dev-18 git curl ca-certificates \
    && git clone --depth 1 https://github.com/InfiniteStash/pg-spgist_hamming.git /tmp/hamming \
    && make -C /tmp/hamming \
    && make -C /tmp/hamming install \
    && curl -fLo /tmp/pg_search.deb \
        https://github.com/paradedb/paradedb/releases/download/v0.21.8/postgresql-18-pg-search_0.21.8-1PARADEDB-trixie_amd64.deb \
    && apt-get install -y /tmp/pg_search.deb \
    && rm -rf /tmp/hamming /tmp/pg_search.deb \
    && apt-get purge -y --auto-remove make gcc postgresql-server-dev-18 git curl \
    && rm -rf /var/lib/apt/lists/*
