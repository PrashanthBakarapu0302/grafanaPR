package mathexp

import (
	"math"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/grafana/grafana/pkg/infra/tracing"
	"github.com/stretchr/testify/require"
)

// mathFuncNaNOpts compares float64 values with NaN equal to NaN, as the other
// NaN tests in this package do, and the same frame options.
func mathFuncNaNOpts() []cmp.Option {
	opt := cmp.Comparer(func(x, y float64) bool {
		return (math.IsNaN(x) && math.IsNaN(y)) || x == y
	})
	return append([]cmp.Option{opt}, data.FrameTestCompareOptions()...)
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
			name:      "clamp on number above range",
			expr:      "clamp($A, 0, 100)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(150.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(100.0))),
		},
		{
			name:      "clamp on number below range",
			expr:      "clamp($A, 0, 100)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(-5.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(0.0))),
		},
		{
			name:      "clamp on number inside range keeps value",
			expr:      "clamp($A, 0, 100)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(42.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(42.0))),
		},
		{
			name:      "clamp keeps number labels",
			expr:      "clamp($A, 0, 100)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", data.Labels{"host": "a"}, new(150.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", data.Labels{"host": "a"}, new(100.0))),
		},
		{
			name:      "clamp on scalar",
			expr:      "clamp(150, 0, 100)",
			vars:      Vars{},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(NewScalar("", new(100.0))),
		},
		{
			name: "clamp on series clamps each point and keeps labels",
			expr: "clamp($A, 0, 100)",
			vars: Vars{
				"A": resultValuesNoErr(
					makeSeries("", data.Labels{"host": "a"}, tp{
						time.Unix(5, 0), new(-2.0),
					}, tp{
						time.Unix(10, 0), new(50.0),
					}, tp{
						time.Unix(15, 0), new(150.0),
					}),
				),
			},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results: resultValuesNoErr(
				makeSeries("", data.Labels{"host": "a"}, tp{
					time.Unix(5, 0), new(0.0),
				}, tp{
					time.Unix(10, 0), new(50.0),
				}, tp{
					time.Unix(15, 0), new(100.0),
				}),
			),
		},
		{
			name:      "clamp with lo equal to hi",
			expr:      "clamp($A, 7, 7)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(3.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(7.0))),
		},
		{
			name:      "clamp nested inside abs and round",
			expr:      "clamp(abs($A), 0, round(2.5))",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(-9.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(3.0))),
		},
		{
			name:      "clamp lo greater than hi is an execution error naming lo and hi",
			expr:      "clamp(5, 10, 1)",
			vars:      Vars{},
			newErrIs:  require.NoError,
			execErrIs: require.Error,
		},
		{
			name:     "clamp with too few arguments fails at build",
			expr:     "clamp($A, 1)",
			vars:     Vars{},
			newErrIs: require.Error,
		},
		{
			name:     "pow with too few arguments fails at build",
			expr:     "pow($A)",
			vars:     Vars{},
			newErrIs: require.Error,
		},
		{
			name:     "clamp with series bound fails at build",
			expr:     "clamp($A, $B, 1)",
			vars:     Vars{},
			newErrIs: require.Error,
		},
		{
			name:     "clamp with missing first argument fails at build",
			expr:     "clamp(,1)",
			vars:     Vars{},
			newErrIs: require.Error,
		},
		{
			name:     "clamp with empty middle argument fails at build",
			expr:     "clamp(1,,2)",
			vars:     Vars{},
			newErrIs: require.Error,
		},
		{
			name:     "clamp with trailing comma fails at build",
			expr:     "clamp(1,)",
			vars:     Vars{},
			newErrIs: require.Error,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := New(tt.expr)
			tt.newErrIs(t, err)
			if e != nil {
				res, err := e.Execute("", tt.vars, tracing.InitializeTracerForTest())
				if tt.execErrIs != nil {
					tt.execErrIs(t, err)
				}
				if tt.results.Values != nil {
					if diff := cmp.Diff(tt.results, res, mathFuncNaNOpts()...); diff != "" {
						t.Errorf("result mismatch (-want +got):\n%s", diff)
					}
				}
			}
		})
	}
}

func TestClampErrorNamesBounds(t *testing.T) {
	e, err := New("clamp(5, 10, 1)")
	require.NoError(t, err)
	_, err = e.Execute("", Vars{}, tracing.InitializeTracerForTest())
	require.Error(t, err)
	require.Contains(t, err.Error(), "lo (10)")
	require.Contains(t, err.Error(), "hi (1)")
}

func TestNewMathFuncsArgumentErrors(t *testing.T) {
	tests := []struct {
		expr    string
		wantMsg string
	}{
		{expr: "clamp($A, 1)", wantMsg: "not enough arguments for clamp"},
		{expr: "pow($A)", wantMsg: "not enough arguments for pow"},
		{expr: "clamp($A, $B, 1)", wantMsg: "expected scalar"},
		{expr: "clamp(,1)", wantMsg: "missing argument 1 for clamp"},
		{expr: "clamp(1,,2)", wantMsg: "missing argument 2 for clamp"},
		{expr: "clamp(1,)", wantMsg: "missing argument 2 for clamp"},
		{expr: "sqrt()", wantMsg: "not enough arguments for sqrt"},
	}
	for _, tt := range tests {
		t.Run(tt.expr, func(t *testing.T) {
			_, err := New(tt.expr)
			require.Error(t, err)
			require.Contains(t, err.Error(), tt.wantMsg)
		})
	}
}

// TestMathFuncsSpecialValues checks NaN, +Inf, -Inf and null inputs for every new
// function. A null input gives NaN (the perFloat convention), so each row lists
// the expected output for each special value.
func TestMathFuncsSpecialValues(t *testing.T) {
	posInf := math.Inf(1)
	negInf := math.Inf(-1)
	type row struct {
		name string
		expr string
		in   *float64
		want *float64
	}
	nan := math.NaN()
	rows := []row{
		{"sqrt NaN", "sqrt($A)", NaN, &nan},
		{"sqrt +Inf", "sqrt($A)", &posInf, &posInf},
		{"sqrt -Inf", "sqrt($A)", &negInf, &nan},
		{"sqrt null", "sqrt($A)", nil, &nan},
		{"exp NaN", "exp($A)", NaN, &nan},
		{"exp +Inf", "exp($A)", &posInf, &posInf},
		{"exp -Inf", "exp($A)", &negInf, new(0.0)},
		{"exp null", "exp($A)", nil, &nan},
		{"sign NaN", "sign($A)", NaN, &nan},
		{"sign +Inf", "sign($A)", &posInf, new(1.0)},
		{"sign -Inf", "sign($A)", &negInf, new(-1.0)},
		{"sign null", "sign($A)", nil, &nan},
		{"pow NaN", "pow($A, 2)", NaN, &nan},
		{"pow +Inf", "pow($A, 2)", &posInf, &posInf},
		{"pow -Inf", "pow($A, 2)", &negInf, &posInf},
		{"pow null", "pow($A, 2)", nil, &nan},
		{"clamp NaN", "clamp($A, 0, 100)", NaN, &nan},
		{"clamp +Inf", "clamp($A, 0, 100)", &posInf, new(100.0)},
		{"clamp -Inf", "clamp($A, 0, 100)", &negInf, new(0.0)},
		{"clamp null", "clamp($A, 0, 100)", nil, &nan},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			e, err := New(r.expr)
			require.NoError(t, err)
			res, err := e.Execute("", Vars{"A": resultValuesNoErr(makeNumber("", nil, r.in))}, tracing.InitializeTracerForTest())
			require.NoError(t, err)
			want := resultValuesNoErr(makeNumber("", nil, r.want))
			if diff := cmp.Diff(want, res, mathFuncNaNOpts()...); diff != "" {
				t.Errorf("result mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestPowSqrtExpSignFunc(t *testing.T) {
	var tests = []struct {
		name      string
		expr      string
		vars      Vars
		newErrIs  require.ErrorAssertionFunc
		execErrIs require.ErrorAssertionFunc
		results   Results
	}{
		{
			name:      "pow on number",
			expr:      "pow($A, 2)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(3.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(9.0))),
		},
		{
			name:      "pow on scalar",
			expr:      "pow(2, 3)",
			vars:      Vars{},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(NewScalar("", new(8.0))),
		},
		{
			name: "pow on series applies to each point and keeps labels",
			expr: "pow($A, 2)",
			vars: Vars{
				"A": resultValuesNoErr(
					makeSeries("", data.Labels{"host": "a"}, tp{time.Unix(5, 0), new(2.0)}, tp{time.Unix(10, 0), new(3.0)}),
				),
			},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results: resultValuesNoErr(
				makeSeries("", data.Labels{"host": "a"}, tp{time.Unix(5, 0), new(4.0)}, tp{time.Unix(10, 0), new(9.0)}),
			),
		},
		{
			name:      "sqrt of positive number",
			expr:      "sqrt($A)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(16.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(4.0))),
		},
		{
			name:      "sqrt of negative number is NaN",
			expr:      "sqrt(-1)",
			vars:      Vars{},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(NewScalar("", NaN)),
		},
		{
			name:      "exp on scalar",
			expr:      "exp(0)",
			vars:      Vars{},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(NewScalar("", new(1.0))),
		},
		{
			name: "exp on series",
			expr: "exp($A)",
			vars: Vars{
				"A": resultValuesNoErr(makeSeries("", nil, tp{time.Unix(5, 0), new(0.0)})),
			},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results: resultValuesNoErr(
				makeSeries("", nil, tp{time.Unix(5, 0), new(1.0)}),
			),
		},
		{
			name:      "sign of negative is -1",
			expr:      "sign($A)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(-3.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(-1.0))),
		},
		{
			name:      "sign of zero is 0",
			expr:      "sign($A)",
			vars:      Vars{"A": resultValuesNoErr(makeNumber("", nil, new(0.0)))},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(makeNumber("", nil, new(0.0))),
		},
		{
			name:      "sign of positive is 1",
			expr:      "sign(7)",
			vars:      Vars{},
			newErrIs:  require.NoError,
			execErrIs: require.NoError,
			results:   resultValuesNoErr(NewScalar("", new(1.0))),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := New(tt.expr)
			tt.newErrIs(t, err)
			if e != nil {
				res, err := e.Execute("", tt.vars, tracing.InitializeTracerForTest())
				tt.execErrIs(t, err)
				if diff := cmp.Diff(tt.results, res, mathFuncNaNOpts()...); diff != "" {
					t.Errorf("result mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}
