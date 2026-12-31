package main

import (
	"context"
	"strings"
	"testing"
)

func run(t *testing.T, req AssessRequest) *CreditAssessment {
	t.Helper()
	s := &Server{bureaus: demoBureaus()}
	a, err := s.assess(context.Background(), req)
	if err != nil {
		t.Fatalf("assess failed: %v", err)
	}
	return a
}

func TestCleanApplicantMergesDuplicateAccounts(t *testing.T) {
	a := run(t, AssessRequest{Name1: "Banda", Name2: "James", NationalID: "12345678"})

	// Both demo bureaus report DEMO-1001, so it must appear once.
	if len(a.Accounts) != 2 {
		t.Fatalf("want 2 merged accounts, got %d", len(a.Accounts))
	}
	if !strings.Contains(a.Accounts[0].Source, " + ") {
		t.Errorf("shared account should list both sources, got %q", a.Accounts[0].Source)
	}
	if a.Accounts[0].MonthlyPayment != 25000 {
		t.Errorf("monthly payment should be filled from the bureau that has it, got %v", a.Accounts[0].MonthlyPayment)
	}
	if a.TotalOpenAccounts != 1 || a.TotalPaidUpAccounts != 1 {
		t.Errorf("want 1 open and 1 paid-up, got %d and %d", a.TotalOpenAccounts, a.TotalPaidUpAccounts)
	}
	if a.Verdict != "LOW RISK — ELIGIBLE" {
		t.Errorf("unexpected verdict %q", a.Verdict)
	}
	if a.NoBureauMatch {
		t.Error("NoBureauMatch should be false")
	}
}

func TestDefaultedApplicantIsHighRisk(t *testing.T) {
	a := run(t, AssessRequest{Name1: "Banda", Name2: "James", NationalID: "90000001"})
	if a.TotalDefaultedAccounts != 1 || !a.HasStage3Loan {
		t.Errorf("want 1 defaulted and stage 3, got %d and %v", a.TotalDefaultedAccounts, a.HasStage3Loan)
	}
	if a.WorstArrearDays != 120 {
		t.Errorf("worst arrear = %d", a.WorstArrearDays)
	}
	if !strings.HasPrefix(a.Verdict, "HIGH RISK") {
		t.Errorf("unexpected verdict %q", a.Verdict)
	}
}

func TestNoRecordIsNotLowRisk(t *testing.T) {
	a := run(t, AssessRequest{Name1: "Banda", Name2: "James", NationalID: "00000000", DateOfBirth: "1990-01-01", Sex: "F"})
	if !a.NoBureauMatch {
		t.Fatal("NoBureauMatch should be true")
	}
	if strings.HasPrefix(a.Verdict, "LOW RISK") {
		t.Errorf("no record must not be reported as low risk: %q", a.Verdict)
	}
	// The record still says who was checked.
	if a.Applicant != "Banda James" || a.NationalID != "00000000" || a.DateOfBirth != "1990-01-01" || a.Gender != "F" {
		t.Errorf("identity not taken from request: %+v", a)
	}
}

func TestOneBureauMissingStillWorks(t *testing.T) {
	a := mergeReports([]*BureauReport{
		{Source: "Only Bureau", Matched: true, Identity: Identity{FullName: "TEST PERSON"}},
	}, AssessRequest{NationalID: "5555"})
	if a.Applicant != "TEST PERSON" || a.NationalID != "5555" {
		t.Errorf("identity wrong: %q %q", a.Applicant, a.NationalID)
	}
	if a.NoBureauMatch {
		t.Error("a matched bureau with no accounts is not a no-match")
	}
}

func TestValidate(t *testing.T) {
	bad := []AssessRequest{
		{},
		{Name1: "A", Name2: "B"},
		{Name1: "A", NationalID: "1"},
	}
	for i, r := range bad {
		if r.validate() == "" {
			t.Errorf("case %d should be invalid", i)
		}
	}
	ok := AssessRequest{Name1: "A", Name2: "B", PassportNo: "P1"}
	if msg := ok.validate(); msg != "" || ok.Purpose != "loan_application" {
		t.Errorf("valid request rejected or purpose not defaulted: %q %q", msg, ok.Purpose)
	}
}
