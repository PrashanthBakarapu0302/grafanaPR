package validation

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/grafana/grafana/pkg/services/featuremgmt"
	apimodels "github.com/grafana/grafana/pkg/services/ngalert/api/tooling/definitions"
	"github.com/grafana/grafana/pkg/setting"
)

func limitsTestRule(labels, annotations map[string]string) *apimodels.PostableExtendedRuleNode {
	return &apimodels.PostableExtendedRuleNode{
		ApiRuleNode: &apimodels.ApiRuleNode{
			Labels:      labels,
			Annotations: annotations,
		},
		GrafanaManagedAlert: &apimodels.PostableGrafanaRule{
			Title:     "rule",
			Condition: "A",
			Data: []apimodels.AlertQuery{{
				RefID:         "A",
				DatasourceUID: "ds",
				Model:         []byte(`{"refId":"A"}`),
			}},
		},
	}
}

func makeLimitsTestLabels(n int) map[string]string {
	m := make(map[string]string, n)
	for i := 0; i < n; i++ {
		m[fmt.Sprintf("label%d", i)] = "v"
	}
	return m
}

func TestValidateRuleNodeLimits(t *testing.T) {
	interval := 60 * time.Second
	base := RuleLimits{DefaultRuleEvaluationInterval: interval, BaseInterval: 10 * time.Second}

	t.Run("defaults are unlimited", func(t *testing.T) {
		r := limitsTestRule(makeLimitsTestLabels(50), map[string]string{"summary": strings.Repeat("x", 5000)})
		_, err := ValidateRuleNode(r, "group", interval, 1, "ns", base)
		require.NoError(t, err)
	})

	t.Run("labels at the limit pass and over the limit fail", func(t *testing.T) {
		limits := base
		limits.MaxLabelsPerRule = 10

		_, err := ValidateRuleNode(limitsTestRule(makeLimitsTestLabels(10), nil), "group", interval, 1, "ns", limits)
		require.NoError(t, err)

		_, err = ValidateRuleNode(limitsTestRule(makeLimitsTestLabels(12), nil), "group", interval, 1, "ns", limits)
		require.Error(t, err)
		require.ErrorContains(t, err, "too many labels: 12 (max 10)")
	})

	t.Run("annotations at the limit pass and over the limit fail", func(t *testing.T) {
		limits := base
		limits.MaxAnnotationsPerRule = 2

		_, err := ValidateRuleNode(limitsTestRule(nil, map[string]string{"a": "1", "b": "2"}), "group", interval, 1, "ns", limits)
		require.NoError(t, err)

		_, err = ValidateRuleNode(limitsTestRule(nil, map[string]string{"a": "1", "b": "2", "c": "3"}), "group", interval, 1, "ns", limits)
		require.Error(t, err)
		require.ErrorContains(t, err, "too many annotations: 3 (max 2)")
	})

	t.Run("annotation value over the length limit names the key and not the value", func(t *testing.T) {
		limits := base
		limits.MaxAnnotationValueLength = 5
		secret := "SECRETVALUE"

		_, err := ValidateRuleNode(limitsTestRule(nil, map[string]string{"summary": "abcde"}), "group", interval, 1, "ns", limits)
		require.NoError(t, err)

		_, err = ValidateRuleNode(limitsTestRule(nil, map[string]string{"summary": secret}), "group", interval, 1, "ns", limits)
		require.Error(t, err)
		require.ErrorContains(t, err, `annotation "summary"`)
		require.NotContains(t, err.Error(), secret)
	})

	t.Run("annotation length counts characters not bytes", func(t *testing.T) {
		limits := base
		limits.MaxAnnotationValueLength = 3

		_, err := ValidateRuleNode(limitsTestRule(nil, map[string]string{"k": "äöü"}), "group", interval, 1, "ns", limits)
		require.NoError(t, err)
	})

	t.Run("limits apply to recording rules", func(t *testing.T) {
		limits := base
		limits.MaxLabelsPerRule = 1

		r := limitsTestRule(makeLimitsTestLabels(2), nil)
		r.GrafanaManagedAlert.Record = &apimodels.Record{Metric: "my_metric", From: "A"}
		_, err := ValidateRuleNode(r, "group", interval, 1, "ns", limits)
		require.Error(t, err)
		require.ErrorContains(t, err, "too many labels")
	})

	t.Run("limits apply to patch requests by UID", func(t *testing.T) {
		limits := base
		limits.MaxAnnotationsPerRule = 1

		r := limitsTestRule(nil, map[string]string{"a": "1", "b": "2"})
		r.GrafanaManagedAlert.UID = "existing-uid"
		r.GrafanaManagedAlert.Title = ""
		r.GrafanaManagedAlert.Condition = ""
		r.GrafanaManagedAlert.Data = nil
		_, err := ValidateRuleNode(r, "group", interval, 1, "ns", limits)
		require.Error(t, err)
		require.ErrorContains(t, err, "too many annotations: 2 (max 1)")
	})
}

func TestRuleLimitsFromConfig(t *testing.T) {
	cfg := &setting.UnifiedAlertingSettings{
		BaseInterval:                  10 * time.Second,
		DefaultRuleEvaluationInterval: time.Minute,
		MaxLabelsPerRule:              10,
		MaxAnnotationsPerRule:         5,
		MaxAnnotationValueLength:      100,
		RulesPerRuleGroupLimit:        50,
		EnforceRulesPerRuleGroupLimit: true,
	}
	limits := RuleLimitsFromConfig(cfg, featuremgmt.WithFeatures())
	require.Equal(t, int64(10), limits.MaxLabelsPerRule)
	require.Equal(t, int64(5), limits.MaxAnnotationsPerRule)
	require.Equal(t, int64(100), limits.MaxAnnotationValueLength)
	require.Equal(t, int64(50), limits.RulesPerRuleGroupLimit)
	require.True(t, limits.EnforceRulesPerRuleGroupLimit)
}
