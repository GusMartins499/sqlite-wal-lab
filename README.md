# sqlite-wal-lab

A product CRUD API in Go backed by SQLite, used to compare the same database **with WAL** and **without WAL** (`delete` mode, SQLite's default) under load.

## Run the comparison

```bash
./bench.sh
```

The script runs both modes, one after the other, with the same flags, and prints a side-by-side table at the end. For each mode it:

1. starts the API with a fresh database;
2. creates the initial products (not measured);
3. sends the requests and measures them;
4. saves the result to `results/<mode>.json`.

### Flags

| Flag | Default | What it does |
|---|---|---|
| `-concurrency` | `50` | How many clients use the API at the same time |
| `-requests` | `20000` | Total number of measured requests |
| `-seed` | `1000` | Products created before measuring starts |

Examples:

```bash
./bench.sh -concurrency 100
```

```bash
./bench.sh -concurrency 200 -requests 50000 -seed 5000
```

### Request mix

| Operation | Route | % |
|---|---|---|
| read | `GET /products/{id}` | 60 |
| list | `GET /products?limit=20&after={id}` | 10 |
| create | `POST /products` | 15 |
| update | `PUT /products/{id}` | 10 |
| delete | `DELETE /products/{id}` | 5 |

### Reading the table

- **total time** and **requests/s**: how long it took to finish all requests.
- **errors (5xx)**: failed requests, usually `database is locked` after the 5 s `busy_timeout`.
- **p50 / p95 / p99 / max** per operation: response time. p95 is the time within which 95% of requests finished.
- **rows at the end**, **db file** and **-wal file**: database state at the end.

## Reset

```bash
rm -rf bin data results
```

## Tests

```bash
go test ./...
```
