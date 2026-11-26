# The machine `just test` runs on, on the test host (scripts/remote-test.sh):
# the project's toolchain and what the scripts call, nothing else. The
# working tree is mounted at /src; caches live on the host, mounted at /cache.
FROM oven/bun:1.4.2 AS bun

# The same Go as go.mod's `toolchain`: gofmt's output changes between patch releases.
FROM golang:1.27.4
# python3: the fury receiver test and the live suite's fakes; procps: pkill;
# perl: shasum; nodejs: svelte-check's CLI runs on node.
RUN apt-get update \
 && apt-get install -y --no-install-recommends python3 procps perl curl nodejs \
 && rm -rf /var/lib/apt/lists/*
COPY --from=bun /usr/local/bin/bun /usr/local/bin/bun
RUN ln -s /usr/local/bin/bun /usr/local/bin/bunx \
 && git config --system --add safe.directory '*'
