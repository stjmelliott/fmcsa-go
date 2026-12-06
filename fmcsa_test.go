package fmcsa_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stjmelliott/fmcsa-go"
)

func TestEvaluateHealthyCarrier(t *testing.T) {
	rep := fmcsa.EvaluateVettingRisk(fmcsa.CarrierSnapshot{
		USDOTNumber:        "1234567",
		LegalName:          "MIDWEST SAMPLE FLEET LLC",
		OperatingStatus:    "ACTIVE",
		AuthorityAgeDays:   1825,
		PowerUnits:         42,
		Drivers:            45,
		HasCommonAuthority: true,
		BIPDInsuranceUSD:   1000000,
		VehicleOOSPct:      14.2,
		DriverOOSPct:       3.1,
		SafetyRating:       "S",
	})
	if !rep.Approved || rep.RiskTier != "LOW" || rep.RiskScore != 0 {
		t.Fatalf("expected LOW/approved for healthy carrier, got %+v", rep)
	}
}

func TestEvaluateDoubleBrokeringRedFlags(t *testing.T) {
	rep := fmcsa.EvaluateVettingRisk(fmcsa.CarrierSnapshot{
		USDOTNumber:              "9999999",
		OperatingStatus:          "ACTIVE",
		AuthorityAgeDays:         25,
		PowerUnits:               0,
		HasCommonAuthority:       true,
		HasBrokerAuthority:       true,
		BIPDInsuranceUSD:         750000,
		BMC84BondActive:          false,
		RecentRevocationCount12M: 1,
		VirtualOfficeOrPOBox:     true,
		RecentMCS150ChangeDays:   7,
	})
	if rep.Approved || rep.RiskTier != "DO_NOT_DISPATCH" || rep.RiskScore < 50 {
		t.Fatalf("expected DO_NOT_DISPATCH for high-fraud profile, got %+v", rep)
	}
}

func TestClientFetchStateCensusMock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/fmcsa-census" || r.URL.Query().Get("state") != "IA" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"state":"IA","active_usdot_entities":38000}`))
	}))
	defer srv.Close()

	cl := fmcsa.NewClient()
	cl.BaseURL = srv.URL
	got, err := cl.FetchStateCensus(context.Background(), "IA")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got["state"] != "IA" {
		t.Fatalf("expected state IA, got %+v", got)
	}
}

func ExampleEvaluateVettingRisk() {
	rep := fmcsa.EvaluateVettingRisk(fmcsa.CarrierSnapshot{
		USDOTNumber:        "1234567",
		OperatingStatus:    "ACTIVE",
		AuthorityAgeDays:   900,
		PowerUnits:         18,
		HasCommonAuthority: true,
		BIPDInsuranceUSD:   1000000,
		SafetyRating:       "S",
	})
	fmt.Printf("tier=%s approved=%v score=%d\n", rep.RiskTier, rep.Approved, rep.RiskScore)
	// Output:
	// tier=LOW approved=true score=0
}
