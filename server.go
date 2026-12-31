package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

type AssessResponse struct {
	Assessment *CreditAssessment `json:"assessment,omitempty"`
	Error      string            `json:"error,omitempty"`
}

type Server struct {
	bureaus []Bureau
	db      *DB // nil when no database is configured
}

var errAllBureausFailed = errors.New("all bureau lookups failed")

func startServer(cfg *Config) {
	s := &Server{bureaus: loadBureaus(cfg)}

	db, err := newDB(cfg)
	if err != nil {
		log.Printf("WARNING: database not available, assessments will not be persisted: %v", err)
	} else {
		s.db = db
		defer db.Close()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/assess", s.handleAssess)
	mux.HandleFunc("/assess/summary", s.handleSummary)
	mux.HandleFunc("/assessments/", s.handleGetAssessment)
	mux.HandleFunc("/health", handleHealth)

	log.Printf("Credit assessment service running on %s", cfg.ListenAddr)
	log.Printf("POST /assess                              run an assessment, JSON response")
	log.Printf("POST /assess/summary                      same, plain text response")
	log.Printf("GET  /assessments/{id}                    fetch a saved assessment")
	log.Printf("GET  /assessments/by-national-id/{id}     assessment history for a national ID")
	log.Printf("GET  /health                              health check")

	if err := http.ListenAndServe(cfg.ListenAddr, mux); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status": "ok",
		"time":   time.Now().Format(time.RFC3339),
	})
}

func writeError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(AssessResponse{Error: msg})
}

// validate checks the request and fills in defaults. It returns an error
// message for the caller, or "" if the request is fine.
func (r *AssessRequest) validate() string {
	if r.Name1 == "" || r.Name2 == "" {
		return "name1 and name2 are required"
	}
	if r.NationalID == "" && r.PassportNo == "" && r.VoterRollNo == "" {
		return "at least one identifier required: nationalID, passportNo, or voterRollNo"
	}
	if r.Purpose == "" {
		r.Purpose = "loan_application"
	}
	return ""
}

// assess queries every bureau concurrently and merges whatever comes back.
// If some bureaus fail it carries on with the rest; if all fail it returns
// errAllBureausFailed.
func (s *Server) assess(ctx context.Context, req AssessRequest) (*CreditAssessment, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	reports := make([]*BureauReport, len(s.bureaus))
	var wg sync.WaitGroup
	for i, b := range s.bureaus {
		wg.Add(1)
		go func(i int, b Bureau) {
			defer wg.Done()
			r, err := b.Lookup(ctx, req)
			if err != nil || r == nil {
				// Log the bureau name only, plus whatever the adapter put in its error.
				log.Printf("bureau %q lookup failed: %v", b.Name(), err)
				return
			}
			if r.Source == "" {
				r.Source = b.Name()
			}
			reports[i] = r
		}(i, b)
	}
	wg.Wait()

	var ok []*BureauReport
	for _, r := range reports {
		if r != nil {
			ok = append(ok, r)
		}
	}
	if len(ok) == 0 {
		return nil, errAllBureausFailed
	}
	return mergeReports(ok, req), nil
}

func (s *Server) save(a *CreditAssessment, r *http.Request) {
	if s.db == nil {
		return
	}
	id, err := s.db.SaveAssessment(a, r.Header.Get("X-Requested-By"))
	if err != nil {
		log.Printf("WARNING: failed to save assessment: %v", err)
		return
	}
	log.Printf("Saved assessment id=%d", id)
}

// decodeAndAssess is shared by the JSON and summary handlers.
func (s *Server) decodeAndAssess(w http.ResponseWriter, r *http.Request) *CreditAssessment {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "use POST")
		return nil
	}

	var req AssessRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return nil
	}
	if msg := req.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return nil
	}

	a, err := s.assess(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return nil
	}
	s.save(a, r)
	return a
}

func (s *Server) handleAssess(w http.ResponseWriter, r *http.Request) {
	a := s.decodeAndAssess(w, r)
	if a == nil {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(AssessResponse{Assessment: a})
}

func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	a := s.decodeAndAssess(w, r)
	if a == nil {
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprint(w, formatSummary(a))
}

func formatSummary(a *CreditAssessment) string {
	sep := "================================================================"
	var b strings.Builder

	b.WriteString(sep + "\n")
	b.WriteString("  CREDIT ASSESSMENT REPORT\n")
	b.WriteString(sep + "\n")
	b.WriteString(fmt.Sprintf("  Applicant    : %s\n", a.Applicant))
	b.WriteString(fmt.Sprintf("  National ID  : %s\n", a.NationalID))
	b.WriteString(fmt.Sprintf("  Date of Birth: %s\n", a.DateOfBirth))
	b.WriteString(fmt.Sprintf("  Gender       : %s\n", a.Gender))
	b.WriteString(fmt.Sprintf("  Assessed On  : %s\n", a.AssessedOn))
	b.WriteString(fmt.Sprintf("  Data Sources : %s\n", strings.Join(a.Sources, " + ")))
	b.WriteString(sep + "\n\n")

	if a.NoBureauMatch {
		b.WriteString("  No record found at any bureau.\n")
		b.WriteString("  The applicant likely has no formal credit history.\n\n")
		b.WriteString(fmt.Sprintf("  Verdict       : %s\n", a.Verdict))
		b.WriteString(fmt.Sprintf("  Recommendation: %s\n", a.Recommendation))
		return b.String()
	}

	b.WriteString("  ACCOUNT SUMMARY\n")
	b.WriteString("  ---------------\n")
	b.WriteString(fmt.Sprintf("  Open Accounts            : %d\n", a.TotalOpenAccounts))
	b.WriteString(fmt.Sprintf("  Paid Up Accounts         : %d\n", a.TotalPaidUpAccounts))
	b.WriteString(fmt.Sprintf("  Defaulted Accounts       : %d\n", a.TotalDefaultedAccounts))
	b.WriteString(fmt.Sprintf("  Disputed Accounts        : %d\n", a.TotalDisputedAccounts))
	b.WriteString(fmt.Sprintf("  Accounts in Arrears      : %d\n", a.AccountsInArrears))
	b.WriteString(fmt.Sprintf("  Worst Arrear (days)      : %d\n", a.WorstArrearDays))
	b.WriteString(fmt.Sprintf("  Total Outstanding (%s)  : %.2f\n", currencyCode, a.TotalOutstandingBalance))
	b.WriteString(fmt.Sprintf("  Monthly Obligations (%s): %.2f\n", currencyCode, a.TotalMonthlyObligations))
	b.WriteString(fmt.Sprintf("  Has NPL/Stage 3 Loan     : %v\n", a.HasStage3Loan))
	b.WriteString(fmt.Sprintf("  Enquiries (Last 30 Days) : %d\n\n", a.RecentEnquiries30Days))
	b.WriteString(fmt.Sprintf("  Verdict       : %s\n", a.Verdict))
	b.WriteString(fmt.Sprintf("  Recommendation: %s\n", a.Recommendation))

	return b.String()
}

// handleGetAssessment serves GET /assessments/{id} and
// GET /assessments/by-national-id/{nationalID}.
func (s *Server) handleGetAssessment(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database not configured")
		return
	}
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "use GET")
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/assessments/")

	if strings.HasPrefix(path, "by-national-id/") {
		nationalID := strings.TrimPrefix(path, "by-national-id/")
		results, err := s.db.GetAssessmentsByNationalID(nationalID)
		if err != nil {
			log.Printf("history query failed: %v", err)
			writeError(w, http.StatusInternalServerError, "query failed")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(results)
		return
	}

	var id int64
	if _, err := fmt.Sscanf(path, "%d", &id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid assessment id")
		return
	}

	result, err := s.db.GetAssessmentByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "assessment not found")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
