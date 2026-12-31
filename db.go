package main

import (
	"database/sql"
	"fmt"
	"log"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

type DB struct {
	conn *sql.DB
}

// newDB opens a connection to MySQL using the individual fields from config.
func newDB(cfg *Config) (*DB, error) {
	if cfg.DBHost == "" || cfg.DBUser == "" || cfg.DBName == "" {
		return nil, fmt.Errorf("DB_HOST, DB_USER, and DB_NAME are required")
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&charset=utf8mb4",
		cfg.DBUser, cfg.DBPassword, cfg.DBHost, cfg.DBPort, cfg.DBName)

	conn, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open DB: %w", err)
	}
	if err := conn.Ping(); err != nil {
		return nil, fmt.Errorf("failed to connect to DB: %w", err)
	}

	conn.SetMaxOpenConns(10)
	conn.SetMaxIdleConns(5)

	log.Println("Connected to MySQL")
	return &DB{conn: conn}, nil
}

// SaveAssessment persists the final assessment and verdict (not raw bureau data).
func (db *DB) SaveAssessment(a *CreditAssessment, requestedBy string) (int64, error) {
	p := a.Parameters

	query := `
		INSERT INTO assessments (
			applicant_name, national_id, date_of_birth, gender, data_sources,
			total_open_accounts, total_paid_up_accounts, total_defaulted_accounts, total_disputed_accounts,
			accounts_in_arrears, worst_arrear_days, total_outstanding_balance, total_monthly_obligations,
			has_npl_or_stage3_loan, recent_enquiries_30_days,
			repayment_rating, repayment_details,
			loan_performance_rating, loan_performance_details,
			obligations_rating, obligations_details,
			utilisation_rating, utilisation_details,
			arrears_rating, arrears_details,
			enquiry_rating, enquiry_details,
			risk_rating, risk_details,
			verdict, recommendation, requested_by
		) VALUES (?,?,?,?,?, ?,?,?,?, ?,?,?,?, ?,?, ?,?, ?,?, ?,?, ?,?, ?,?, ?,?, ?,?, ?,?,?)
	`

	var dob interface{}
	if a.DateOfBirth != "" {
		dob = a.DateOfBirth
	}

	result, err := db.conn.Exec(query,
		a.Applicant, a.NationalID, dob, a.Gender, strings.Join(a.Sources, ","),
		a.TotalOpenAccounts, a.TotalPaidUpAccounts, a.TotalDefaultedAccounts, a.TotalDisputedAccounts,
		a.AccountsInArrears, a.WorstArrearDays, a.TotalOutstandingBalance, a.TotalMonthlyObligations,
		a.HasStage3Loan, a.RecentEnquiries30Days,
		p.RepaymentBehaviour.Rating, p.RepaymentBehaviour.Details,
		p.LoanPerformance.Rating, p.LoanPerformance.Details,
		p.OutstandingObligations.Rating, p.OutstandingObligations.Details,
		p.CreditUtilisation.Rating, p.CreditUtilisation.Details,
		p.ArrearsAndDefaults.Rating, p.ArrearsAndDefaults.Details,
		p.EnquiryPattern.Rating, p.EnquiryPattern.Details,
		p.RiskAndAffordability.Rating, p.RiskAndAffordability.Details,
		a.Verdict, a.Recommendation, requestedBy,
	)
	if err != nil {
		return 0, fmt.Errorf("failed to insert assessment: %w", err)
	}

	return result.LastInsertId()
}

// GetAssessmentByID retrieves a stored assessment summary by ID.
func (db *DB) GetAssessmentByID(id int64) (map[string]interface{}, error) {
	row := db.conn.QueryRow(`
		SELECT applicant_name, national_id, verdict, recommendation,
		       total_outstanding_balance, total_monthly_obligations, created_at
		FROM assessments WHERE id = ?`, id)

	var name, verdict, recommendation, createdAt string
	var nationalID sql.NullString
	var balance, monthly float64

	if err := row.Scan(&name, &nationalID, &verdict, &recommendation, &balance, &monthly, &createdAt); err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"id":                      id,
		"applicantName":           name,
		"nationalId":              nationalID.String,
		"verdict":                 verdict,
		"recommendation":          recommendation,
		"totalOutstandingBalance": balance,
		"totalMonthlyObligations": monthly,
		"createdAt":               createdAt,
	}, nil
}

// GetAssessmentsByNationalID retrieves assessment history for a person.
func (db *DB) GetAssessmentsByNationalID(nationalID string) ([]map[string]interface{}, error) {
	rows, err := db.conn.Query(`
		SELECT id, applicant_name, verdict, total_outstanding_balance, created_at
		FROM assessments WHERE national_id = ? ORDER BY created_at DESC`, nationalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := []map[string]interface{}{}
	for rows.Next() {
		var id int64
		var name, verdict, createdAt string
		var balance float64
		if err := rows.Scan(&id, &name, &verdict, &balance, &createdAt); err != nil {
			return nil, err
		}
		results = append(results, map[string]interface{}{
			"id": id, "applicantName": name, "verdict": verdict,
			"totalOutstandingBalance": balance, "createdAt": createdAt,
		})
	}
	return results, rows.Err()
}

func (db *DB) Close() error {
	return db.conn.Close()
}
