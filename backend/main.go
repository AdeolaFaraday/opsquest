package main

import (
	"fmt"

	"github.com/AdeolaFaraday/opsquest/internal/incidents"
)

func resolveIncident(incident *incidents.Incident) {
	incident.Status = "Resolved"
	incident.IsResolved = true
}

func validateIncident(incident incidents.Incident) error {
	if incident.Service == "" {
		return fmt.Errorf("service name cannot be empty")
	}
	if incident.Latency < 0 {
		return fmt.Errorf("latency cannot be negative")
	}
	return nil
}

func main() {
	// Exercise A & C: Using incidents.Incident from internal/incidents and resolveIncident with a pointer
	dbIncident := incidents.Incident{
		ID:         1,
		Service:    "Database",
		Latency:    850,
		Status:     "Critical",
		IsResolved: false,
	}
	fmt.Printf("Before resolve: %+v\n", dbIncident)
	resolveIncident(&dbIncident)
	fmt.Printf("After resolve:  %+v\n", dbIncident)

	fmt.Println("---")

	// Exercise B: Error handling with validateIncident
	testCases := []incidents.Incident{
		{ID: 2, Service: "API Gateway", Latency: 150, Status: "Healthy", IsResolved: false},
		{ID: 3, Service: "", Latency: 200, Status: "Healthy", IsResolved: false},
		{ID: 4, Service: "Auth Service", Latency: -50, Status: "Critical", IsResolved: false},
	}

	for _, inc := range testCases {
		if err := validateIncident(inc); err != nil {
			fmt.Printf("Incident %d validation failed: %v\n", inc.ID, err)
		} else {
			fmt.Printf("Incident %d (%s) is valid\n", inc.ID, inc.Service)
		}
	}
}
