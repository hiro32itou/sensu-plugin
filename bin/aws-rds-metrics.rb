#! /usr/bin/env ruby
#
# aws-rds-metrics
#
# DESCRIPTION:
#   Fetch Amazon RDS metrics from CloudWatch
#
# OUTPUT:
#   metric-data (Graphite plaintext; set output_metric_format to
#   graphite_plaintext in the Sensu Go check definition)
#
# PLATFORMS:
#   Linux
#
# DEPENDENCIES:
#   gem: aws-sdk-cloudwatch
#   gem: sensu-plugin
#
# USAGE:
#   aws-rds-metrics.rb -r ap-northeast-1 -i mydb
#
#   Credentials are resolved by the AWS SDK default chain: the
#   AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY environment variables (set them
#   with Sensu Go secrets), a shared credentials file, or an instance role.
#
# LICENSE:
#   Copyright 2014 hiro32itou
#   Released under the same terms as Sensu (the MIT license); see LICENSE
#   for details.
#

require 'sensu-plugin/metric/cli'
require 'aws-sdk-cloudwatch'

class AwsRDSMetrics < Sensu::Plugin::Metric::CLI::Graphite
  METRICS = %w[
    BinLogDiskUsage
    CPUUtilization
    DatabaseConnections
    DiskQueueDepth
    FreeStorageSpace
    FreeableMemory
    NetworkReceiveThroughput
    NetworkTransmitThroughput
    ReadIOPS
    ReadLatency
    ReadThroughput
    ReplicaLag
    SwapUsage
    WriteIOPS
    WriteLatency
    WriteThroughput
  ].freeze

  # option value => [CloudWatch statistic name, datapoint attribute]
  STATISTICS = {
    'average' => ['Average', :average],
    'minimum' => ['Minimum', :minimum],
    'maximum' => ['Maximum', :maximum],
    'samplecount' => ['SampleCount', :sample_count],
    'sum' => ['Sum', :sum]
  }.freeze

  option :aws_access_key,
         description: "AWS Access Key. Prefer ENV['AWS_ACCESS_KEY_ID'] or an instance role",
         short: '-a AWS_ACCESS_KEY',
         long: '--aws-access-key AWS_ACCESS_KEY'

  option :aws_secret_access_key,
         description: "AWS Secret Access Key. Prefer ENV['AWS_SECRET_ACCESS_KEY'] or an instance role",
         short: '-k AWS_SECRET_ACCESS_KEY',
         long: '--aws-secret-access-key AWS_SECRET_ACCESS_KEY'

  option :aws_region,
         description: "AWS Region (such as us-east-1). Defaults to ENV['AWS_REGION']",
         short: '-r AWS_REGION',
         long: '--aws-region REGION',
         default: ENV['AWS_REGION']

  option :dbinstanceidentifier,
         description: 'RDS Instance Identifier',
         short: '-i DB_INSTANCE_IDENTIFIER',
         long: '--instance-id DB_INSTANCE_IDENTIFIER',
         required: true

  option :scheme,
         description: 'Metric naming scheme, text to prepend to metric (default: the instance identifier)',
         short: '-s SCHEME',
         long: '--scheme SCHEME',
         default: ''

  option :fetch_age,
         description: 'How long ago to fetch metrics for, in seconds',
         short: '-f AGE',
         long: '--fetch-age AGE',
         default: 60,
         proc: proc(&:to_i)

  option :period,
         description: 'CloudWatch period in seconds (a multiple of 60)',
         short: '-p PERIOD',
         long: '--period PERIOD',
         default: 120,
         proc: proc(&:to_i)

  option :statistics_type,
         description: "Statistic to fetch: 'average', 'minimum', 'maximum', 'samplecount' or 'sum'",
         short: '-t STATISTICS_TYPE',
         long: '--statistics-type STATISTICS_TYPE',
         default: 'average'

  def cloud_watch
    params = {}
    params[:region] = config[:aws_region] if config[:aws_region]
    if config[:aws_access_key] && config[:aws_secret_access_key]
      params[:access_key_id] = config[:aws_access_key]
      params[:secret_access_key] = config[:aws_secret_access_key]
    end
    Aws::CloudWatch::Client.new(params)
  end

  def run
    statistic, attribute = STATISTICS[config[:statistics_type].to_s.downcase]
    if statistic.nil?
      puts "Unknown statistics type: #{config[:statistics_type]}"
      unknown
    end

    graphitepath = config[:scheme].to_s.empty? ? config[:dbinstanceidentifier] : config[:scheme]

    begin
      client = cloud_watch
      end_time = Time.now - config[:fetch_age]
      start_time = end_time - config[:period]

      METRICS.each do |name|
        resp = client.get_metric_statistics(
          namespace: 'AWS/RDS',
          metric_name: name,
          dimensions: [
            { name: 'DBInstanceIdentifier', value: config[:dbinstanceidentifier] }
          ],
          start_time: start_time,
          end_time: end_time,
          period: config[:period],
          statistics: [statistic]
        )

        # CloudWatch does not order datapoints; report the newest one.
        # Metrics without data (e.g. ReplicaLag on a primary) are skipped.
        datapoint = resp.datapoints.max_by(&:timestamp)
        next if datapoint.nil? || datapoint[attribute].nil?

        output "#{graphitepath}.#{name.downcase}", datapoint[attribute], datapoint.timestamp.to_i
      end
    rescue StandardError => e
      puts "Error: exception: #{e}"
      critical
    end
    ok
  end
end
