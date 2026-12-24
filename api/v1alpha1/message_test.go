package v1alpha1

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Every kind bounds what a condition write stores.
func TestSetConditionsBoundsEveryMessage(t *testing.T) {
	long := strings.Repeat(strings.Repeat("é", 50)+"\n", 1000)
	for _, obj := range []interface {
		SetConditions([]metav1.Condition)
		GetConditions() []metav1.Condition
	}{&ModuleInstance{}, &ModulePackage{}, &Platform{}, &TransformerRegistration{}} {
		obj.SetConditions([]metav1.Condition{{Type: "Ready", Message: long}})
		got := obj.GetConditions()[0].Message
		assert.LessOrEqual(t, len(got), MaxConditionMessage, "%T", obj)
		lines := strings.Split(got, "\n")
		var more int
		_, err := fmt.Sscanf(lines[len(lines)-1], "and %d more lines", &more)
		require.NoError(t, err, "%T: %q", obj, lines[len(lines)-1])
		assert.Equal(t, 1001, len(lines)-1+more, "every line is kept or counted")
		assert.True(t, strings.HasPrefix(long, strings.Join(lines[:len(lines)-1], "\n")+"\n"), "whole lines")
	}
	one := BoundMessage(strings.Repeat("é", MaxConditionMessage))
	assert.LessOrEqual(t, len(one), MaxConditionMessage)
	assert.True(t, strings.HasSuffix(one, "é ..."))
}
