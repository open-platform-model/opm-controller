package v1alpha1

import (
	"fmt"
	"strings"
	"unicode/utf8"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// MaxConditionMessage is the most bytes a condition message of this
// controller holds. It is half of what the schema admits, so no message comes
// near the limit that would refuse the whole status write.
const MaxConditionMessage = 16384

// BoundMessage returns message in at most MaxConditionMessage bytes. A longer
// one keeps its whole lines from the first and ends with a count of the lines
// left out; a first line that is too long by itself is cut.
func BoundMessage(message string) string {
	if len(message) <= MaxConditionMessage {
		return message
	}
	lines := strings.Split(message, "\n")
	tail := func(n int) string { return fmt.Sprintf("\nand %d more lines", n) }
	room := MaxConditionMessage - len(tail(len(lines)))
	used, kept := 0, 0
	for _, line := range lines {
		cost := len(line)
		if kept > 0 {
			cost++
		}
		if used+cost > room {
			break
		}
		used += cost
		kept++
	}
	if kept > 0 {
		return strings.Join(lines[:kept], "\n") + tail(len(lines)-kept)
	}
	cut := MaxConditionMessage - len(" ...")
	for cut > 0 && !utf8.RuneStart(message[cut]) {
		cut--
	}
	return message[:cut] + " ..."
}

// boundConditions applies BoundMessage to every condition. Every write of a
// condition goes through SetConditions.
func boundConditions(conditions []metav1.Condition) []metav1.Condition {
	for i := range conditions {
		conditions[i].Message = BoundMessage(conditions[i].Message)
	}
	return conditions
}
