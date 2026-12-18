sensu-plugin
============

English | [日本語](README.ja.md)

> This repository was originally created in December 2014 and was recreated on 2026-12-18.
> The creation date shown on GitHub is the date of the recreation.

Check plugins for [Sensu Go](https://sensu.io/).

## aws-rds-metrics

Fetches Amazon RDS metrics from CloudWatch and prints them in Graphite plaintext format.
There are two implementations that behave the same way.

| Implementation | Location | Requirements |
| --- | --- | --- |
| Go | `cmd/aws-rds-metrics` | None (single binary) |
| Ruby | `bin/aws-rds-metrics.rb` | Ruby, and the `sensu-plugin` and `aws-sdk-cloudwatch` gems |

### Output

```
mydb.cpuutilization 12.5 1797595080
mydb.freestoragespace 15000000000 1797595080
```

The following metrics are fetched: BinLogDiskUsage, CPUUtilization, DatabaseConnections,
DiskQueueDepth, FreeStorageSpace, FreeableMemory, NetworkReceiveThroughput,
NetworkTransmitThroughput, ReadIOPS, ReadLatency, ReadThroughput, ReplicaLag, SwapUsage,
WriteIOPS, WriteLatency and WriteThroughput. Metrics without datapoints (such as ReplicaLag
on a primary) are not printed.

### Options

| Option | Default | Description |
| --- | --- | --- |
| `-i`, `--instance-id` | (required) | RDS DB instance identifier |
| `-r`, `--aws-region` | `AWS_REGION` | AWS region |
| `-s`, `--scheme` | instance identifier | Text to prepend to metric names |
| `-f`, `--fetch-age` | `60` | How long ago to fetch metrics for, in seconds |
| `-p`, `--period` | `120` | CloudWatch period in seconds (a multiple of 60) |
| `-t`, `--statistics-type` | `average` | `average`, `minimum`, `maximum`, `samplecount` or `sum` |

The Go version also accepts environment variables (`RDS_INSTANCE_ID`, `RDS_METRICS_SCHEME`,
`RDS_METRICS_FETCH_AGE`, `RDS_METRICS_PERIOD`, `RDS_METRICS_STATISTICS_TYPE`) and annotations
(`instance-id` and so on) under the keyspace `sensu.io/plugins/aws-rds-metrics/config`.

### Credentials

Credentials are resolved by the AWS SDK default chain. Use the `AWS_ACCESS_KEY_ID` and
`AWS_SECRET_ACCESS_KEY` environment variables (passed with Sensu Go secrets), a shared
credentials file, or an instance role. The required permission is
`cloudwatch:GetMetricStatistics`.

The Ruby version keeps `-a` and `-k` for compatibility, but they are discouraged because the
keys end up in plain text in the check definition.

### Example check definition

```yaml
type: CheckConfig
api_version: core/v2
metadata:
  name: aws-rds-metrics
  namespace: default
spec:
  command: aws-rds-metrics --aws-region ap-northeast-1 --instance-id mydb
  runtime_assets:
    - hiro32itou/sensu-plugin
  subscriptions:
    - aws
  interval: 60
  publish: true
  output_metric_format: graphite_plaintext
  output_metric_handlers:
    - graphite
  secrets:
    - name: AWS_ACCESS_KEY_ID
      secret: aws-access-key-id
    - name: AWS_SECRET_ACCESS_KEY
      secret: aws-secret-access-key
```

To use the Ruby version, change `command` to `aws-rds-metrics.rb ...` and add the Ruby runtime
asset (`sensu/sensu-ruby-runtime`) and an asset containing the gems in `Gemfile` to
`runtime_assets`.

### Changes from the 2014 version

- `--aws-access-key` and `--aws-secret-access-key` are no longer required.
- `--instance_id`, `--fetch_age` and `--statistics_type` are now `--instance-id`, `--fetch-age`
  and `--statistics-type`. The short options (`-i`, `-f`, `-t`) are unchanged.
- Fixed the average being reported regardless of `--statistics-type`.
- When there are several datapoints, the newest one is reported.
- Fixed `--fetch_age` not accepting a value.
- Added `--period`.
- The Ruby version moved from `aws-sdk` v1 to `aws-sdk-cloudwatch` (v3) and now lives in `bin/`.

## Build and test

```
go test ./...
go build -o bin/aws-rds-metrics ./cmd/aws-rds-metrics
```

Release assets (tar.gz archives and a SHA512 checksum file) are built with
[GoReleaser](https://goreleaser.com/).

```
goreleaser release --clean
```

## License

Released under the MIT license. See [LICENSE](LICENSE).
