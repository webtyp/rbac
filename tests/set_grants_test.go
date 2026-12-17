package tests

import (
	"testing"

	"webtyp.com/model"
)

func TestSetGrants_TakesAwayWhatTheRoleNoLongerHas(t *testing.T) {
	svc := newTestService(t)
	p := testProject
	if err := svc.CreateRole(p, "reception", "reception", "Reception", ""); err != nil {
		t.Fatalf("CreateRole: %v", err)
	}
	if err := svc.AssignRoleByCode(p, "u1", "reception"); err != nil {
		t.Fatalf("AssignRoleByCode: %v", err)
	}
	if err := svc.SetGrants(p, "reception", []model.Grant{{Resource: "organization_profile", Actions: model.Read | model.Update}}); err != nil {
		t.Fatalf("SetGrants 1: %v", err)
	}
	if !svc.Can(p, "u1", "organization_profile", model.Update) {
		t.Fatal("expected Update after the first SetGrants")
	}
	if err := svc.SetGrants(p, "reception", []model.Grant{{Resource: "organization_profile", Actions: model.Read}}); err != nil {
		t.Fatalf("SetGrants 2: %v", err)
	}
	if svc.Can(p, "u1", "organization_profile", model.Update) {
		t.Error("Update must be taken away once the declared grants no longer include it")
	}
	if !svc.Can(p, "u1", "organization_profile", model.Read) {
		t.Error("Read must stay")
	}
}
