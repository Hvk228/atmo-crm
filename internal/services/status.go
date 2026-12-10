package services

import (
	"context"
	"fmt"
	"sort"

	"github.com/freefsm-project/freefsm/internal/ent"
	"github.com/freefsm-project/freefsm/internal/ent/status"
	"github.com/freefsm-project/freefsm/internal/ent/statusworkflow"
	statusflow "github.com/freefsm-project/freefsm/internal/statusflow/jobrules"
)

type StatusService struct {
	client *ent.Client
}

func NewStatusService(client *ent.Client) *StatusService {
	return &StatusService{client: client}
}

func (s *StatusService) ByObjectType(ctx context.Context, objectType string) ([]*ent.Status, error) {
	statuses, err := s.client.Status.Query().
		Where(status.HasWorkflowWith(statusworkflow.ObjectTypeEQ(objectType))).
		Order(ent.Asc(status.FieldSortOrder)).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("list statuses: %w", err)
	}
	if objectType == "job" {
		orderJobStatuses(statuses)
	}
	return statuses, nil
}

func (s *StatusService) WorkflowByObjectType(ctx context.Context, objectType string) (*ent.StatusWorkflow, error) {
	wf, err := s.client.StatusWorkflow.Query().
		Where(statusworkflow.ObjectTypeEQ(objectType)).
		Only(ctx)
	if err != nil {
		return nil, fmt.Errorf("get %s status workflow: %w", objectType, err)
	}
	return wf, nil
}

func (s *StatusService) BelongsToObjectType(ctx context.Context, statusID int64, objectType string) (bool, error) {
	if statusID <= 0 {
		return true, nil
	}
	exists, err := s.client.Status.Query().
		Where(status.IDEQ(statusID), status.HasWorkflowWith(statusworkflow.ObjectTypeEQ(objectType))).
		Exist(ctx)
	if err != nil {
		return false, fmt.Errorf("validate status object type: %w", err)
	}
	return exists, nil
}

// All legacy/custom rows remain available for filters and existing records. The
// primary UI may omit JobPending using statusflow.PrimaryJobCategories instead.
func orderJobStatuses(statuses []*ent.Status) {
	ranks := make(map[string]int)
	for i, key := range append(statusflow.PrimaryJobCategories(), statusflow.JobPending) {
		ranks[string(key)] = i
	}
	rank := func(key string) int {
		if n, ok := ranks[key]; ok {
			return n
		}
		return len(ranks)
	}
	sort.SliceStable(statuses, func(i, j int) bool {
		a, b := statuses[i], statuses[j]
		if rank(a.CategoryKey) != rank(b.CategoryKey) {
			return rank(a.CategoryKey) < rank(b.CategoryKey)
		}
		if a.CategoryOrder != b.CategoryOrder {
			return a.CategoryOrder < b.CategoryOrder
		}
		return a.SortOrder < b.SortOrder
	})
}
