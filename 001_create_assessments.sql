-- Assessment summaries. Raw bureau data and individual account lines are not stored.
CREATE TABLE assessments (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  applicant_name VARCHAR(255) NOT NULL,
  national_id VARCHAR(50) NULL,
  date_of_birth DATE NULL,
  gender VARCHAR(10) NULL,
  data_sources VARCHAR(255) NOT NULL,

  total_open_accounts INT UNSIGNED NOT NULL DEFAULT 0,
  total_paid_up_accounts INT UNSIGNED NOT NULL DEFAULT 0,
  total_defaulted_accounts INT UNSIGNED NOT NULL DEFAULT 0,
  total_disputed_accounts INT UNSIGNED NOT NULL DEFAULT 0,
  accounts_in_arrears INT UNSIGNED NOT NULL DEFAULT 0,
  worst_arrear_days INT UNSIGNED NOT NULL DEFAULT 0,
  total_outstanding_balance DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  total_monthly_obligations DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  has_npl_or_stage3_loan TINYINT(1) NOT NULL DEFAULT 0,
  recent_enquiries_30_days INT UNSIGNED NOT NULL DEFAULT 0,

  repayment_rating VARCHAR(32) NULL,
  repayment_details TEXT NULL,
  loan_performance_rating VARCHAR(32) NULL,
  loan_performance_details TEXT NULL,
  obligations_rating VARCHAR(32) NULL,
  obligations_details TEXT NULL,
  utilisation_rating VARCHAR(32) NULL,
  utilisation_details TEXT NULL,
  arrears_rating VARCHAR(32) NULL,
  arrears_details TEXT NULL,
  enquiry_rating VARCHAR(32) NULL,
  enquiry_details TEXT NULL,
  risk_rating VARCHAR(32) NULL,
  risk_details TEXT NULL,

  verdict VARCHAR(100) NULL,
  recommendation TEXT NULL,
  requested_by VARCHAR(255) NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

  INDEX idx_assessments_national_id (national_id),
  INDEX idx_assessments_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
