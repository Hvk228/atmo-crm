package services

import (
	"context"
	"github.com/freefsm-project/freefsm/internal/objectref"
	"testing"
	"time"
)

func TestAtmoWebListsAndPolicyAreTenantScopedIntegration(t *testing.T) {
	client := openPolicyTestClient(t)
	defer client.Close()
	ctx := context.Background()
	const companyID int64 = 501
	tech := client.User.Create().SetCompanyID(companyID).SetEmail("atmo-tech@example.test").SetPasswordHash("x").SetName("Мастер").SetRole("tech").SetIsActive(true).SaveX(ctx)
	localCustomer := client.Customer.Create().SetCompanyID(companyID).SetDisplayName("Local").SaveX(ctx)
	foreignCustomer := client.Customer.Create().SetCompanyID(companyID + 1).SetDisplayName("Foreign").SaveX(ctx)
	start := time.Now()
	local := client.Job.Create().SetCompanyID(companyID).SetCustomerID(localCustomer.ID).SetJobType("Ремонт").SetStartTime(start).SaveX(ctx)
	foreign := client.Job.Create().SetCompanyID(companyID + 1).SetCustomerID(foreignCustomer.ID).SetJobType("Ремонт чужой").SetStartTime(start).SaveX(ctx)
	unassigned := client.Job.Create().SetCompanyID(companyID).SetCustomerID(localCustomer.ID).SetJobType("Ремонт неназначенный").SaveX(ctx)
	for _, id := range []int64{local.ID, foreign.ID} {
		client.JobAssignment.Create().SetJobID(id).SetUserID(tech.ID).SaveX(ctx)
	}
	svc := NewJobService(client)
	jobs, total, err := svc.ListForCompany(ctx, companyID, tech.ID, 0, "Ремонт", 0, 1, 25)
	if err != nil || total != 1 || len(jobs) != 1 || jobs[0].ID != local.ID {
		t.Fatalf("master list=%v total=%d err=%v", jobIDs(jobs), total, err)
	}
	jobs, total, err = svc.ListForCompany(ctx, companyID, 0, foreignCustomer.ID, "", 0, 1, 25)
	if err != nil || total != 0 || len(jobs) != 0 {
		t.Fatalf("foreign customer filter=%v total=%d err=%v", jobIDs(jobs), total, err)
	}
	customers, count, err := NewCustomerService(client).ListForCompany(ctx, companyID, "", "", 1, 25)
	if err != nil || count != 1 || len(customers) != 1 || customers[0].ID != localCustomer.ID {
		t.Fatalf("customer list count=%d err=%v", count, err)
	}
	jobs, err = svc.ListByDateRangeForCompany(ctx, companyID, start.Add(-time.Hour), start.Add(time.Hour))
	if err != nil || len(jobs) != 1 || jobs[0].ID != local.ID {
		t.Fatalf("calendar list=%v err=%v", jobIDs(jobs), err)
	}
	policy := NewPolicyService(client, objectref.NewEntDirectory(client))
	ref := objectref.New(objectref.TypeJob, local.ID)
	if !policy.CanAccessObject(ctx, tech.ID, "tech", ref, PolicyRead) || !policy.CanChangeJobStatus(ctx, tech.ID, "tech", local.ID) {
		t.Fatal("assigned master denied status/read")
	}
	if policy.CanAccessObject(ctx, tech.ID, "tech", ref, PolicyUpdate) || policy.CanChangeJobStatus(ctx, tech.ID, "tech", unassigned.ID) || policy.CanChangeJobStatus(ctx, tech.ID, "tech", foreign.ID) || policy.CanChangeJobStatus(ctx, tech.ID, "admin", local.ID) {
		t.Fatal("master broad/foreign/spoofed permission granted")
	}
	client.User.UpdateOneID(tech.ID).SetIsActive(false).SaveX(ctx)
	if policy.CanAccessObject(ctx, tech.ID, "tech", ref, PolicyRead) || policy.CanChangeJobStatus(ctx, tech.ID, "tech", local.ID) {
		t.Fatal("disabled identity granted access")
	}
}
