/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package status

import (
	"fmt"
	"strings"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// The notes of a provider upgrade that was held back before anything was
// applied, and of a provider deletion. Each is the message of the Ready condition and of its event.

// upgradeMaxNames is the most instances such a note names.
const upgradeMaxNames = 10

// ProviderUpgradeRefusedNote says why the claim of the new render would be
// refused and which instances would lose their provider with it.
func ProviderUpgradeRefusedNote(claim, reason, message string, instances []string) string {
	return fmt.Sprintf("Provider upgrade refused, nothing of this render was applied: "+
		"claim %s would be refused (%s), and %d module instance(s) would lose their provider (%s). "+
		"It is checked again automatically. The check: %s",
		claim, reason, len(instances), upgradeNames(instances), message)
}

// ProviderShrinkNote says which demanded contracts the claim of the new render
// drops.
func ProviderShrinkNote(claim string, dropped, instances []string) string {
	return fmt.Sprintf("Upgrade blocked, nothing of this render was applied: "+
		"claim %s would stop providing %s, which %d module instance(s) still demand (%s); "+
		"move them off the contract or keep it in the provider's catalog. It is checked again automatically.",
		claim, strings.Join(dropped, ", "), len(instances), upgradeNames(instances))
}

// ProviderUpgradePendingNote says why the claim of the new render cannot be
// judged now.
func ProviderUpgradePendingNote(claim string, cause error) string {
	return fmt.Sprintf("Provider upgrade waits, nothing of this render was applied: "+
		"claim %s cannot be checked now. It is checked again automatically. The cause: %v", claim, cause)
}

// ProviderDeleteHeldNote says why the deletion of a provider instance removes
// nothing, and how to go on.
func ProviderDeleteHeldNote(users []string) string {
	return fmt.Sprintf("Deletion waits, nothing more is removed: %d module instance(s) still use this provider (%s). "+
		"Remove them, or delete the provider anyway with the annotation %s: \"true\" on this instance.",
		len(users), upgradeNames(users), releasesv1alpha1.AnnotationForceProviderDelete)
}

// ProviderForceDeletedNote names the instances that lose their provider with a
// forced delete.
func ProviderForceDeletedNote(claim string, users []string) string {
	return fmt.Sprintf("Provider deleted on request: claim %s was released, and %d module instance(s) "+
		"lose their provider (%s).", claim, len(users), upgradeNames(users))
}

// ProviderNamespaceDeletedNote names the instances that lose their provider
// because its namespace is deleted.
func ProviderNamespaceDeletedNote(claim, namespace string, users []string) string {
	return fmt.Sprintf("Claim %s was removed with namespace %s, and %d module instance(s) "+
		"lose their provider (%s).", claim, namespace, len(users), upgradeNames(users))
}

// ProviderLostNote names the instances that lose their provider because its
// instance is deleted on request.
func ProviderLostNote(users []string) string {
	return fmt.Sprintf("Provider deleted on request: %d module instance(s) lose their provider (%s).",
		len(users), upgradeNames(users))
}

func upgradeNames(instances []string) string {
	if len(instances) <= upgradeMaxNames {
		return strings.Join(instances, ", ")
	}
	return fmt.Sprintf("%s and %d more",
		strings.Join(instances[:upgradeMaxNames], ", "), len(instances)-upgradeMaxNames)
}
