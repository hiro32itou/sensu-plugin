// aws-rds-metrics is a Sensu Go check that fetches Amazon RDS metrics from
// CloudWatch and prints them in Graphite plaintext format.
//
// Copyright 2014 hiro32itou
// Released under the MIT license; see LICENSE for details.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	corev2 "github.com/sensu/core/v2"
	"github.com/sensu/sensu-plugin-sdk/sensu"
)

// Config holds the plugin options.
type Config struct {
	sensu.PluginConfig
	Region     string
	InstanceID string
	Scheme     string
	FetchAge   int
	Period     int
	Statistic  string
}

// cloudWatchAPI is the part of the CloudWatch client the plugin uses.
type cloudWatchAPI interface {
	GetMetricStatistics(ctx context.Context, in *cloudwatch.GetMetricStatisticsInput, optFns ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricStatisticsOutput, error)
}

var (
	plugin = Config{
		PluginConfig: sensu.PluginConfig{
			Name:     "aws-rds-metrics",
			Short:    "Fetch Amazon RDS metrics from CloudWatch",
			Keyspace: "sensu.io/plugins/aws-rds-metrics/config",
		},
	}

	options = []sensu.ConfigOption{
		&sensu.PluginConfigOption[string]{
			Path:      "region",
			Env:       "AWS_REGION",
			Argument:  "aws-region",
			Shorthand: "r",
			Usage:     "AWS region (such as us-east-1). Falls back to the AWS SDK default chain when empty",
			Value:     &plugin.Region,
		},
		&sensu.PluginConfigOption[string]{
			Path:      "instance-id",
			Env:       "RDS_INSTANCE_ID",
			Argument:  "instance-id",
			Shorthand: "i",
			Usage:     "RDS DB instance identifier (required)",
			Value:     &plugin.InstanceID,
		},
		&sensu.PluginConfigOption[string]{
			Path:      "scheme",
			Env:       "RDS_METRICS_SCHEME",
			Argument:  "scheme",
			Shorthand: "s",
			Usage:     "Metric naming scheme, text to prepend to metric (default: the instance identifier)",
			Value:     &plugin.Scheme,
		},
		&sensu.PluginConfigOption[int]{
			Path:      "fetch-age",
			Env:       "RDS_METRICS_FETCH_AGE",
			Argument:  "fetch-age",
			Shorthand: "f",
			Default:   60,
			Usage:     "How long ago to fetch metrics for, in seconds",
			Value:     &plugin.FetchAge,
		},
		&sensu.PluginConfigOption[int]{
			Path:      "period",
			Env:       "RDS_METRICS_PERIOD",
			Argument:  "period",
			Shorthand: "p",
			Default:   120,
			Usage:     "CloudWatch period in seconds (a multiple of 60)",
			Value:     &plugin.Period,
		},
		&sensu.PluginConfigOption[string]{
			Path:      "statistics-type",
			Env:       "RDS_METRICS_STATISTICS_TYPE",
			Argument:  "statistics-type",
			Shorthand: "t",
			Default:   "average",
			Usage:     "Statistic to fetch: average, minimum, maximum, samplecount or sum",
			Value:     &plugin.Statistic,
		},
	}

	// rdsMetrics are the AWS/RDS metric names that are fetched.
	rdsMetrics = []string{
		"BinLogDiskUsage",
		"CPUUtilization",
		"DatabaseConnections",
		"DiskQueueDepth",
		"FreeStorageSpace",
		"FreeableMemory",
		"NetworkReceiveThroughput",
		"NetworkTransmitThroughput",
		"ReadIOPS",
		"ReadLatency",
		"ReadThroughput",
		"ReplicaLag",
		"SwapUsage",
		"WriteIOPS",
		"WriteLatency",
		"WriteThroughput",
	}

	statistics = map[string]types.Statistic{
		"average":     types.StatisticAverage,
		"minimum":     types.StatisticMinimum,
		"maximum":     types.StatisticMaximum,
		"samplecount": types.StatisticSampleCount,
		"sum":         types.StatisticSum,
	}
)

func main() {
	check := sensu.NewCheck(&plugin.PluginConfig, options, checkArgs, executeCheck, false)
	check.Execute()
}

func checkArgs(_ *corev2.Event) (int, error) {
	if plugin.InstanceID == "" {
		return sensu.CheckStateWarning, fmt.Errorf("--instance-id or RDS_INSTANCE_ID environment variable is required")
	}
	if _, ok := statistics[strings.ToLower(plugin.Statistic)]; !ok {
		return sensu.CheckStateWarning, fmt.Errorf("--statistics-type must be one of average, minimum, maximum, samplecount or sum, got %q", plugin.Statistic)
	}
	if plugin.Period < 60 || plugin.Period%60 != 0 {
		return sensu.CheckStateWarning, fmt.Errorf("--period must be a multiple of 60, got %d", plugin.Period)
	}
	if plugin.FetchAge < 0 {
		return sensu.CheckStateWarning, fmt.Errorf("--fetch-age must not be negative, got %d", plugin.FetchAge)
	}
	return sensu.CheckStateOK, nil
}

func executeCheck(_ *corev2.Event) (int, error) {
	ctx := context.Background()

	var loadOpts []func(*config.LoadOptions) error
	if plugin.Region != "" {
		loadOpts = append(loadOpts, config.WithRegion(plugin.Region))
	}
	// Credentials come from the AWS SDK default chain: environment variables,
	// shared config, or an instance/task role.
	cfg, err := config.LoadDefaultConfig(ctx, loadOpts...)
	if err != nil {
		return sensu.CheckStateCritical, fmt.Errorf("failed to load AWS config: %w", err)
	}

	if err := collect(ctx, cloudwatch.NewFromConfig(cfg), plugin, time.Now(), os.Stdout); err != nil {
		return sensu.CheckStateCritical, err
	}
	return sensu.CheckStateOK, nil
}

// collect fetches every RDS metric and writes the newest datapoint of each to
// w as "<scheme>.<metric> <value> <timestamp>". Metrics without datapoints
// (for example ReplicaLag on a primary) are skipped.
func collect(ctx context.Context, client cloudWatchAPI, c Config, now time.Time, w io.Writer) error {
	stat := statistics[strings.ToLower(c.Statistic)]
	scheme := c.Scheme
	if scheme == "" {
		scheme = c.InstanceID
	}

	endTime := now.Add(-time.Duration(c.FetchAge) * time.Second)
	startTime := endTime.Add(-time.Duration(c.Period) * time.Second)

	for _, name := range rdsMetrics {
		out, err := client.GetMetricStatistics(ctx, &cloudwatch.GetMetricStatisticsInput{
			Namespace:  aws.String("AWS/RDS"),
			MetricName: aws.String(name),
			Dimensions: []types.Dimension{
				{Name: aws.String("DBInstanceIdentifier"), Value: aws.String(c.InstanceID)},
			},
			StartTime:  aws.Time(startTime),
			EndTime:    aws.Time(endTime),
			Period:     aws.Int32(int32(c.Period)),
			Statistics: []types.Statistic{stat},
		})
		if err != nil {
			return fmt.Errorf("failed to get %s: %w", name, err)
		}

		dp, ok := latest(out.Datapoints)
		if !ok {
			continue
		}
		value, ok := statValue(dp, stat)
		if !ok {
			continue
		}
		fmt.Fprintf(w, "%s.%s %v %d\n", scheme, strings.ToLower(name), value, dp.Timestamp.Unix())
	}
	return nil
}

// latest returns the datapoint with the newest timestamp. CloudWatch does not
// return datapoints in any particular order.
func latest(dps []types.Datapoint) (types.Datapoint, bool) {
	dated := make([]types.Datapoint, 0, len(dps))
	for _, dp := range dps {
		if dp.Timestamp != nil {
			dated = append(dated, dp)
		}
	}
	if len(dated) == 0 {
		return types.Datapoint{}, false
	}
	sort.Slice(dated, func(i, j int) bool {
		return dated[i].Timestamp.After(*dated[j].Timestamp)
	})
	return dated[0], true
}

func statValue(dp types.Datapoint, stat types.Statistic) (float64, bool) {
	var v *float64
	switch stat {
	case types.StatisticAverage:
		v = dp.Average
	case types.StatisticMinimum:
		v = dp.Minimum
	case types.StatisticMaximum:
		v = dp.Maximum
	case types.StatisticSampleCount:
		v = dp.SampleCount
	case types.StatisticSum:
		v = dp.Sum
	}
	if v == nil {
		return 0, false
	}
	return *v, true
}
