# credit-assessment

A small Go service that combines credit reports from one or more data sources ("bureaus"), scores the applicant on seven parameters, and returns a verdict and recommendation for a loan application.

The scoring engine, HTTP service and database layer are bureau-independent. Each data source plugs in through a small `Bureau` interface. This repository includes **demo adapters that return fake data**, so you can run and test everything without any real data source.

All names, IDs and amounts in this project are fictional.

## How it works

```
request ──► Bureau adapter A ─┐
            Bureau adapter B ─┼─► merge accounts ─► score 7 parameters ─► verdict
            Bureau adapter N ─┘                                   │
                                                                  └─► (optional) MySQL
```

- Every adapter returns the same neutral `BureauReport` (identity, accounts, recent enquiries).
- Accounts reported by several bureaus under the same reference are merged into one.
- If a bureau fails, the others are still used. If all fail, the request returns an error.
- If **no** bureau has a record of the applicant, the verdict is `NO CREDIT HISTORY — INSUFFICIENT DATA`, not "low risk". No record and a clean record are different outcomes.

### The seven parameters

1. Repayment behaviour and history
2. Performance of loans
3. Outstanding loan obligations
4. Credit utilisation and exposure
5. Arrears and default history
6. Credit enquiries and borrowing pattern
7. Overall risk profile and affordability

The thresholds are in `assess.go`. Change them to suit your own credit policy.

## Quick start

Requires Go 1.22 or later.

```
go mod tidy
go run . demo -name1 Banda -name2 James -id 12345678
```

The demo adapters choose a scenario from the first character of the ID:

| ID starts with | Scenario |
|---|---|
| `0` | No record at any bureau |
| `9` | One defaulted loan, 120 days in arrears, several recent enquiries |
| anything else | One performing loan (reported by both demo bureaus, so it is merged) and one paid-up loan |

```
go run . demo -name1 Banda -name2 James -id 90000001
go run . demo -name1 Banda -name2 James -id 00000000
```

## Running the service

```
cp .env.example .env
go run . serve
```

| Method | Path | Description |
|---|---|---|
| POST | `/assess` | Run an assessment, JSON response |
| POST | `/assess/summary` | Same, plain text response |
| GET | `/assessments/{id}` | Fetch a saved assessment |
| GET | `/assessments/by-national-id/{id}` | Saved assessments for an ID number |
| GET | `/health` | Health check |

Example request:

```json
{
  "name1": "Banda",
  "name2": "James",
  "nationalID": "12345678",
  "dateOfBirth": "1990-01-01",
  "sex": "M"
}
```

`name1` and `name2` are required, along with at least one of `nationalID`, `passportNo` or `voterRollNo`. The other fields are passed to the adapters, which use what their source needs. `purpose` is optional and defaults to `loan_application`.

PowerShell:

```powershell
Invoke-RestMethod -Uri "http://localhost:8080/assess" -Method Post -ContentType "application/json" `
  -Body '{"name1":"Banda","name2":"James","nationalID":"12345678"}'
```

## Saving assessments (optional)

Set the `DB_*` variables in `.env`, then create the table:

```
go run . migrate
```

Only the assessment summary is saved: applicant details, totals, the seven ratings, the verdict and the recommendation. Individual account lines and raw bureau data are not stored. Without a database the service still works and simply doesn't save.

Send an `X-Requested-By` header to record who made each request.

## Writing an adapter

An adapter implements two methods and registers itself. Put it in a file whose name ends in `_private.go` to keep it out of version control (see `.gitignore`).

```go
// mybureau_private.go
package main

import (
	"context"
	"fmt"
	"os"
)

type myBureau struct{ baseURL, apiKey string }

func init() {
	registerBureau(func(cfg *Config) (Bureau, error) {
		b := &myBureau{baseURL: os.Getenv("MYBUREAU_URL"), apiKey: os.Getenv("MYBUREAU_KEY")}
		if b.baseURL == "" || b.apiKey == "" {
			return nil, fmt.Errorf("MYBUREAU_URL or MYBUREAU_KEY not set")
		}
		return b, nil
	})
}

func (b *myBureau) Name() string { return "My Bureau" }

func (b *myBureau) Lookup(ctx context.Context, req AssessRequest) (*BureauReport, error) {
	// 1. Send the request your data source expects.
	// 2. Convert its response into a BureauReport:
	//      Matched: false if the source has no record of the person
	//      Accounts: each with Status set to one of the Status* constants
	// 3. On failure return a short error. Never include the raw response:
	//    it contains personal data and ends up in logs.
	return &BureauReport{Source: b.Name()}, nil
}
```

When at least one adapter is registered, the demo adapters are not used by `serve`.

## Merging saved reports

`assess` merges reports you have saved as JSON in the `BureauReport` format:

```
go run . assess -report a.json -report b.json
```

## Tests

```
go test ./...
```

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `LISTEN_ADDR` | `:8080` | Address the service listens on |
| `CURRENCY` | `MWK` | Currency code shown in the assessment details |
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME` | | MySQL connection (optional) |

`.env` is read from the working directory. It is listed in `.gitignore`. Never commit it.

## Security and data protection

- The service authenticates to nothing by itself, and its own endpoints do **not** authenticate callers. Anyone who can reach the port can run assessments and read results. Run it only on a private network, or put it behind your own authentication.
- Credit reports are personal data. Keep logs, saved assessments and report files restricted, and make sure your use complies with the data protection law and the data-source agreements that apply to you.
- This is a decision-support tool. Its verdicts are not a substitute for your own credit policy and human judgement.

## Licence

Add a licence file of your choice before publishing.
