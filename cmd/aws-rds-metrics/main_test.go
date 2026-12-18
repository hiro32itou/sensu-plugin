package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/sensu/sensu-plugin-sdk/sensu"
)

type fakeCloudWatch struct {
	inputs     []*cloudwatch.GetMetricStatisticsInput
	datapoints map[string][]types.Datapoint
	err        error
}

func (f *fakeCloudWatch) GetMetricStatistics(_ context.Context, in *cloudwatch.GetMetricStatisticsInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricStatisticsOutput, error) {
	f.inputs = append(f.inputs, in)
	if f.err != nil {
		return nil, f.err
	}
	return &cloudwatch.GetMetricStatisticsOutput{Datapoints: f.datapoints[*in.MetricName]}, nil
}

var now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func TestCollect(t *testing.T) {
	older := now.Add(-4 * time.Minute)
	newer := now.Add(-2 * time.Minute)
	fake := &fakeCloudWatch{datapoints: map[string][]types.Datapoint{
		"CPUUtilization": {
			{Timestamp: aws.Time(older), Average: aws.Float64(10), Maximum: aws.Float64(20)},
			{Timestamp: aws.Time(newer), Average: aws.Float64(12.5), Maximum: aws.Float64(30)},
		},
		"FreeStorageSpace": {
			{Timestamp: aws.Time(newer), Maximum: aws.Float64(1.5e10)},
		},
	}}
	c := Config{InstanceID: "mydb", FetchAge: 60, Period: 120, Statistic: "Maximum"}

	var buf bytes.Buffer
	if err := collect(context.Background(), fake, c, now, &buf); err != nil {
		t.Fatal(err)
	}

	want := "mydb.cpuutilization 30 1797595080\nmydb.freestoragespace 1.5e+10 1797595080\n"
	if got := buf.String(); got != want {
		t.Errorf("output:\n got %q\nwant %q", got, want)
	}

	if len(fake.inputs) != len(rdsMetrics) {
		t.Fatalf("got %d requests, want %d", len(fake.inputs), len(rdsMetrics))
	}
	in := fake.inputs[0]
	if *in.Namespace != "AWS/RDS" || *in.Dimensions[0].Name != "DBInstanceIdentifier" || *in.Dimensions[0].Value != "mydb" {
		t.Errorf("unexpected namespace/dimensions: %v %v", *in.Namespace, in.Dimensions)
	}
	if !in.EndTime.Equal(now.Add(-60*time.Second)) || !in.StartTime.Equal(now.Add(-180*time.Second)) {
		t.Errorf("unexpected time range: %v - %v", in.StartTime, in.EndTime)
	}
	if *in.Period != 120 || len(in.Statistics) != 1 || in.Statistics[0] != types.StatisticMaximum {
		t.Errorf("unexpected period/statistics: %v %v", *in.Period, in.Statistics)
	}
}

func TestCollectScheme(t *testing.T) {
	fake := &fakeCloudWatch{datapoints: map[string][]types.Datapoint{
		"ReadIOPS": {{Timestamp: aws.Time(now), Average: aws.Float64(3)}},
	}}
	c := Config{InstanceID: "mydb", Scheme: "prod.rds.mydb", FetchAge: 60, Period: 120, Statistic: "average"}

	var buf bytes.Buffer
	if err := collect(context.Background(), fake, c, now, &buf); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); !strings.HasPrefix(got, "prod.rds.mydb.readiops 3 ") {
		t.Errorf("unexpected output %q", got)
	}
}

func TestCollectError(t *testing.T) {
	fake := &fakeCloudWatch{err: errors.New("access denied")}
	c := Config{InstanceID: "mydb", FetchAge: 60, Period: 120, Statistic: "average"}

	var buf bytes.Buffer
	err := collect(context.Background(), fake, c, now, &buf)
	if err == nil || !strings.Contains(err.Error(), "access denied") {
		t.Errorf("got error %v, want access denied", err)
	}
	if buf.Len() != 0 {
		t.Errorf("unexpected output %q", buf.String())
	}
}

func TestCheckArgs(t *testing.T) {
	valid := Config{InstanceID: "mydb", FetchAge: 60, Period: 120, Statistic: "average"}
	cases := []struct {
		name   string
		mutate func(*Config)
		want   int
	}{
		{"valid", func(*Config) {}, sensu.CheckStateOK},
		{"statistic is case-insensitive", func(c *Config) { c.Statistic = "SampleCount" }, sensu.CheckStateOK},
		{"missing instance", func(c *Config) { c.InstanceID = "" }, sensu.CheckStateWarning},
		{"unknown statistic", func(c *Config) { c.Statistic = "median" }, sensu.CheckStateWarning},
		{"bad period", func(c *Config) { c.Period = 90 }, sensu.CheckStateWarning},
		{"negative fetch age", func(c *Config) { c.FetchAge = -1 }, sensu.CheckStateWarning},
	}
	saved := plugin
	defer func() { plugin = saved }()
	for _, tc := range cases {
		plugin = valid
		tc.mutate(&plugin)
		got, err := checkArgs(nil)
		if got != tc.want || (err != nil) != (tc.want != sensu.CheckStateOK) {
			t.Errorf("%s: got (%d, %v), want status %d", tc.name, got, err, tc.want)
		}
	}
}
