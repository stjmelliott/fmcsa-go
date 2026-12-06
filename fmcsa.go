package fmcsa

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Public federal USDOT FMCSA Open Data endpoints and Strong Tower open REST APIs.
const (
	USDOTCensusEndpoint    = "https://data.transportation.gov/resource/az4n-8mr2.json"
	USDOTInsuranceEndpoint = "https://data.transportation.gov/resource/6eyk-hxee.json"
	USDOTSMSEndpoint       = "https://data.transportation.gov/resource/rbkj-cgst.json"
	StrongTowerCensusAPI   = "https://strongtoweronline.com/api/v1/fmcsa-census"
	StrongTowerLookupAPI   = "https://strongtoweronline.com/api/v1/usdot-lookup"
)

// CarrierSnapshot models key vetting fields across FMCSA Census, L&I, and SMS datasets.
type CarrierSnapshot struct {
	USDOTNumber              string  `json:"usdot_number"`
	MCNumber                 string  `json:"mc_number,omitempty"`
	LegalName                string  `json:"legal_name"`
	OperatingStatus          string  `json:"operating_status"` // ACTIVE, OUT_OF_SERVICE, INACTIVE
	AuthorityAgeDays         int     `json:"authority_age_days"`
	PowerUnits               int     `json:"power_units"`
	Drivers                  int     `json:"drivers"`
	HasCommonAuthority       bool    `json:"has_common_authority"`
	HasBrokerAuthority       bool    `json:"has_broker_authority"`
	BIPDInsuranceUSD         int     `json:"bipd_insurance_usd"`
	BMC84BondActive          bool    `json:"bmc84_bond_active"`
	RecentRevocationCount12M int     `json:"recent_revocation_count_12m"`
	VehicleOOSPct            float64 `json:"vehicle_oos_pct"`
	DriverOOSPct             float64 `json:"driver_oos_pct"`
	VirtualOfficeOrPOBox     bool    `json:"virtual_office_or_po_box"`
	RecentMCS150ChangeDays   int     `json:"recent_mcs150_change_days"` // 0 means no recent unexpected change
	SafetyRating             string  `json:"safety_rating"`             // S, C, U, UNRATED
}

// RiskFlag represents a single deterministic vetting or double-brokering risk finding.
type RiskFlag struct {
	Severity string `json:"severity"` // critical, high, medium
	Code     string `json:"code"`
	Points   int    `json:"points"`
	Message  string `json:"message"`
}

// VettingReport summarizes carrier qualification risk and dispatch clearance decision.
type VettingReport struct {
	USDOTNumber string     `json:"usdot_number"`
	RiskScore   int        `json:"risk_score_0_to_100"`
	RiskTier    string     `json:"risk_tier"` // LOW, ELEVATED, HIGH, DO_NOT_DISPATCH
	Approved    bool       `json:"approved_for_dispatch"`
	Flags       []RiskFlag `json:"flags"`
}

// EvaluateVettingRisk computes a deterministic 0-100 carrier compliance and
// double-brokering risk score from Census, L&I insurance/bond, and SMS OOS fields.
func EvaluateVettingRisk(c CarrierSnapshot) VettingReport {
	flags := []RiskFlag{}
	score := 0

	add := func(sev, code string, pts int, msg string) {
		flags = append(flags, RiskFlag{Severity: sev, Code: code, Points: pts, Message: msg})
		score += pts
	}

	status := strings.ToUpper(strings.TrimSpace(c.OperatingStatus))
	if status != "ACTIVE" {
		add("critical", "INACTIVE_OR_OOS_AUTHORITY", 50, fmt.Sprintf("Operating status is %q rather than ACTIVE.", c.OperatingStatus))
	}
	if strings.EqualFold(strings.TrimSpace(c.SafetyRating), "U") {
		add("critical", "UNSATISFACTORY_SAFETY_RATING", 50, "Carrier holds an FMCSA Unsatisfactory safety rating.")
	} else if strings.EqualFold(strings.TrimSpace(c.SafetyRating), "C") {
		add("high", "CONDITIONAL_SAFETY_RATING", 20, "Carrier holds an FMCSA Conditional safety rating requiring review.")
	}

	if c.HasCommonAuthority && c.BIPDInsuranceUSD < 750000 {
		add("critical", "INSUFFICIENT_BIPD_INSURANCE", 35, fmt.Sprintf("BIPD liability insurance ($%d) is below federal $750,000 minimum.", c.BIPDInsuranceUSD))
	}
	if c.HasBrokerAuthority && !c.BMC84BondActive {
		add("critical", "MISSING_BMC84_BOND", 35, "Broker authority is present without an active $75,000 BMC-84 bond or BMC-85 trust.")
	}
	if c.RecentRevocationCount12M > 0 {
		pts := 15 * c.RecentRevocationCount12M
		if pts > 30 {
			pts = 30
		}
		add("high", "RECENT_AUTHORITY_REVOCATION", pts, fmt.Sprintf("%d authority revocation(s) logged in the past 12 months.", c.RecentRevocationCount12M))
	}
	if c.AuthorityAgeDays >= 0 && c.AuthorityAgeDays < 90 {
		add("medium", "NEW_AUTHORITY_UNDER_90D", 15, fmt.Sprintf("Authority age is %d days (<90 days elevated fraud window).", c.AuthorityAgeDays))
	}
	if c.HasCommonAuthority && c.PowerUnits == 0 {
		add("high", "ZERO_POWER_UNITS_CARRIER", 25, "Common carrier authority reports 0 power units (double-brokering indicator).")
	}
	if c.HasCommonAuthority && c.HasBrokerAuthority && c.PowerUnits <= 1 {
		add("high", "DUAL_AUTHORITY_SINGLE_TRUCK", 20, "Combined carrier + broker authority with <=1 truck warrants rate-con verification.")
	}
	if c.VirtualOfficeOrPOBox {
		add("medium", "VIRTUAL_ADDRESS_OR_PO_BOX", 12, "Physical address matches a PO Box or virtual mailbox pattern.")
	}
	if c.RecentMCS150ChangeDays > 0 && c.RecentMCS150ChangeDays <= 30 {
		add("medium", "RECENT_MCS150_CONTACT_CHANGE", 15, fmt.Sprintf("MCS-150 contact or address updated %d days ago; verify out-of-band.", c.RecentMCS150ChangeDays))
	}
	if c.VehicleOOSPct > 22.26 {
		add("medium", "HIGH_VEHICLE_OOS_RATE", 12, fmt.Sprintf("Vehicle OOS rate %.2f%% exceeds 22.26%% national benchmark.", c.VehicleOOSPct))
	}
	if c.DriverOOSPct > 6.67 {
		add("medium", "HIGH_DRIVER_OOS_RATE", 10, fmt.Sprintf("Driver OOS rate %.2f%% exceeds 6.67%% national benchmark.", c.DriverOOSPct))
	}

	if score > 100 {
		score = 100
	}

	tier := "LOW"
	approved := true
	switch {
	case score >= 50:
		tier = "DO_NOT_DISPATCH"
		approved = false
	case score >= 30:
		tier = "HIGH"
		approved = false
	case score >= 15:
		tier = "ELEVATED"
		approved = true
	}

	return VettingReport{
		USDOTNumber: c.USDOTNumber,
		RiskScore:   score,
		RiskTier:    tier,
		Approved:    approved,
		Flags:       flags,
	}
}

// Client queries Strong Tower Consulting's free zero-auth FMCSA REST endpoints
// and official USDOT Open Data Socrata endpoints.
type Client struct {
	HTTPClient *http.Client
	BaseURL    string
}

// NewClient constructs a Client with a 15-second timeout.
func NewClient() *Client {
	return &Client{
		HTTPClient: &http.Client{Timeout: 15 * time.Second},
		BaseURL:    "https://strongtoweronline.com",
	}
}

// FetchStateCensus fetches aggregate FMCSA active motor carrier statistics for a
// two-letter state code (e.g. "IA", "TX", "CA") from Strong Tower's open API.
func (cl *Client) FetchStateCensus(ctx context.Context, stateCode string) (map[string]any, error) {
	st := strings.TrimSpace(stateCode)
	if st == "" {
		return nil, errors.New("stateCode is required")
	}
	u := fmt.Sprintf("%s/api/v1/fmcsa-census?state=%s", strings.TrimRight(cl.BaseURL, "/"), url.QueryEscape(st))
	return cl.getJSON(ctx, u)
}

// FetchUSDOTLookup queries Strong Tower's zero-auth USDOT carrier lookup endpoint.
func (cl *Client) FetchUSDOTLookup(ctx context.Context, usdot string) (map[string]any, error) {
	dot := strings.TrimSpace(usdot)
	if dot == "" {
		return nil, errors.New("usdot number is required")
	}
	u := fmt.Sprintf("%s/api/v1/usdot-lookup?dot=%s", strings.TrimRight(cl.BaseURL, "/"), url.QueryEscape(dot))
	return cl.getJSON(ctx, u)
}

func (cl *Client) getJSON(ctx context.Context, targetURL string) (map[string]any, error) {
	hc := cl.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "fmcsa-go/1.0.0 (+https://github.com/stjmelliott/fmcsa-go)")
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected HTTP status %d from %s", resp.StatusCode, targetURL)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}
