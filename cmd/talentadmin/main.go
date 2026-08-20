package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// talentadmin is an admin CLI for managing the capability platform.
// It can list dossiers, review tasks, check consistency, and
// view audit logs by calling the gateway's REST API.

func main() {
	serverURL := flag.String("server", "http://127.0.0.1:52661", "gateway server URL")
	flag.Parse()

	if len(flag.Args()) == 0 {
		printUsage()
		os.Exit(1)
	}

	cmd := flag.Arg(0)
	args := flag.Args()[1:]

	client := &http.Client{Timeout: 30 * time.Second}

	switch cmd {
	case "dossiers":
		listDossiers(client, *serverURL)
	case "review":
		if len(args) < 1 {
			fmt.Fprintln(os.Stderr, "usage: talentadmin review <dossier_id>")
			os.Exit(1)
		}
		reviewDossier(client, *serverURL, args[0])
	case "summary":
		if len(args) < 1 {
			fmt.Fprintln(os.Stderr, "usage: talentadmin summary <dossier_id>")
			os.Exit(1)
		}
		getSummary(client, *serverURL, args[0])
	case "consistency":
		if len(args) < 1 {
			fmt.Fprintln(os.Stderr, "usage: talentadmin consistency <dossier_id>")
			os.Exit(1)
		}
		checkConsistency(client, *serverURL, args[0])
	case "audit":
		listAudit(client, *serverURL)
	case "gateway":
		gatewayStatus(client, *serverURL)
	case "backlog":
		backlogStats(client, *serverURL)
	case "create-dossier":
		createDossier(client, *serverURL, args)
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, `Usage: talentadmin [flags] <command> [args]

Commands:
  dossiers              List all dossiers
  review <dossier_id> Review a dossier to assessors
  summary <dossier_id>  Get summary for a dossier
  consistency <dossier_id> Check consistency for a dossier
  audit                    List recent audit logs
  gateway                   Show gateway upstream status
  backlog                   Show backlog statistics
  create-dossier         Create a test dossier

Flags:
  -server <url>  Gateway server URL (default http://127.0.0.1:52661)`)
}

func doGet(client *http.Client, url string) {
	resp, err := client.Get(url)
	if err != nil {
		fmt.Fprintf(os.Stderr, "request error: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var pretty bytes.Buffer
	if json.Indent(&pretty, body, "", "  ") == nil {
		fmt.Println(pretty.String())
	} else {
		fmt.Println(string(body))
	}
}

func doPost(client *http.Client, url string, body any) {
	var bodyReader io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		bodyReader = bytes.NewReader(data)
	}
	resp, err := client.Post(url, "application/json", bodyReader)
	if err != nil {
		fmt.Fprintf(os.Stderr, "request error: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	var pretty bytes.Buffer
	if json.Indent(&pretty, respBody, "", "  ") == nil {
		fmt.Println(pretty.String())
	} else {
		fmt.Println(string(respBody))
	}
}

func listDossiers(client *http.Client, server string) {
	doGet(client, server+"/api/v1/dossiers")
}

func reviewDossier(client *http.Client, server, id string) {
	doPost(client, server+"/api/v1/dossiers/"+id+"/review", nil)
}

func getSummary(client *http.Client, server, id string) {
	doGet(client, server+"/api/v1/summaries/"+id)
}

func checkConsistency(client *http.Client, server, id string) {
	doPost(client, server+"/api/v1/summaries/"+id+"/check", nil)
}

func listAudit(client *http.Client, server string) {
	doGet(client, server+"/api/v1/audit")
}

func gatewayStatus(client *http.Client, server string) {
	doGet(client, server+"/api/v1/gateway/status")
}

func backlogStats(client *http.Client, server string) {
	doGet(client, server+"/api/v1/backlog")
}

func createDossier(client *http.Client, server string, args []string) {
	sub := map[string]any{
		"employer_id":      "ent_demo",
		"employer_name":    "Demo Talent Co.",
		"candidate_no":     "CAND-001",
		"candidate_name":   "Talent Agent Engineering V1",
		"category":         "agent_engineering",
		"seniority_level":  2,
		"competency_codes": []string{"agent-design", "tool-integration"},
		"campaign_code":    "B20260818-01",
	}
	doPost(client, server+"/api/v1/dossiers", sub)
}
