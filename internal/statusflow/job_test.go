package statusflow

import "testing"

func TestCanTransitionJobMatrix(t *testing.T) {
	keys := append(PrimaryJobCategories(), JobPending, CategoryKey("job:unknown"), ProjectNew, CategoryKey(""))
	steps := map[CategoryKey]CategoryKey{JobAssigned: JobAccepted, JobAccepted: JobTravelTime, JobTravelTime: JobOnSite, JobOnSite: JobInProgress, JobInProgress: JobCompleted}
	for _, role := range []string{"admin", "dispatcher", "tech", "technician", "viewer", "manager", ""} {
		for _, from := range keys {
			for _, to := range keys {
				want := false
				if categoryBelongs(from, Job) && categoryBelongs(to, Job) {
					switch role {
					case "admin":
						want = true // Deliberate existing admin recovery/reopen exception.
					case "dispatcher":
						want = from == to || (from == JobNew && to == JobAssigned) || steps[from] == to ||
							(to == JobRejected && (from == JobAssigned || from == JobAccepted)) ||
							(to == JobCanceled && !IsClosed(from)) || (from == JobPending && to == JobInProgress)
					case "tech", "technician":
						want = steps[from] == to || (to == JobRejected && (from == JobAssigned || from == JobAccepted))
					}
				}
				if got := CanTransitionJob(role, from, to); got != want {
					t.Errorf("CanTransitionJob(%q, %q, %q)=%t want %t", role, from, to, got, want)
				}
			}
		}
	}
}

func TestJobCreationAndPrimaryCategories(t *testing.T) {
	for _, key := range append(PrimaryJobCategories(), JobPending) {
		for _, assigned := range []bool{false, true} {
			want := key == JobNew || key == JobAssigned && assigned
			if CanCreateJob(key, assigned) != want {
				t.Errorf("creation %s assigned=%t", key, assigned)
			}
		}
	}
	for _, key := range PrimaryJobCategories() {
		if key == JobPending {
			t.Fatal("legacy pending must not be offered as a primary stage-1 state")
		}
	}
	if !IsClosed(JobRejected) || CountsAsCompletion(JobRejected) {
		t.Fatal("rejection is closed, but is not successful completion")
	}
}
