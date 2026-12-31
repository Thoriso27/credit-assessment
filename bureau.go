package main

import (
	"context"
	"log"
)

// Normalised account status values. A bureau adapter maps whatever status
// vocabulary its data source uses onto these four.
const (
	StatusPerforming = "PERFORMING"
	StatusPaidUp     = "PAID_UP"
	StatusDefaulted  = "DEFAULTED"
	StatusDisputed   = "DISPUTED"
)

// AssessRequest is the applicant information submitted by the caller.
// It is passed unchanged to every bureau adapter.
type AssessRequest struct {
	Name1           string `json:"name1"` // surname
	Name2           string `json:"name2"` // first name
	Name3           string `json:"name3,omitempty"`
	NationalID      string `json:"nationalID,omitempty"`
	PassportNo      string `json:"passportNo,omitempty"`
	VoterRollNo     string `json:"voterRollNo,omitempty"`
	DrivingLicense  string `json:"drivingLicense,omitempty"`
	DateOfBirth     string `json:"dateOfBirth,omitempty"` // YYYY-MM-DD
	TelephoneMobile string `json:"telephoneMobile,omitempty"`
	Sex             string `json:"sex,omitempty"` // M or F

	// Purpose of the enquiry: loan_application (default), account_opening,
	// monitoring or verification. Adapters translate this into whatever
	// their source expects.
	Purpose string `json:"purpose,omitempty"`
}

// Identity is who the bureau says the subject is.
type Identity struct {
	FullName    string `json:"fullName"`
	NationalID  string `json:"nationalID,omitempty"`
	DateOfBirth string `json:"dateOfBirth,omitempty"` // YYYY-MM-DD
	Gender      string `json:"gender,omitempty"`
}

// BureauAccount is one credit account in the neutral format the scoring
// engine understands. Adapters convert their source data into this shape.
type BureauAccount struct {
	Reference       string  `json:"reference"` // used to match the same account across bureaus
	Institution     string  `json:"institution"`
	Sector          string  `json:"sector,omitempty"`
	AccountType     string  `json:"accountType,omitempty"`
	RawStatus       string  `json:"rawStatus,omitempty"`
	Status          string  `json:"status"` // one of the Status* constants
	PrincipalAmount float64 `json:"principalAmount"`
	Balance         float64 `json:"balance"`
	MonthlyPayment  float64 `json:"monthlyPayment"`
	DaysInArrears   int     `json:"daysInArrears"`
	WorstArrearDays int     `json:"worstArrearDays"`
	RegulatoryClass string  `json:"regulatoryClass,omitempty"` // e.g. "Stage 3", "Loss"
	OpenDate        string  `json:"openDate,omitempty"`        // YYYY-MM-DD
	ClosedDate      string  `json:"closedDate,omitempty"`      // empty while the account is open
}

// BureauReport is what every adapter returns.
type BureauReport struct {
	Source          string          `json:"source"`          // adapter name
	Matched         bool            `json:"matched"`         // false when the bureau has no record of the subject
	Identity        Identity        `json:"identity"`        // only meaningful when Matched
	Accounts        []BureauAccount `json:"accounts"`        // may be empty even when Matched
	Enquiries30Days int             `json:"enquiries30Days"` // enquiries by other lenders in the last 30 days
}

// Bureau is implemented by every data source.
//
// Adapters must not put raw upstream responses into returned errors:
// those can contain personal data and end up in logs.
type Bureau interface {
	Name() string
	Lookup(ctx context.Context, req AssessRequest) (*BureauReport, error)
}

// BureauFactory builds an adapter from configuration. An adapter reads its
// own settings (URLs, credentials) from environment variables.
type BureauFactory func(cfg *Config) (Bureau, error)

var bureauFactories []BureauFactory

// registerBureau is called from an adapter's init() function.
func registerBureau(f BureauFactory) {
	bureauFactories = append(bureauFactories, f)
}

// loadBureaus builds every registered adapter. If none are registered the
// built-in demo adapters (fake data) are used so the service still runs.
func loadBureaus(cfg *Config) []Bureau {
	var out []Bureau
	for _, f := range bureauFactories {
		b, err := f(cfg)
		if err != nil {
			log.Printf("skipping bureau adapter: %v", err)
			continue
		}
		out = append(out, b)
	}
	if len(out) == 0 {
		log.Println("no bureau adapters registered, using built-in demo adapters (fake data)")
		return demoBureaus()
	}
	return out
}
