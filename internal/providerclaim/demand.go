package providerclaim

import (
	"slices"
	"strings"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// skippedContractsAnnotation is written by the opm CLI on an instance it
// applied without a provider: "<component>=<contract>" pairs, comma separated.
const skippedContractsAnnotation = "module-instance.opmodel.dev/skipped-contracts"

// Demand is the contracts of mi that a provider serves: status.requiredContracts
// without those the CLI skipped when it applied the instance, for which the
// instance holds no object a provider could serve. The annotation counts only
// on a CLI-managed instance: the controller skips nothing, and after a
// hand-over the annotation describes a render that is gone.
func Demand(mi *releasesv1alpha1.ModuleInstance) []string {
	skipped := mi.Annotations[skippedContractsAnnotation]
	if skipped == "" || mi.Spec.Owner != releasesv1alpha1.OwnerCLI {
		return mi.Status.RequiredContracts
	}
	var contracts []string
	for pair := range strings.SplitSeq(skipped, ",") {
		if _, contract, ok := strings.Cut(pair, "="); ok {
			contracts = append(contracts, contract)
		}
	}
	return slices.DeleteFunc(slices.Clone(mi.Status.RequiredContracts), func(contract string) bool {
		return slices.Contains(contracts, contract)
	})
}
