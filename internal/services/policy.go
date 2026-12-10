package services

import (
	"context"

	"github.com/freefsm-project/freefsm/internal/ent"
	"github.com/freefsm-project/freefsm/internal/ent/job"
	"github.com/freefsm-project/freefsm/internal/ent/jobassignment"
	"github.com/freefsm-project/freefsm/internal/objectref"
)

type PolicyAction string

const (
	PolicyRead       PolicyAction = "read"
	PolicyCreate     PolicyAction = "create"
	PolicyUpdate     PolicyAction = "update"
	PolicyDelete     PolicyAction = "delete"
	PolicyAttachFile PolicyAction = "attach_file"
)

type policyUsers interface {
	Get(context.Context, int64) (*ent.User, error)
}

type PolicyService struct {
	client  *ent.Client
	objects objectref.Directory
	users   policyUsers
}

func NewPolicyService(client *ent.Client, objects objectref.Directory) *PolicyService {
	s := &PolicyService{client: client, objects: objects}
	if client != nil {
		s.users = client.User
	}
	return s
}

func (s *PolicyService) CanAccessObject(ctx context.Context, userID int64, role string, ref objectref.Ref, action PolicyAction) bool {
	if s == nil || userID <= 0 || !ref.Valid() || s.objects == nil || !policyRoleAllows(role, ref.Type, action) {
		return false
	}
	if action == PolicyAttachFile && !s.objects.Supports(ref.Type, objectref.CapFiles) {
		return false
	}
	actor, ok := s.activeActor(ctx, userID, role)
	if !ok || !s.targetExists(ctx, ref, action) || !s.targetOwnedBy(ctx, ref, *actor.CompanyID) {
		return false
	}
	if role == "admin" || role == "dispatcher" {
		return true
	}
	// Assigned Job Context is rendered within the Job card. Assignment must not
	// expose standalone customer/project/asset pages or commercial documents.
	return ref.Type == objectref.TypeJob && s.IsUserAssignedToJob(ctx, ref.ID, userID)
}

func policyRoleAllows(role string, typ objectref.Type, action PolicyAction) bool {
	if !validPolicyAction(action) || !objectref.Known(typ) {
		return false
	}
	switch role {
	case "admin":
		return true
	case "dispatcher":
		return (typ == objectref.TypeCustomer || typ == objectref.TypeJob) && (action == PolicyRead || action == PolicyCreate || action == PolicyUpdate)
	case "tech", "technician":
		return typ == objectref.TypeJob && action == PolicyRead
	default:
		return false
	}
}

func isTechnicianRole(role string) bool {
	return role == "tech" || role == "technician"
}

func validPolicyAction(action PolicyAction) bool {
	switch action {
	case PolicyRead, PolicyCreate, PolicyUpdate, PolicyDelete, PolicyAttachFile:
		return true
	default:
		return false
	}
}

func (s *PolicyService) activeActor(ctx context.Context, userID int64, role string) (*ent.User, bool) {
	if s == nil || s.users == nil || userID <= 0 {
		return nil, false
	}
	u, err := s.users.Get(ctx, userID)
	if err != nil || u == nil || u.ID != userID || !u.IsActive || u.CompanyID == nil || *u.CompanyID <= 0 {
		return nil, false
	}
	if role != "" && u.Role != role && !(isTechnicianRole(u.Role) && isTechnicianRole(role)) {
		return nil, false
	}
	return u, true
}

func (s *PolicyService) targetExists(ctx context.Context, ref objectref.Ref, action PolicyAction) bool {
	mode := objectref.ExistsAny
	if action != PolicyRead && s.objects.Supports(ref.Type, objectref.CapArchive) {
		mode = objectref.ExistsActive
	}
	exists, err := s.objects.Exists(ctx, ref, mode)
	return err == nil && exists
}

func (s *PolicyService) targetOwnedBy(ctx context.Context, ref objectref.Ref, companyID int64) bool {
	// Instance controls are deliberately global and are granted only to admin.
	if ref == objectref.Instance() {
		return true
	}
	id, err := s.objects.TargetCompanyID(ctx, ref)
	if err == nil {
		return id > 0 && id == companyID
	}
	// The legacy directory supplies company ownership for core work records,
	// but not these configuration and auxiliary record types.
	if s.client == nil {
		return false
	}
	var owner *int64
	switch ref.Type {
	case objectref.TypeItem:
		v, e := s.client.Item.Get(ctx, ref.ID)
		if e == nil {
			owner = v.CompanyID
		}
	case objectref.TypeTimeEntry:
		v, e := s.client.TimeEntry.Get(ctx, ref.ID)
		if e == nil {
			owner = v.CompanyID
		}
	case objectref.TypeAssetType:
		v, e := s.client.AssetType.Get(ctx, ref.ID)
		if e == nil {
			owner = v.CompanyID
		}
	case objectref.TypeAssetStatus:
		v, e := s.client.AssetStatus.Get(ctx, ref.ID)
		if e == nil {
			owner = v.CompanyID
		}
	case objectref.TypeCompanySettings:
		v, e := s.client.CompanySettings.Get(ctx, ref.ID)
		if e == nil {
			owner = v.CompanyID
		}
	case objectref.TypeCustomField:
		v, e := s.client.CustomFieldDefinition.Get(ctx, ref.ID)
		if e == nil {
			owner = v.CompanyID
		}
	case objectref.TypeJobStatus:
		v, e := s.client.Status.Get(ctx, ref.ID)
		if e == nil {
			owner = v.CompanyID
		}
	case objectref.TypeTag:
		v, e := s.client.Tag.Get(ctx, ref.ID)
		if e == nil {
			owner = &v.CompanyID
		}
	case objectref.TypeUser:
		v, e := s.client.User.Get(ctx, ref.ID)
		if e == nil {
			owner = v.CompanyID
		}
	}
	return owner != nil && *owner > 0 && *owner == companyID
}

func (s *PolicyService) IsUserAssignedToJob(ctx context.Context, jobID, userID int64) bool {
	actor, ok := s.activeActor(ctx, userID, "")
	if !ok || s.client == nil || jobID <= 0 {
		return false
	}
	exists, err := s.client.JobAssignment.Query().Where(
		jobassignment.JobIDEQ(jobID), jobassignment.UserIDEQ(userID),
	).Exist(ctx)
	if err != nil || !exists {
		return false
	}
	active, err := s.client.Job.Query().Where(job.IDEQ(jobID), job.CompanyIDEQ(*actor.CompanyID), job.DeletedAtIsNil()).Exist(ctx)
	return err == nil && active
}

// CanChangeJobStatus grants status-only authority without granting general Job
// editing. The statusflow service remains responsible for transition validity.
// Both actor and target are revalidated here; handlers should also load the Job
// with GetByIDForCompany before displaying or changing it.
func (s *PolicyService) CanChangeJobStatus(ctx context.Context, userID int64, role string, jobID int64) bool {
	ref := objectref.New(objectref.TypeJob, jobID)
	if s == nil || s.objects == nil || !ref.Valid() || (role != "admin" && role != "dispatcher" && !isTechnicianRole(role)) {
		return false
	}
	actor, ok := s.activeActor(ctx, userID, role)
	if !ok || !s.targetExists(ctx, ref, PolicyUpdate) || !s.targetOwnedBy(ctx, ref, *actor.CompanyID) {
		return false
	}
	return role == "admin" || role == "dispatcher" || s.IsUserAssignedToJob(ctx, jobID, userID)
}

// CanCreateDocumentForJob preserves the legacy handler seam, but commercial
// documents are manager-only in stage one, even on an assigned Job.
func (s *PolicyService) CanCreateDocumentForJob(ctx context.Context, userID int64, role string, jobID int64) bool {
	return role == "admin" && s.CanAccessObject(ctx, userID, role, objectref.New(objectref.TypeJob, jobID), PolicyUpdate)
}
