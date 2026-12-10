// Package jobrules contains dependency-free lifecycle rules shared by Ent
// services and statusflow. This avoids the legacy delivery -> services cycle.
package jobrules

import "errors"

type CategoryKey string

const (
	JobNew        CategoryKey = "job:new"
	JobAssigned   CategoryKey = "job:assigned"
	JobAccepted   CategoryKey = "job:accepted"
	JobTravelTime CategoryKey = "job:travel_time"
	JobOnSite     CategoryKey = "job:on_site"
	JobInProgress CategoryKey = "job:in_progress"
	JobCompleted  CategoryKey = "job:completed"
	JobCanceled   CategoryKey = "job:canceled"
	JobRejected   CategoryKey = "job:rejected"
	JobPending    CategoryKey = "job:pending"
)

var (
	ErrInvalidTransition  = errors.New("status transition is not valid from the current category")
	ErrAssignmentRequired = errors.New("job requires an active technician assignment in the same company")
)

func valid(key CategoryKey) bool {
	for _, candidate := range append(PrimaryJobCategories(), JobPending) {
		if candidate == key {
			return true
		}
	}
	return false
}

func IsClosed(key CategoryKey) bool {
	return key == JobCompleted || key == JobCanceled || key == JobRejected
}

// PrimaryJobCategories is the operator-facing lifecycle. JobPending remains a
// legacy category for historical/custom statuses and is deliberately omitted.
func PrimaryJobCategories() []CategoryKey {
	return []CategoryKey{JobNew, JobAssigned, JobAccepted, JobTravelTime, JobOnSite, JobInProgress, JobCompleted, JobCanceled, JobRejected}
}

// CanTransitionJob is pure: assignment and tenant authorization are checked by
// TransitionJob, not here. Existing roles are retained: admin = manager,
// dispatcher = operator, tech/technician = master.
// Admin intentionally has a recovery/reopen exception for any valid job category
// (including legacy Pending); ordinary operator/master changes are sequential.
// Recovery still requires a verified active actor. Entering Assigned always
// requires an active same-company technician; legacy administrative recovery
// into other categories may retain historical unassigned records.
func CanTransitionJob(role string, from, to CategoryKey) bool {
	if !valid(from) || !valid(to) {
		return false
	}
	switch role {
	case "admin":
		return true
	case "dispatcher", "tech", "technician":
	default:
		return false
	}
	if from == to {
		// Operator may edit custom labels within a category. Masters only move
		// forward, rather than choosing arbitrary same-category custom labels.
		return role == "dispatcher"
	}
	if to == JobCanceled {
		return role == "dispatcher" && !IsClosed(from)
	}
	if to == JobRejected {
		return from == JobAssigned || from == JobAccepted
	}
	switch from {
	case JobNew:
		return role == "dispatcher" && to == JobAssigned
	case JobAssigned:
		return to == JobAccepted
	case JobAccepted:
		return to == JobTravelTime
	case JobTravelTime:
		return to == JobOnSite
	case JobOnSite:
		return to == JobInProgress
	case JobInProgress:
		return to == JobCompleted
	case JobPending:
		// A legacy custom status may resume work without rewriting old records.
		// Only an operator (or admin recovery) chooses that resumption.
		return role == "dispatcher" && to == JobInProgress
	}
	return false
}

// JobCategoryRequiresAssignment covers ordinary progression and rejection.
// The transaction layer separately grants administrative legacy recovery.
func JobCategoryRequiresAssignment(key CategoryKey) bool {
	switch key {
	case JobAssigned, JobAccepted, JobTravelTime, JobOnSite, JobInProgress, JobCompleted, JobRejected:
		return true
	}
	return false
}

// CanCreateJob prevents arbitrary terminal/advanced initial states. Assignment
// creation uses New -> Assigned; it never overwrites an existing job's progress.
func CanCreateJob(key CategoryKey, assigned bool) bool {
	return key == JobNew || (key == JobAssigned && assigned)
}
