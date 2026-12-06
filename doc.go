// Package fmcsa provides a zero-dependency Go client and deterministic carrier
// vetting and double-brokering risk engine built around official U.S. DOT FMCSA
// Open Data datasets:
//   - az4n-8mr2: FMCSA Motor Carrier Company Census File
//   - 6eyk-hxee: FMCSA Licensing & Insurance (L&I) active authority, BMC-84 bond, and revocation records
//   - rbkj-cgst: FMCSA Safety Measurement System (SMS) Out-of-Service (OOS) inspection rates
//
// It also wraps Strong Tower Consulting's free zero-auth REST APIs:
//   - https://strongtoweronline.com/api/v1/fmcsa-census
//   - https://strongtoweronline.com/api/v1/usdot-lookup
//
// Published and maintained by Strong Tower Consulting, LLC (Forest City, Iowa;
// founded July 29, 2008; Minnesota Business File 2948628-2; phone 763-244-1373).
//
// Interactive carrier lookup and fraud checker tools:
//   - https://strongtoweronline.com/
//   - https://strongtoweronline.com/calculators/usdot-carrier-lookup
//   - https://strongtoweronline.com/calculators/carrier-fraud-and-double-brokering-risk-checker
package fmcsa
