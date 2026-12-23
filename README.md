# rpc-health-checker

Concurrent health check for EVM JSON-RPC endpoints, in **Go, standard
library only**.

Public RPCs die quietly: rate limits, expired API keys, stale blocks. Before
wiring an endpoint into a bot or a dapp, check which ones are actually up,
what chain they serve, how fresh their block is, and how fast they answer.

For each endpoint it calls `eth_chainId` and `eth_blockNumber` concurrently
(one goroutine per endpoint), measures latency, and prints a table sorted
fastest-first with down endpoints last.

## Usage

```console
$ go run . https://bsc-dataseed.binance.org https://ethereum-rpc.publicnode.com https://bsc-dataseed1.defibit.io
STATUS   CHAIN      BLOCK        LATENCY    ENDPOINT
up       56         140934944    967ms      https://bsc-dataseed.binance.org
up       1          26689754     1221ms     https://ethereum-rpc.publicnode.com
up       56         140934945    1247ms     https://bsc-dataseed1.defibit.io
```

JSON output for scripts:

```console
$ go run . --json https://bsc-dataseed.binance.org
[
  {
    "endpoint": "https://bsc-dataseed.binance.org",
    "up": true,
    "chain_id": 56,
    "block_number": 140934938,
    "latency_ms": 1075.104
  }
]
```

More options:

- `--file endpoints.txt` — read endpoints from a file, one per line
  (`#` starts a comment)
- `--timeout 2s` — per-endpoint timeout (default `5s`)

Exit code is `1` when every endpoint is down, so it drops into cron/systemd
health checks directly.

## Build & test

```console
$ go build -o rpc-health-checker .
$ go test ./...
```

Tests use `httptest` mock RPC servers: up endpoint, dead endpoint, HTTP
error, and up-first sorting.

## License

MIT
