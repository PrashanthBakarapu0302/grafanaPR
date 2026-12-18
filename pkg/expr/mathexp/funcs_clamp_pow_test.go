package mathexp

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/grafana/grafana/pkg/infra/tracing"
	"github.com/stretchr/testify/require"
)

func labelsXY() data.Labels { return data.Labels{"x": "1"} }

// requireResultsEqual compares results like require.Equal, but treats NaN as equal to NaN.
func requireResultsEqual(t *testing.T, want, got Results) {
	t.Helper()
	require.Len(t, got.Values, len(want.Values))
	for i := range want.Values {
		require.Equal(t, want.Values[i].Type(), got.Values[i].Type())
		require.Equal(t, want.Values[i].GetLabels(), got.Values[i].GetLabels())
		require.Equal(t, valuePoints(want.Values[i]), valuePoints(got.Values[i]))
	}
}

// valuePoints returns each point of a value as a string, with NaN and null spelled out.
func valuePoints(v Value) []string {
	var out []string
	switch x := v.(type) {
	case Number:
		out = append(out, floatStr(x.GetFloat64Value()))
	case Scalar:
		out = append(out, floatStr(x.GetFloat64Value()))
	case Series:
		for i := range x.Len() {
			_, f := x.GetPoint(i)
			out = append(out, floatStr(f))
		}
	}
	return out
}

func floatStr(f *float64) string {
	switch {
	case f == nil:
		return "null"
	case math.IsNaN(*f):
		return "NaN"
	default:
		return fmt.Sprint(*f)
	}
}

func TestClampFunc(t *testing.T) {
	var tests = []struct {
		name      string
		expr      string
		vars      Vars
		newErrIs  require.ErrorAssertionFunc
		execErrIs require.ErrorAssertionFunc
		results   Results
	}{
		{
			name:      "clamp number within range is unchanged",
			expr:      "clamp($A, 0, 100)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("A", labelsXY(), new(50.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", labelsXY(), new(50.0))),
		},
		{
			name:      "clamp number below lo and above hi",
			expr:      "clamp($A, 0, 100)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("A", nil, new(-5.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(0.0))),
		},
		{
			name: "clamp series per point keeps type and labels",
			expr: "clamp($A, 0, 100)",
			vars: Vars{"A": resultValuesNoErr(makeSeries("A", labelsXY(),
				tp{time.Unix(5, 0), new(-2.0)},
				tp{time.Unix(10, 0), new(150.0)},
				tp{time.Unix(15, 0), new(42.0)},
			))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results: resultValuesNoErr(makeSeries("", labelsXY(),
				tp{time.Unix(5, 0), new(0.0)},
				tp{time.Unix(10, 0), new(100.0)},
				tp{time.Unix(15, 0), new(42.0)},
			)),
		},
		{
			name:      "clamp scalar keeps scalar type",
			expr:      "clamp(150, 0, 100)",
			vars:      Vars{},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(NewScalar("", new(100.0))),
		},
		{
			name:      "clamp NaN input stays NaN",
			expr:      "clamp($A, 0, 100)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(math.NaN())))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(math.NaN()))),
		},
		{
			name:      "clamp null input stays NaN",
			expr:      "clamp($A, 0, 100)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, nil))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(math.NaN()))),
		},
		{
			name:      "clamp +Inf input is clamped to hi",
			expr:      "clamp($A, 0, 100)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(math.Inf(1))))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(100.0))),
		},
		{
			name:      "clamp -Inf input is clamped to lo",
			expr:      "clamp($A, 0, 100)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(math.Inf(-1))))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(0.0))),
		},
		{
			name:      "clamp with NaN bound gives NaN",
			expr:      "clamp($A, nan(), 100)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(50.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(math.NaN()))),
		},
		{
			name:      "clamp with null bound gives NaN",
			expr:      "clamp($A, null(), 100)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(50.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(math.NaN()))),
		},
		{
			name:      "clamp with equal bounds returns the bound",
			expr:      "clamp($A, 7, 7)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(3.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(7.0))),
		},
		{
			name:      "clamp with lo greater than hi is an execution error",
			expr:      "clamp(5, 10, 1)",
			vars:      Vars{},
			newErrIs:  require.NoError,
			execErrIs: require.Error,
		},
		{
			name:      "clamp with lo greater than hi names both bounds",
			expr:      "clamp($A, 10, 1)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(5.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.Error,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := New(tt.expr)
			tt.newErrIs(t, err)
			if e != nil {
				res, err := e.Execute("", tt.vars, tracing.InitializeTracerForTest())
				tt.execErrIs(t, err)
				if tt.results.Values != nil {
					requireResultsEqual(t, tt.results, res)
				}
			}
		})
	}
}

func TestClampErrorMessage(t *testing.T) {
	e, err := New("clamp(5, 10, 1)")
	require.NoError(t, err)
	_, err = e.Execute("", Vars{}, tracing.InitializeTracerForTest())
	require.EqualError(t, err, "clamp: lo (10) must be <= hi (1)")
}

func TestPowFunc(t *testing.T) {
	var tests = []struct {
		name      string
		expr      string
		vars      Vars
		newErrIs  require.ErrorAssertionFunc
		execErrIs require.ErrorAssertionFunc
		results   Results
	}{
		{
			name:      "pow number",
			expr:      "pow($A, 2)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(3.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(9.0))),
		},
		{
			name: "pow series per point keeps labels",
			expr: "pow($A, 0.5)",
			vars: Vars{"A": resultValuesNoErr(makeSeries("A", labelsXY(),
				tp{time.Unix(5, 0), new(4.0)},
				tp{time.Unix(10, 0), new(9.0)},
			))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results: resultValuesNoErr(makeSeries("", labelsXY(),
				tp{time.Unix(5, 0), new(2.0)},
				tp{time.Unix(10, 0), new(3.0)},
			)),
		},
		{
			name:      "pow scalar keeps scalar type",
			expr:      "pow(2, 10)",
			vars:      Vars{},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(NewScalar("", new(1024.0))),
		},
		{
			name:      "pow NaN base stays NaN",
			expr:      "pow($A, 2)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(math.NaN())))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(math.NaN()))),
		},
		{
			name:      "pow null base stays NaN",
			expr:      "pow($A, 2)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, nil))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(math.NaN()))),
		},
		{
			name:      "pow +Inf base with positive exponent is +Inf",
			expr:      "pow($A, 2)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(math.Inf(1))))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(math.Inf(1)))),
		},
		{
			name:      "pow -Inf base with odd exponent is -Inf",
			expr:      "pow($A, 3)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(math.Inf(-1))))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(math.Inf(-1)))),
		},
		{
			name:      "pow NaN exponent gives NaN",
			expr:      "pow($A, nan())",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(2.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(math.NaN()))),
		},
		{
			name:      "pow null exponent gives NaN",
			expr:      "pow($A, null())",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(2.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(math.NaN()))),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := New(tt.expr)
			tt.newErrIs(t, err)
			if e != nil {
				res, err := e.Execute("", tt.vars, tracing.InitializeTracerForTest())
				tt.execErrIs(t, err)
				if tt.results.Values != nil {
					requireResultsEqual(t, tt.results, res)
				}
			}
		})
	}
}

func TestSqrtExpSignFuncs(t *testing.T) {
	var tests = []struct {
		name    string
		expr    string
		vars    Vars
		results Results
	}{
		{
			name:    "sqrt of number",
			expr:    "sqrt($A)",
			vars:    Vars{"A": resultValuesNoErr(makeNumber("", nil, new(16.0)))},
			results: resultValuesNoErr(makeNumber("", nil, new(4.0))),
		},
		{
			name:    "sqrt of negative is NaN",
			expr:    "sqrt($A)",
			vars:    Vars{"A": resultValuesNoErr(makeNumber("", nil, new(-1.0)))},
			results: resultValuesNoErr(makeNumber("", nil, new(math.NaN()))),
		},
		{
			name:    "sqrt of +Inf is +Inf",
			expr:    "sqrt($A)",
			vars:    Vars{"A": resultValuesNoErr(makeNumber("", nil, new(math.Inf(1))))},
			results: resultValuesNoErr(makeNumber("", nil, new(math.Inf(1)))),
		},
		{
			name:    "sqrt of -Inf is NaN",
			expr:    "sqrt($A)",
			vars:    Vars{"A": resultValuesNoErr(makeNumber("", nil, new(math.Inf(-1))))},
			results: resultValuesNoErr(makeNumber("", nil, new(math.NaN()))),
		},
		{
			name:    "sqrt of scalar",
			expr:    "sqrt(81)",
			vars:    Vars{},
			results: resultValuesNoErr(NewScalar("", new(9.0))),
		},
		{
			name:    "sqrt of null is NaN",
			expr:    "sqrt($A)",
			vars:    Vars{"A": resultValuesNoErr(makeNumber("", nil, nil))},
			results: resultValuesNoErr(makeNumber("", nil, new(math.NaN()))),
		},
		{
			name:    "exp of series per point",
			expr:    "exp($A)",
			vars:    Vars{"A": resultValuesNoErr(makeSeries("", nil, tp{time.Unix(5, 0), new(0.0)}))},
			results: resultValuesNoErr(makeSeries("", nil, tp{time.Unix(5, 0), new(1.0)})),
		},
		{
			name:    "exp of -Inf is 0",
			expr:    "exp($A)",
			vars:    Vars{"A": resultValuesNoErr(makeNumber("", nil, new(math.Inf(-1))))},
			results: resultValuesNoErr(makeNumber("", nil, new(0.0))),
		},
		{
			name:    "exp of NaN is NaN",
			expr:    "exp($A)",
			vars:    Vars{"A": resultValuesNoErr(makeNumber("", nil, new(math.NaN())))},
			results: resultValuesNoErr(makeNumber("", nil, new(math.NaN()))),
		},
		{
			name:    "sign positive negative zero",
			expr:    "sign($A)",
			vars:    Vars{"A": resultValuesNoErr(makeNumber("", nil, new(-3.5)))},
			results: resultValuesNoErr(makeNumber("", nil, new(-1.0))),
		},
		{
			name:    "sign of zero",
			expr:    "sign($A)",
			vars:    Vars{"A": resultValuesNoErr(makeNumber("", nil, new(0.0)))},
			results: resultValuesNoErr(makeNumber("", nil, new(0.0))),
		},
		{
			name:    "sign of positive",
			expr:    "sign($A)",
			vars:    Vars{"A": resultValuesNoErr(makeNumber("", nil, new(2.0)))},
			results: resultValuesNoErr(makeNumber("", nil, new(1.0))),
		},
		{
			name:    "sign of +Inf and -Inf",
			expr:    "sign($A)",
			vars:    Vars{"A": resultValuesNoErr(makeSeries("", nil, tp{time.Unix(5, 0), new(math.Inf(1))}, tp{time.Unix(10, 0), new(math.Inf(-1))}))},
			results: resultValuesNoErr(makeSeries("", nil, tp{time.Unix(5, 0), new(1.0)}, tp{time.Unix(10, 0), new(-1.0)})),
		},
		{
			name:    "sign of NaN stays NaN",
			expr:    "sign($A)",
			vars:    Vars{"A": resultValuesNoErr(makeNumber("", nil, new(math.NaN())))},
			results: resultValuesNoErr(makeNumber("", nil, new(math.NaN()))),
		},
		{
			name:    "sign of null stays NaN",
			expr:    "sign($A)",
			vars:    Vars{"A": resultValuesNoErr(makeNumber("", nil, nil))},
			results: resultValuesNoErr(makeNumber("", nil, new(math.NaN()))),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := New(tt.expr)
			require.NoError(t, err)
			res, err := e.Execute("", tt.vars, tracing.InitializeTracerForTest())
			require.NoError(t, err)
			requireResultsEqual(t, tt.results, res)
		})
	}
}

func TestClampPowArgumentErrors(t *testing.T) {
	tests := []struct {
		name    string
		expr    string
		wantErr string
	}{
		{name: "clamp with too few args", expr: "clamp($A, 1)", wantErr: "not enough arguments for clamp"},
		{name: "pow with no args", expr: "pow($A)", wantErr: "not enough arguments for pow"},
		{name: "clamp with too many args", expr: "clamp($A, 1, 2, 3)", wantErr: "too many arguments for clamp"},
		{name: "pow with too many args", expr: "pow($A, 1, 2)", wantErr: "too many arguments for pow"},
		{name: "sqrt with too many args", expr: "sqrt($A, 1)", wantErr: "too many arguments for sqrt"},
		{name: "clamp series as lo bound", expr: "clamp($A, $B, 1)", wantErr: "expected scalar, got seriesSet for argument 1"},
		{name: "clamp series as hi bound", expr: "clamp($A, 0, $B)", wantErr: "expected scalar, got seriesSet for argument 2"},
		{name: "pow series as exponent", expr: "pow($A, $B)", wantErr: "expected scalar, got seriesSet for argument 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(tt.expr)
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}
