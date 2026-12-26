package config

import (
	"testing"
	"time"

	"github.com/neonmei/szgen/internal/consts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestNewSpanTask(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		st := NewSpanTask()
		assert.Equal(t, consts.DefaultSpanName, st.Name)
		assert.Equal(t, consts.DefaultSpanDuration, st.Duration)
		assert.Equal(t, consts.DefaultSpanKind, st.Kind)
		assert.Equal(t, consts.DefaultSpanStatus, st.Status)
		assert.Equal(t, consts.DefaultCount, st.Count)
		assert.Equal(t, consts.DefaultRate, st.Rate)
		assert.Zero(t, st.StartOffset)
		assert.Empty(t, st.TraceID)
		assert.Empty(t, st.ParentSpanID)
		assert.Empty(t, st.Children)
	})

	t.Run("with options", func(t *testing.T) {
		st := NewSpanTask(
			WithSpanName("checkout"),
			WithSpanDuration(30*time.Second),
			WithSpanStartOffset(500*time.Millisecond),
			WithSpanKind(consts.SpanKindServer),
			WithSpanStatus(consts.SpanStatusError),
			WithSpanStatusDescription("payment declined"),
			WithTraceID("4bf92f3577b34da6a3ce929d0e0e4736"),
			WithParentSpanID("00f067aa0ba902b7"),
			WithSpanAttributes(map[string]any{"http.method": "POST"}),
			WithSpanCount(10),
			WithSpanRate(2*time.Second),
			WithChildren(*NewSpanTask(WithSpanName("db.query"))),
		)

		assert.Equal(t, "checkout", st.Name)
		assert.Equal(t, 30*time.Second, st.Duration)
		assert.Equal(t, 500*time.Millisecond, st.StartOffset)
		assert.Equal(t, consts.SpanKindServer, st.Kind)
		assert.Equal(t, consts.SpanStatusError, st.Status)
		assert.Equal(t, "payment declined", st.StatusDescription)
		assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", st.TraceID)
		assert.Equal(t, "00f067aa0ba902b7", st.ParentSpanID)
		assert.Equal(t, map[string]any{"http.method": "POST"}, st.Attributes)
		assert.Equal(t, 10, st.Count)
		assert.Equal(t, 2*time.Second, st.Rate)
		require.Len(t, st.Children, 1)
		assert.Equal(t, "db.query", st.Children[0].Name)
	})
}

func TestSpanTask_Validate(t *testing.T) {
	tests := []struct {
		name    string
		task    SpanTask
		wantErr string
	}{
		{
			name: "valid task",
			task: *NewSpanTask(),
		},
		{
			name: "valid task with parent",
			task: *NewSpanTask(
				WithTraceID("4bf92f3577b34da6a3ce929d0e0e4736"),
				WithParentSpanID("00f067aa0ba902b7"),
			),
		},
		{
			name:    "empty name",
			task:    *NewSpanTask(WithSpanName("")),
			wantErr: "span name cannot be empty",
		},
		{
			name:    "invalid kind",
			task:    *NewSpanTask(WithSpanKind("invalid")),
			wantErr: "invalid span kind",
		},
		{
			name:    "invalid status",
			task:    *NewSpanTask(WithSpanStatus("invalid")),
			wantErr: "invalid span status",
		},
		{
			name:    "status description without error status",
			task:    *NewSpanTask(WithSpanStatusDescription("boom")),
			wantErr: "status description requires status",
		},
		{
			name:    "negative duration",
			task:    *NewSpanTask(WithSpanDuration(-time.Second)),
			wantErr: "duration cannot be negative",
		},
		{
			name:    "invalid trace id",
			task:    *NewSpanTask(WithTraceID("not-hex")),
			wantErr: "invalid trace id",
		},
		{
			name:    "zero trace id",
			task:    *NewSpanTask(WithTraceID("00000000000000000000000000000000")),
			wantErr: "invalid trace id",
		},
		{
			name:    "invalid parent span id",
			task:    *NewSpanTask(WithTraceID("4bf92f3577b34da6a3ce929d0e0e4736"), WithParentSpanID("not-hex")),
			wantErr: "invalid span id",
		},
		{
			name:    "parent span id without trace id",
			task:    *NewSpanTask(WithParentSpanID("00f067aa0ba902b7")),
			wantErr: "parent span id requires a trace id",
		},
		{
			name:    "negative start offset",
			task:    *NewSpanTask(WithSpanStartOffset(-time.Second)),
			wantErr: "start offset cannot be negative",
		},
		{
			name:    "zero count",
			task:    *NewSpanTask(WithSpanCount(0)),
			wantErr: "count must be positive",
		},
		{
			name:    "zero rate",
			task:    *NewSpanTask(WithSpanRate(0)),
			wantErr: "rate must be positive",
		},
		{
			name: "valid tree",
			task: *NewSpanTask(
				WithSpanName("root"),
				WithChildren(*NewSpanTask(
					WithSpanName("child"),
					WithSpanStartOffset(time.Second),
					WithChildren(*NewSpanTask(WithSpanName("grandchild"))),
				)),
			),
		},
		{
			name:    "child with empty name",
			task:    *NewSpanTask(WithChildren(SpanTask{})),
			wantErr: "span name cannot be empty",
		},
		{
			name:    "child with trace id",
			task:    *NewSpanTask(WithChildren(*NewSpanTask(WithTraceID("4bf92f3577b34da6a3ce929d0e0e4736")))),
			wantErr: "children cannot set trace_id or parent_span_id",
		},
		{
			name:    "child with parent span id",
			task:    *NewSpanTask(WithChildren(*NewSpanTask(WithParentSpanID("00f067aa0ba902b7")))),
			wantErr: "children cannot set trace_id or parent_span_id",
		},
		{
			name:    "invalid deep child",
			task:    *NewSpanTask(WithChildren(*NewSpanTask(WithChildren(*NewSpanTask(WithSpanKind("invalid")))))),
			wantErr: "invalid span kind",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.task.Validate()
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestSpanTask_UnmarshalYAML(t *testing.T) {
	t.Run("partial config uses defaults", func(t *testing.T) {
		yamlData := `
name: checkout
duration: 30s
`
		var st SpanTask
		err := yaml.Unmarshal([]byte(yamlData), &st)
		assert.NoError(t, err)

		assert.Equal(t, "checkout", st.Name)
		assert.Equal(t, 30*time.Second, st.Duration)

		// Defaults
		assert.Equal(t, consts.DefaultSpanKind, st.Kind)
		assert.Equal(t, consts.DefaultSpanStatus, st.Status)
	})

	t.Run("full config overrides defaults", func(t *testing.T) {
		yamlData := `
name: db.query
duration: 2s
start_offset: 500ms
kind: client
status: error
status_description: "connection refused"
trace_id: "4bf92f3577b34da6a3ce929d0e0e4736"
parent_span_id: "00f067aa0ba902b7"
count: 10
rate: 2s
attributes:
  db.system: postgresql
`
		var st SpanTask
		err := yaml.Unmarshal([]byte(yamlData), &st)
		assert.NoError(t, err)

		assert.Equal(t, "db.query", st.Name)
		assert.Equal(t, 2*time.Second, st.Duration)
		assert.Equal(t, 500*time.Millisecond, st.StartOffset)
		assert.Equal(t, consts.SpanKindClient, st.Kind)
		assert.Equal(t, consts.SpanStatusError, st.Status)
		assert.Equal(t, "connection refused", st.StatusDescription)
		assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", st.TraceID)
		assert.Equal(t, "00f067aa0ba902b7", st.ParentSpanID)
		assert.Equal(t, 10, st.Count)
		assert.Equal(t, 2*time.Second, st.Rate)
		assert.Equal(t, map[string]any{"db.system": "postgresql"}, st.Attributes)
		assert.NoError(t, st.Validate())
	})

	t.Run("nested children use defaults recursively", func(t *testing.T) {
		yamlData := `
name: checkout
duration: 30s
children:
  - name: db.query
    start_offset: 1s
    children:
      - name: db.connect
`
		var st SpanTask
		err := yaml.Unmarshal([]byte(yamlData), &st)
		assert.NoError(t, err)
		assert.NoError(t, st.Validate())

		require.Len(t, st.Children, 1)
		child := st.Children[0]
		assert.Equal(t, "db.query", child.Name)
		assert.Equal(t, time.Second, child.StartOffset)
		assert.Equal(t, consts.DefaultSpanKind, child.Kind)
		assert.Equal(t, consts.DefaultCount, child.Count)

		require.Len(t, child.Children, 1)
		assert.Equal(t, "db.connect", child.Children[0].Name)
		assert.Equal(t, consts.DefaultSpanKind, child.Children[0].Kind)
	})

	t.Run("name is required", func(t *testing.T) {
		for _, yamlData := range []string{"duration: 1s", "{name: checkout, children: [{duration: 1s}]}"} {
			var st SpanTask
			require.NoError(t, yaml.Unmarshal([]byte(yamlData), &st))
			assert.ErrorContains(t, st.Validate(), "span name cannot be empty")
		}
	})

	t.Run("invalid yaml", func(t *testing.T) {
		var st SpanTask
		err := yaml.Unmarshal([]byte("name: [a, b]"), &st)
		assert.Error(t, err)
	})
}
