package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"go.opentelemetry.io/contrib/otelconf"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Metrics       *MetricsConfig `yaml:"metrics"`
	Traces        *TracesConfig  `yaml:"traces"`
	Logs          *LogsConfig    `yaml:"logs"`
	OpenTelemetry map[string]any `yaml:"opentelemetry"`
	Executor      ExecutorConfig `yaml:"executor,omitempty"`
}

type Option func(*Config) error

// NewConfig creates a new Config with default values.
// It applies options in order. If an option fails, it returns the error immediately.
func NewConfig(options ...Option) (*Config, error) {
	c := &Config{}

	for _, option := range options {
		if err := option(c); err != nil {
			return nil, err
		}
	}

	return c, nil
}

func WithDefaultConfig(serviceVersion string) Option {
	return func(c *Config) error {
		c.Metrics = &MetricsConfig{Tasks: []MetricTask{}}
		c.Traces = &TracesConfig{Tasks: []SpanTask{}}
		c.Logs = &LogsConfig{Tasks: []LogTask{}}
		c.OpenTelemetry = NewOTelConfig(serviceVersion)
		c.Executor = NewExecutorConfig()
		return nil
	}
}

func WithMetricsConfig(metrics *MetricsConfig) Option {
	return func(c *Config) error {
		c.Metrics = metrics
		return nil
	}
}

// WithMetricTasks appends tasks to the metrics configuration, e.g: a task built from CLI flags.
func WithMetricTasks(tasks ...MetricTask) Option {
	return func(c *Config) error {
		if c.Metrics == nil {
			c.Metrics = &MetricsConfig{}
		}
		c.Metrics.Tasks = append(c.Metrics.Tasks, tasks...)
		return nil
	}
}

func WithOpenTelemetryConfig(otel map[string]any) Option {
	return func(c *Config) error {
		c.OpenTelemetry = otel
		return nil
	}
}

func WithTracesConfig(traces *TracesConfig) Option {
	return func(c *Config) error {
		c.Traces = traces
		return nil
	}
}

func WithLogsConfig(logs *LogsConfig) Option {
	return func(c *Config) error {
		c.Logs = logs
		return nil
	}
}

// WithSpanTasks appends tasks to the traces configuration, e.g: a task built from CLI flags.
func WithSpanTasks(tasks ...SpanTask) Option {
	return func(c *Config) error {
		if c.Traces == nil {
			c.Traces = &TracesConfig{}
		}
		c.Traces.Tasks = append(c.Traces.Tasks, tasks...)
		return nil
	}
}

func WithExecutorConfig(executor ExecutorConfig) Option {
	return func(c *Config) error {
		c.Executor = executor
		return nil
	}
}

// WithOtelConfigFile does a best effort load of the global otelconf from ~/.config/szgen/opentelemetry.yaml.
// this file contains OpenTelemetry SDK configuration.
func WithOtelConfigFile() Option {
	return func(c *Config) error {
		xdgConfigHome := os.Getenv("XDG_CONFIG_HOME")
		if xdgConfigHome == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil
			}
			xdgConfigHome = filepath.Join(home, ".config")
		}
		userOtelConfig := filepath.Join(xdgConfigHome, "szgen", "opentelemetry.yaml")

		if _, err := os.Stat(userOtelConfig); err == nil {
			slog.Debug("Loading user config", "path", userOtelConfig)

			data, err := os.ReadFile(userOtelConfig)
			if err != nil {
				return fmt.Errorf("failed to read otelconf file %s: %w", userOtelConfig, err)
			}

			var userCfg map[string]any
			if err := yaml.Unmarshal(data, &userCfg); err != nil {
				return fmt.Errorf("failed to unmarshal otelconf file %s: %w", userOtelConfig, err)
			}
			c.OpenTelemetry = MergeOTelConfig(c.OpenTelemetry, userCfg)
		}
		return nil
	}
}

// WithSzgenConfigFile loads the main szgen configuration file with pre-recorded tasks in a yaml file.
// Unknown keys are rejected, so a typo does not silently drop part of the configuration.
func WithSzgenConfigFile(path string) Option {
	return func(c *Config) error {
		if path == "" {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("failed to read szgen config file %s: %w", path, err)
		}

		// Decode the opentelemetry section on its own so it can be deep merged into the current one.
		base := c.OpenTelemetry
		c.OpenTelemetry = nil
		decoder := yaml.NewDecoder(bytes.NewReader(data))
		decoder.KnownFields(true)
		// An empty file is reported as io.EOF, it is not an error here: validation reports the missing tasks.
		if err := decoder.Decode(c); err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("failed to unmarshal szgen config file %s: %w", path, err)
		}
		c.OpenTelemetry = MergeOTelConfig(base, c.OpenTelemetry)
		return nil
	}
}

func (c *Config) Validate() error {
	var metricCount, traceCount, logCount int
	if c.Metrics != nil {
		metricCount = len(c.Metrics.Tasks)
	}
	if c.Traces != nil {
		traceCount = len(c.Traces.Tasks)
	}
	if c.Logs != nil {
		logCount = len(c.Logs.Tasks)
	}
	if metricCount+traceCount+logCount == 0 {
		return fmt.Errorf("no tasks defined in configuration")
	}

	if err := c.Executor.Validate(); err != nil {
		return err
	}

	if c.Metrics != nil {
		for i, metric := range c.Metrics.Tasks {
			if err := metric.Validate(); err != nil {
				return fmt.Errorf("metric[%d]: %w", i, err)
			}
		}
	}

	if c.Traces != nil {
		for i, span := range c.Traces.Tasks {
			if err := span.Validate(); err != nil {
				return fmt.Errorf("trace[%d]: %w", i, err)
			}
		}
	}

	if c.Logs != nil {
		for i, logTask := range c.Logs.Tasks {
			if err := logTask.Validate(); err != nil {
				return fmt.Errorf("log[%d]: %w", i, err)
			}
		}
	}

	return c.ValidateOpenTelemetry()
}

// ValidateOpenTelemetry checks that the OpenTelemetry section is a valid otelconf document.
func (c *Config) ValidateOpenTelemetry() error {
	if len(c.OpenTelemetry) == 0 {
		return fmt.Errorf("no opentelemetry configuration found")
	}

	data, err := yaml.Marshal(c.OpenTelemetry)
	if err != nil {
		return fmt.Errorf("failed to marshal otelconf configuration: %w", err)
	}

	_, err = otelconf.ParseYAML(data)
	if err != nil {
		return fmt.Errorf("failed to parse otelconf schema: %w", err)
	}

	return nil
}
