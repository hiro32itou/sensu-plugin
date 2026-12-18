sensu-plugin
============

[English](README.md) | 日本語

> このリポジトリは 2014 年 12 月に作成したもので、2026-12-18 に作り直しました。
> GitHub に表示される作成日は作り直した日付です。

[Sensu Go](https://sensu.io/) 向けのチェックプラグインです。

## aws-rds-metrics

CloudWatch から Amazon RDS のメトリクスを取得し、Graphite plaintext 形式で出力します。
同じ動作をする実装が 2 つあります。

| 実装 | 場所 | 必要なもの |
| --- | --- | --- |
| Go 版 | `cmd/aws-rds-metrics` | なし (単体バイナリ) |
| Ruby 版 | `bin/aws-rds-metrics.rb` | Ruby、`sensu-plugin` と `aws-sdk-cloudwatch` の gem |

### 出力

```
mydb.cpuutilization 12.5 1797595080
mydb.freestoragespace 15000000000 1797595080
```

取得するメトリクスは BinLogDiskUsage、CPUUtilization、DatabaseConnections、DiskQueueDepth、
FreeStorageSpace、FreeableMemory、NetworkReceiveThroughput、NetworkTransmitThroughput、
ReadIOPS、ReadLatency、ReadThroughput、ReplicaLag、SwapUsage、WriteIOPS、WriteLatency、
WriteThroughput です。データポイントのないメトリクス (プライマリの ReplicaLag など) は出力しません。

### オプション

| オプション | 既定値 | 説明 |
| --- | --- | --- |
| `-i`, `--instance-id` | (必須) | RDS の DB インスタンス識別子 |
| `-r`, `--aws-region` | `AWS_REGION` | AWS リージョン |
| `-s`, `--scheme` | インスタンス識別子 | メトリクス名の前に付ける文字列 |
| `-f`, `--fetch-age` | `60` | 何秒前までのデータを取得するか |
| `-p`, `--period` | `120` | CloudWatch の period (秒、60 の倍数) |
| `-t`, `--statistics-type` | `average` | `average`、`minimum`、`maximum`、`samplecount`、`sum` |

Go 版は環境変数 (`RDS_INSTANCE_ID`、`RDS_METRICS_SCHEME`、`RDS_METRICS_FETCH_AGE`、
`RDS_METRICS_PERIOD`、`RDS_METRICS_STATISTICS_TYPE`) と、キースペース
`sensu.io/plugins/aws-rds-metrics/config` のアノテーション (`instance-id` など) でも指定できます。

### 認証情報

AWS SDK の既定の順序で解決します。環境変数 `AWS_ACCESS_KEY_ID` と `AWS_SECRET_ACCESS_KEY`
(Sensu Go の secrets で渡す)、共有認証情報ファイル、インスタンスロールのいずれかを使ってください。
必要な権限は `cloudwatch:GetMetricStatistics` です。

Ruby 版には互換のため `-a` と `-k` が残っていますが、チェック定義にキーが平文で残るので非推奨です。

### チェック定義の例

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

Ruby 版を使う場合は `command` を `aws-rds-metrics.rb ...` にし、Ruby ランタイムのアセット
(`sensu/sensu-ruby-runtime`) と、`Gemfile` の gem を含むアセットを `runtime_assets` に加えます。

### 2014 年版からの変更点

- `--aws-access-key` と `--aws-secret-access-key` は必須ではなくなりました。
- `--instance_id`、`--fetch_age`、`--statistics_type` は `--instance-id`、`--fetch-age`、
  `--statistics-type` になりました。短いオプション (`-i`、`-f`、`-t`) はそのままです。
- `--statistics-type` に関係なく平均値を出力していた不具合を直しました。
- データポイントが複数あるときは最新のものを出力します。
- `--fetch_age` が値を受け取れなかった不具合を直しました。
- `--period` を追加しました。
- Ruby 版は `aws-sdk` v1 から `aws-sdk-cloudwatch` (v3) に移行し、`bin/` に移動しました。

## ビルドとテスト

```
go test ./...
go build -o bin/aws-rds-metrics ./cmd/aws-rds-metrics
```

リリース用のアセット (tar.gz と SHA512 チェックサム) は [GoReleaser](https://goreleaser.com/) で作ります。

```
goreleaser release --clean
```

## ライセンス

MIT ライセンスです。[LICENSE](LICENSE) を参照してください。
