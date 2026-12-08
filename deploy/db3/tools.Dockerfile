FROM postgres:18.1
RUN apt-get update && apt-get install -y --no-install-recommends \
    pgbadger sqlmap asciinema curl jq python3 ca-certificates \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /work
ENTRYPOINT ["/bin/bash"]
