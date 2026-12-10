package statusflow

import "github.com/freefsm-project/freefsm/internal/statusflow/jobrules"

// PrimaryJobCategories omits JobPending, which is retained only for legacy data.
func PrimaryJobCategories() []CategoryKey {
	var keys []CategoryKey
	for _, key := range jobrules.PrimaryJobCategories() {
		keys = append(keys, CategoryKey(key))
	}
	return keys
}

// CanTransitionJob is the pure role/category check used by UI and persistence.
// Admin/manager deliberately retains recovery/reopen permission for valid job
// categories. Operator/master progress is sequential. Database services separately
// verify active actor, tenant and active technician assignment before mutation.
func CanTransitionJob(role string, from, to CategoryKey) bool {
	return jobrules.CanTransitionJob(role, jobrules.CategoryKey(from), jobrules.CategoryKey(to))
}

func JobCategoryRequiresAssignment(key CategoryKey) bool {
	return jobrules.JobCategoryRequiresAssignment(jobrules.CategoryKey(key))
}

func CanCreateJob(key CategoryKey, assigned bool) bool {
	return jobrules.CanCreateJob(jobrules.CategoryKey(key), assigned)
}
