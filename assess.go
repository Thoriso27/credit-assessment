package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"strings"
	"time"
)

// currencyCode is used in the human-readable details. Set from CURRENCY.
var currencyCode = "MWK"

// ── Merged account ────────────────────────────────────────────────────────────

type MergedAccount struct {
	AccountNo        string  `json:"AccountNo"`
	Institution      string  `json:"Institution"`
	Sector           string  `json:"Sector"`
	AccountType      string  `json:"AccountType"`
	RawStatus        string  `json:"RawStatus"`
	NormalizedStatus string  `json:"NormalizedStatus"` // PERFORMING | PAID_UP | DEFAULTED | DISPUTED
	PrincipalAmount  float64 `json:"PrincipalAmount"`
	Balance          float64 `json:"Balance"`
	MonthlyPayment   float64 `json:"MonthlyPayment"`
	DaysInArrears    int     `json:"DaysInArrears"`
	WorstArrear      int     `json:"WorstArrearDays"`
	RegulatoryClass  string  `json:"RegulatoryClassification,omitempty"`
	OpenDate         string  `json:"OpenDate,omitempty"`
	ClosedDate       string  `json:"ClosedDate,omitempty"`
	Source           string  `json:"Source"` // bureau name, or several joined with " + "
}

// ── Assessment ────────────────────────────────────────────────────────────────

type CreditAssessment struct {
	Applicant   string   `json:"Applicant"`
	NationalID  string   `json:"NationalID"`
	DateOfBirth string   `json:"DateOfBirth"`
	Gender      string   `json:"Gender"`
	AssessedOn  string   `json:"AssessedOn"`
	Sources     []string `json:"DataSources"`

	// True when no bureau had any record of the applicant. This is different
	// from a record with no adverse items: it means there is nothing to assess.
	NoBureauMatch bool `json:"NoBureauMatch"`

	Accounts []MergedAccount `json:"Accounts"`

	// Key metrics
	TotalOpenAccounts       int     `json:"TotalOpenAccounts"`
	TotalPaidUpAccounts     int     `json:"TotalPaidUpAccounts"`
	TotalDefaultedAccounts  int     `json:"TotalDefaultedAccounts"`
	TotalDisputedAccounts   int     `json:"TotalDisputedAccounts"`
	TotalOutstandingBalance float64 `json:"TotalOutstandingBalance"`
	TotalMonthlyObligations float64 `json:"TotalMonthlyObligations"`
	AccountsInArrears       int     `json:"AccountsInArrears"`
	WorstArrearDays         int     `json:"WorstArrearDays"`
	HasStage3Loan           bool    `json:"HasStage3OrNPLLoan"`
	RecentEnquiries30Days   int     `json:"RecentEnquiries30Days"`

	// Assessment
	Parameters     AssessmentParameters `json:"CreditEligibilityAssessment"`
	Verdict        string               `json:"Verdict"`
	Recommendation string               `json:"Recommendation"`
}

type AssessmentParameters struct {
	RepaymentBehaviour     Parameter `json:"1_RepaymentBehaviourAndHistory"`
	LoanPerformance        Parameter `json:"2_PerformanceOfLoans"`
	OutstandingObligations Parameter `json:"3_OutstandingLoanObligations"`
	CreditUtilisation      Parameter `json:"4_CreditUtilisationAndExposure"`
	ArrearsAndDefaults     Parameter `json:"5_ArrearsAndDefaultHistory"`
	EnquiryPattern         Parameter `json:"6_CreditEnquiriesAndBorrowingPattern"`
	RiskAndAffordability   Parameter `json:"7_OverallRiskProfileAndAffordability"`
}

type Parameter struct {
	Rating  string `json:"Rating"`
	Details string `json:"Details"`
}

// ── Command-line entry point ──────────────────────────────────────────────────

// runAssess merges saved bureau report files (JSON in the BureauReport format).
func runAssess(files []string) {
	var reports []*BureauReport
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			log.Fatalf("Cannot read %s: %v", f, err)
		}
		var r BureauReport
		if err := json.Unmarshal(b, &r); err != nil {
			log.Fatalf("Cannot parse %s: %v", f, err)
		}
		reports = append(reports, &r)
	}
	printJSON(mergeReports(reports, AssessRequest{}))
}

// ── Merge and score ───────────────────────────────────────────────────────────

// mergeReports combines any number of bureau reports into one assessment.
// req is the original request, used to fill identity details that no bureau
// supplied (for example when no bureau has a record of the applicant).
func mergeReports(reports []*BureauReport, req AssessRequest) *CreditAssessment {
	a := &CreditAssessment{
		AssessedOn: time.Now().Format("2006-01-02"),
		Sources:    []string{},
	}

	// Identity: first matched report that names the person; otherwise the request.
	identitySet, anyMatched := false, false
	for _, r := range reports {
		if r == nil {
			continue
		}
		a.Sources = append(a.Sources, r.Source)
		a.RecentEnquiries30Days += r.Enquiries30Days
		if r.Matched {
			anyMatched = true
			if !identitySet && r.Identity.FullName != "" {
				a.Applicant = r.Identity.FullName
				a.NationalID = r.Identity.NationalID
				a.DateOfBirth = r.Identity.DateOfBirth
				a.Gender = r.Identity.Gender
				identitySet = true
			}
		}
	}
	if !identitySet {
		a.Applicant = strings.TrimSpace(req.Name1 + " " + req.Name2)
		a.DateOfBirth = req.DateOfBirth
		a.Gender = req.Sex
		a.NoBureauMatch = !anyMatched
	}
	if a.NationalID == "" {
		a.NationalID = req.NationalID
	}
	if a.DateOfBirth == "" {
		a.DateOfBirth = req.DateOfBirth
	}
	if a.Gender == "" {
		a.Gender = req.Sex
	}

	// Merge accounts. The same account reported by several bureaus is one account.
	byKey := map[string]*MergedAccount{}
	var order []string
	for _, r := range reports {
		if r == nil {
			continue
		}
		for i, acc := range r.Accounts {
			key := acc.Reference
			if key == "" {
				key = fmt.Sprintf("%s#%d", r.Source, i) // no reference: cannot be matched
			}
			if existing, found := byKey[key]; found {
				existing.Source += " + " + r.Source
				if acc.Status == StatusDefaulted {
					existing.NormalizedStatus = StatusDefaulted
				}
				if acc.DaysInArrears > existing.DaysInArrears {
					existing.DaysInArrears = acc.DaysInArrears
				}
				if acc.WorstArrearDays > existing.WorstArrear {
					existing.WorstArrear = acc.WorstArrearDays
				}
				if acc.MonthlyPayment > 0 && existing.MonthlyPayment == 0 {
					existing.MonthlyPayment = acc.MonthlyPayment
				}
				if existing.RegulatoryClass == "" {
					existing.RegulatoryClass = acc.RegulatoryClass
				}
				continue
			}
			byKey[key] = &MergedAccount{
				AccountNo:        acc.Reference,
				Institution:      acc.Institution,
				Sector:           acc.Sector,
				AccountType:      acc.AccountType,
				RawStatus:        acc.RawStatus,
				NormalizedStatus: acc.Status,
				PrincipalAmount:  acc.PrincipalAmount,
				Balance:          acc.Balance,
				MonthlyPayment:   acc.MonthlyPayment,
				DaysInArrears:    acc.DaysInArrears,
				WorstArrear:      acc.WorstArrearDays,
				RegulatoryClass:  acc.RegulatoryClass,
				OpenDate:         acc.OpenDate,
				ClosedDate:       acc.ClosedDate,
				Source:           r.Source,
			}
			order = append(order, key)
		}
	}

	// Metrics
	var totalBalance, totalMonthly float64
	var openCount, paidUp, defaulted, disputed, inArrears, worstArrear int
	var hasStage3 bool

	for _, key := range order {
		ma := byKey[key]
		a.Accounts = append(a.Accounts, *ma)
		isOpen := ma.ClosedDate == ""

		switch ma.NormalizedStatus {
		case StatusPaidUp:
			paidUp++
		case StatusDefaulted:
			defaulted++
			if isOpen {
				openCount++
				totalBalance += ma.Balance
				totalMonthly += ma.MonthlyPayment
			}
		case StatusDisputed:
			disputed++
			if isOpen {
				openCount++
			}
		default: // performing
			if isOpen {
				openCount++
				totalBalance += ma.Balance
				totalMonthly += ma.MonthlyPayment
			}
		}

		if isOpen {
			if ma.DaysInArrears > 0 {
				inArrears++
			}
			if ma.WorstArrear > worstArrear {
				worstArrear = ma.WorstArrear
			}
			if ma.DaysInArrears > worstArrear {
				worstArrear = ma.DaysInArrears
			}
			class := strings.ToLower(ma.RegulatoryClass)
			if strings.Contains(class, "stage 3") || strings.Contains(class, "loss") {
				hasStage3 = true
			}
		}
	}

	a.TotalOpenAccounts = openCount
	a.TotalPaidUpAccounts = paidUp
	a.TotalDefaultedAccounts = defaulted
	a.TotalDisputedAccounts = disputed
	a.TotalOutstandingBalance = math.Round(totalBalance*100) / 100
	a.TotalMonthlyObligations = math.Round(totalMonthly*100) / 100
	a.AccountsInArrears = inArrears
	a.WorstArrearDays = worstArrear
	a.HasStage3Loan = hasStage3

	// No bureau had any record: say so, rather than reporting a clean history.
	if a.NoBureauMatch {
		const unknown = "No bureau record found."
		a.Parameters = AssessmentParameters{
			RepaymentBehaviour:     Parameter{"UNKNOWN", "No bureau record found, so there is no repayment history to assess."},
			LoanPerformance:        Parameter{"UNKNOWN", unknown},
			OutstandingObligations: Parameter{"UNKNOWN", unknown},
			CreditUtilisation:      Parameter{"UNKNOWN", unknown},
			ArrearsAndDefaults:     Parameter{"UNKNOWN", unknown},
			EnquiryPattern:         Parameter{"UNKNOWN", unknown},
			RiskAndAffordability:   Parameter{"UNKNOWN", "Unable to assess: no credit history at any bureau."},
		}
		a.Verdict = "NO CREDIT HISTORY — INSUFFICIENT DATA"
		a.Recommendation = "The applicant has no record at any bureau. This may mean they have never borrowed formally. Use alternative underwriting criteria (income verification, a guarantor, a smaller initial exposure) rather than bureau history."
		return a
	}

	// ── Seven assessment parameters ───────────────────────────────────────────

	// 1. Repayment behaviour
	repayRating, repayDetails := "GOOD", "No missed payments recorded across all bureaus."
	if worstArrear >= 90 {
		repayRating = "POOR"
		repayDetails = fmt.Sprintf("Worst arrear of %d days — indicates prior serious delinquency.", worstArrear)
	} else if worstArrear >= 30 {
		repayRating = "FAIR"
		repayDetails = fmt.Sprintf("Worst arrear of %d days — some payment irregularity.", worstArrear)
	}

	// 2. Loan performance
	perfRating, perfDetails := "GOOD", fmt.Sprintf("All %d open accounts performing.", openCount)
	if defaulted > 0 {
		perfRating = "POOR"
		perfDetails = fmt.Sprintf("%d defaulted account(s) found.", defaulted)
	} else if hasStage3 {
		perfRating = "CAUTION"
		perfDetails = "One or more accounts classified as regulatory Stage 3 (non-performing)."
	} else if inArrears > 0 {
		perfRating = "CAUTION"
		perfDetails = fmt.Sprintf("%d account(s) currently in arrears.", inArrears)
	} else if disputed > 0 {
		perfRating = "CAUTION"
		perfDetails = fmt.Sprintf("%d disputed account(s) found.", disputed)
	}

	// 3. Outstanding obligations
	obligRating := "MODERATE"
	if openCount > 10 {
		obligRating = "HIGH"
	} else if openCount <= 3 {
		obligRating = "LOW"
	}
	obligDetails := fmt.Sprintf("%d open accounts. Total outstanding: %s %.2f. Monthly obligations: %s %.2f.",
		openCount, currencyCode, totalBalance, currencyCode, totalMonthly)

	// 4. Credit utilisation
	utilRating, utilDetails := "NORMAL", fmt.Sprintf("Borrowing across %d active facilities.", openCount)
	if openCount > 15 {
		utilRating = "OVERLEVERAGED"
		utilDetails = fmt.Sprintf("%d open facilities — heavily leveraged. Monthly obligations: %s %.2f.", openCount, currencyCode, totalMonthly)
	} else if openCount > 8 {
		utilRating = "ELEVATED"
		utilDetails = fmt.Sprintf("%d open facilities with %s %.2f monthly obligations.", openCount, currencyCode, totalMonthly)
	}

	// 5. Arrears and defaults
	arrearRating, arrearDetails := "CLEAN", "No defaults, disputes, or adverse events found."
	if defaulted > 0 {
		arrearRating = "ADVERSE"
		arrearDetails = fmt.Sprintf("%d defaulted account(s). Adverse credit history present.", defaulted)
	} else if hasStage3 {
		arrearRating = "ADVERSE"
		arrearDetails = "Regulatory Stage 3 / NPL classification found."
	} else if disputed > 0 {
		arrearRating = "CAUTION"
		arrearDetails = fmt.Sprintf("%d disputed account(s) on record.", disputed)
	} else if worstArrear >= 30 {
		arrearRating = "CAUTION"
		arrearDetails = fmt.Sprintf("Historical arrears of up to %d days recorded.", worstArrear)
	}

	// 6. Enquiry pattern
	enqRating, enqDetails := "NORMAL", fmt.Sprintf("%d enquiry(ies) in last 30 days.", a.RecentEnquiries30Days)
	if a.RecentEnquiries30Days >= 5 {
		enqRating = "ELEVATED"
		enqDetails = fmt.Sprintf("%d enquiries in last 30 days — active borrowing from multiple lenders.", a.RecentEnquiries30Days)
	} else if a.RecentEnquiries30Days >= 3 {
		enqRating = "MODERATE"
	}

	// 7. Overall risk
	riskRating := "LOW"
	if defaulted > 0 || hasStage3 {
		riskRating = "HIGH"
	} else if openCount > 15 || worstArrear >= 90 {
		riskRating = "HIGH"
	} else if openCount > 8 || worstArrear >= 30 || a.RecentEnquiries30Days >= 3 || disputed > 0 {
		riskRating = "MEDIUM"
	}

	a.Parameters = AssessmentParameters{
		RepaymentBehaviour:     Parameter{repayRating, repayDetails},
		LoanPerformance:        Parameter{perfRating, perfDetails},
		OutstandingObligations: Parameter{obligRating, obligDetails},
		CreditUtilisation:      Parameter{utilRating, utilDetails},
		ArrearsAndDefaults:     Parameter{arrearRating, arrearDetails},
		EnquiryPattern:         Parameter{enqRating, enqDetails},
		RiskAndAffordability:   Parameter{riskRating, fmt.Sprintf("Overall risk: %s.", riskRating)},
	}

	switch riskRating {
	case "HIGH":
		a.Verdict = "HIGH RISK — NOT RECOMMENDED"
		a.Recommendation = "Decline application. Applicant is overleveraged or has adverse credit history. If proceeding, require full income verification and senior approval."
	case "MEDIUM":
		a.Verdict = "MEDIUM RISK — PROCEED WITH CAUTION"
		a.Recommendation = "Request proof of income and assess debt-to-income ratio before approving. Consider reduced loan amount."
	default:
		a.Verdict = "LOW RISK — ELIGIBLE"
		a.Recommendation = "Applicant meets basic credit criteria. Proceed with standard due diligence."
	}

	return a
}
