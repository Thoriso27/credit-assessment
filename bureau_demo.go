package main

import (
	"context"
	"strings"
)

// demoBureau returns fake, deterministic data so the service can be run and
// tested without any real data source. The scenario depends on the first
// character of the ID number in the request:
//
//	0...  no record at the bureau
//	9...  one defaulted loan in arrears and several recent enquiries
//	other one performing loan (reported by both demo bureaus) and,
//	      for demo bureau B, one paid-up loan
type demoBureau struct {
	name    string
	variant int
}

func demoBureaus() []Bureau {
	return []Bureau{
		demoBureau{name: "Demo Bureau A", variant: 0},
		demoBureau{name: "Demo Bureau B", variant: 1},
	}
}

func (d demoBureau) Name() string { return d.name }

func (d demoBureau) Lookup(ctx context.Context, req AssessRequest) (*BureauReport, error) {
	id := req.NationalID
	if id == "" {
		id = req.PassportNo
	}
	if id == "" {
		id = req.VoterRollNo
	}

	if strings.HasPrefix(id, "0") {
		return &BureauReport{Source: d.name}, nil // no record
	}

	dob := req.DateOfBirth
	if dob == "" {
		dob = "1990-01-01"
	}

	rep := &BureauReport{
		Source:  d.name,
		Matched: true,
		Identity: Identity{
			FullName:    strings.ToUpper(strings.TrimSpace(req.Name1 + " " + req.Name2)),
			NationalID:  id,
			DateOfBirth: dob,
			Gender:      req.Sex,
		},
	}

	if strings.HasPrefix(id, "9") {
		rep.Accounts = []BureauAccount{{
			Reference:       "DEMO-2001",
			Institution:     "Example Bank",
			Sector:          "Banking",
			AccountType:     "Term loan",
			RawStatus:       "Non-performing",
			Status:          StatusDefaulted,
			PrincipalAmount: 500000,
			Balance:         420000,
			MonthlyPayment:  35000,
			DaysInArrears:   120,
			WorstArrearDays: 120,
			RegulatoryClass: "Stage 3",
			OpenDate:        "2024-03-01",
		}}
		rep.Enquiries30Days = 4
		return rep, nil
	}

	// The same performing loan is reported by both bureaus, with slightly
	// different detail, to show how duplicates are merged.
	loan := BureauAccount{
		Reference:       "DEMO-1001",
		Institution:     "Example Microfinance",
		Sector:          "Microfinance",
		AccountType:     "Personal loan",
		RawStatus:       "Current",
		Status:          StatusPerforming,
		PrincipalAmount: 300000,
		Balance:         180000,
		OpenDate:        "2025-06-01",
	}
	if d.variant == 0 {
		loan.MonthlyPayment = 25000
	}
	rep.Accounts = []BureauAccount{loan}

	if d.variant == 1 {
		rep.Accounts = append(rep.Accounts, BureauAccount{
			Reference:       "DEMO-1002",
			Institution:     "Example SACCO",
			Sector:          "Cooperative",
			AccountType:     "Salary advance",
			RawStatus:       "Settled",
			Status:          StatusPaidUp,
			PrincipalAmount: 80000,
			OpenDate:        "2023-01-15",
			ClosedDate:      "2023-07-15",
		})
	}
	rep.Enquiries30Days = 1
	return rep, nil
}
