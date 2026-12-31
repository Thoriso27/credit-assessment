package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "migrate":
		cfg, err := loadConfig()
		if err != nil {
			log.Fatalf("Config error: %v", err)
		}
		runMigrations(cfg)

	case "serve":
		cfg, err := loadConfig()
		if err != nil {
			log.Fatalf("Config error: %v", err)
		}
		startServer(cfg)

	case "demo":
		runDemo(os.Args[2:])

	case "assess":
		fs := flag.NewFlagSet("assess", flag.ExitOnError)
		var files []string
		fs.Func("report", "Path to a saved bureau report (JSON). Repeat for each bureau.", func(v string) error {
			files = append(files, v)
			return nil
		})
		fs.Parse(os.Args[2:])
		if len(files) == 0 {
			log.Fatal("Usage: go run . assess -report a.json -report b.json")
		}
		loadConfig()
		runAssess(files)

	default:
		printUsage()
		os.Exit(1)
	}
}

// runDemo runs the assessment against the built-in demo bureaus (fake data).
func runDemo(args []string) {
	fs := flag.NewFlagSet("demo", flag.ExitOnError)
	name1 := fs.String("name1", "", "Surname (required)")
	name2 := fs.String("name2", "", "First name (required)")
	id := fs.String("id", "", "ID number (required). Starts with 0: no record. Starts with 9: defaulted loan.")
	dob := fs.String("dob", "", "Date of birth (YYYY-MM-DD)")
	sex := fs.String("sex", "", "Sex (M/F)")
	fs.Parse(args)

	req := AssessRequest{Name1: *name1, Name2: *name2, NationalID: *id, DateOfBirth: *dob, Sex: *sex}
	if msg := req.validate(); msg != "" {
		log.Fatalf("Error: %s\nUsage: go run . demo -name1 Banda -name2 James -id 12345678", msg)
	}
	loadConfig()

	s := &Server{bureaus: demoBureaus()}
	a, err := s.assess(context.Background(), req)
	if err != nil {
		log.Fatalf("Error: %v", err)
	}
	printJSON(a)
}

func printJSON(v any) {
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		log.Fatalf("JSON error: %v", err)
	}
	fmt.Println(string(out))
}

func printUsage() {
	fmt.Println(strings.TrimSpace(`
Credit assessment engine

Commands:
  serve                   Start the HTTP service
  migrate                 Create or update the database tables
  demo [flags]            Run an assessment against built-in demo data
  assess -report FILE...  Merge saved bureau report files into one assessment

Demo flags:
  -name1  Surname (required)
  -name2  First name (required)
  -id     ID number (required)
  -dob    Date of birth (YYYY-MM-DD)
  -sex    Sex (M/F)

Examples:
  go run . demo -name1 Banda -name2 James -id 12345678
  go run . demo -name1 Banda -name2 James -id 90000001
  go run . demo -name1 Banda -name2 James -id 00000000
  go run . serve
  go run . assess -report a.json -report b.json`))
}
