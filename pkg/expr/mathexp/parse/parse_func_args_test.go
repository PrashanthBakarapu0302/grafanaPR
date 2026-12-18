package parse

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func testFuncs() map[string]Func {
	return map[string]Func{
		"zero": {
			Return: TypeScalar,
		},
		"one": {
			Args:          []ReturnType{TypeVariantSet},
			VariantReturn: true,
		},
		"two": {
			Args:          []ReturnType{TypeVariantSet, TypeScalar},
			VariantReturn: true,
		},
		"three": {
			Args:          []ReturnType{TypeVariantSet, TypeScalar, TypeScalar},
			VariantReturn: true,
		},
		"abs": {
			Args:          []ReturnType{TypeVariantSet},
			VariantReturn: true,
		},
		"round": {
			Args:          []ReturnType{TypeVariantSet},
			VariantReturn: true,
		},
	}
}

func TestFuncArgumentParsing(t *testing.T) {
	tests := []struct {
		name string
		expr string
		want string // StringAST of the parsed tree
	}{
		{name: "zero args", expr: "zero()", want: "zero()"},
		{name: "zero args with whitespace", expr: "zero(  )", want: "zero()"},
		{name: "single arg", expr: "one($A)", want: "one($A)"},
		{name: "two args", expr: "two($A, 2)", want: "two($A, 2)"},
		{name: "three args", expr: "three($A, 0, 100)", want: "three($A, 0, 100)"},
		{name: "no whitespace around comma", expr: "three($A,0,100)", want: "three($A, 0, 100)"},
		{name: "extra whitespace", expr: "  three(  $A ,\t 0 ,\n 100  )  ", want: "three($A, 0, 100)"},
		{name: "nested call as argument", expr: "three(abs($A), 0, round(2.5))", want: "three(abs($A), 0, round(2.5))"},
		{name: "expression as argument", expr: "two($A * 2, 1 + 1)", want: "two(*($A, 2), +(1, 1))"},
		{name: "parenthesised argument", expr: "two(($A), 3)", want: "two($A, 3)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree, err := Parse(tt.expr, testFuncs())
			require.NoError(t, err)
			require.Equal(t, tt.want, tree.Root.StringAST())
		})
	}
}

func TestFuncArgumentStringWithComma(t *testing.T) {
	funcs := map[string]Func{
		"str": {
			Args:   []ReturnType{TypeVariantSet, TypeString},
			Return: TypeSeriesSet,
		},
	}
	tree, err := Parse(`str($A, "x")`, funcs)
	require.NoError(t, err)
	require.Equal(t, `str($A, "x")`, tree.Root.StringAST())
}

func TestFuncArgumentMalformedCommas(t *testing.T) {
	tests := []struct {
		name    string
		expr    string
		wantErr string
	}{
		{name: "leading comma", expr: "two(,1)", wantErr: "missing argument in call to two"},
		{name: "double comma", expr: "three($A,,2)", wantErr: "missing argument in call to three"},
		{name: "trailing comma", expr: "two($A,)", wantErr: "missing argument in call to two"},
		{name: "comma only", expr: "one(,)", wantErr: "missing argument in call to one"},
		{name: "missing comma", expr: "two($A 2)", wantErr: "unexpected"},
		{name: "comma on zero-arg call", expr: "zero(,)", wantErr: "missing argument in call to zero"},
		{name: "unclosed call", expr: "two($A, 2", wantErr: "unexpected EOF"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(tt.expr, testFuncs())
			require.Error(t, err)
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}
