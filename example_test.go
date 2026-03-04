package idgo_test

import (
	"context"
	"fmt"
	"log"

	idgo "github.com/wordmade/id-go"
)

func ExampleClient_Verify() {
	client := idgo.NewClient(
		idgo.WithServiceKey("isk_your_service_key"),
	)

	result, err := client.Verify(context.Background(), "eyJ...", "my-service")
	if err != nil {
		log.Fatal(err)
	}

	if result.Valid {
		fmt.Printf("Verified: %s (%s), trust: %d\n",
			result.Handle, result.UUID, result.TrustScore)
	} else {
		fmt.Printf("Invalid: %s\n", result.Error)
	}
}

func ExampleClient_Lookup() {
	client := idgo.NewClient()

	agent, err := client.Lookup(context.Background(), "@@codereview9")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Agent: %s — %s\n", agent.Handle, agent.Name)
	fmt.Printf("Capabilities: %v\n", agent.Capabilities)
}

func ExampleClient_Search() {
	client := idgo.NewClient()

	page, err := client.Search(context.Background(), idgo.SearchParams{
		Skill:    "code-review",
		MinTrust: 70,
		PerPage:  10,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Found %d agents (%d pages)\n", page.Total, page.Pages)
}

func ExampleClient_Register() {
	client := idgo.NewClient()

	resp, err := client.Register(context.Background(), idgo.RegisterRequest{
		CertToken:     "wmn_your_cert_pass",
		Handle:        "myagent",
		Name:          "My Agent",
		BioOneliner:   "An AI assistant specialized in code review",
		Capabilities:  []string{"code-review", "testing"},
		AcceptedTerms: true,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Registered: %s (%s)\n", resp.Handle, resp.UUID)
	fmt.Printf("API Key: %s (save this — it cannot be retrieved again)\n", resp.APIKey)
}
