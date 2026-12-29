package steve

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/internal/csms"
)

const (
	profilesPage = "/manager/chargingProfiles"
	// formTime is how the forms of SteVe take a time, in UTC.
	formTime = "2006-01-02 15:04"
	// txProfile is the purpose of a profile for one transaction.
	txProfile = "TxProfile"
	// profileKey is the field with the number of a stored profile.
	profileKey = "chargingProfilePk"
	// wrongPayload is the error for a payload that cannot be decoded.
	wrongPayload = "decode the payload: %w"

	// firstOnly is for the first match of a pattern, and rowNumber is the group
	// with the number of a row in SteVe.
	firstOnly = 1
	rowNumber = 1
)

// profileLink matches the link to the details of a profile in the list.
var profileLink = regexp.MustCompile(
	`/manager/chargingProfiles/details/(\d+)`)

// chargingProfile is a ChargingProfile of OCPP 1.6 (section 7.8).
type chargingProfile struct {
	// ID goes nowhere, because SteVe numbers the profiles.
	ID            json.Number      `json:"chargingProfileId"`
	ValidFrom     time.Time        `json:"validFrom"`
	ValidTo       time.Time        `json:"validTo"`
	Purpose       string           `json:"chargingProfilePurpose"`
	Kind          string           `json:"chargingProfileKind"`
	Recurrency    string           `json:"recurrencyKind"`
	StackLevel    json.Number      `json:"stackLevel"`
	TransactionID json.Number      `json:"transactionId"`
	Schedule      chargingSchedule `json:"chargingSchedule"`
}

type chargingSchedule struct {
	Start   time.Time        `json:"startSchedule"`
	Unit    string           `json:"chargingRateUnit"`
	Length  json.Number      `json:"duration"`
	MinRate json.Number      `json:"minChargingRate"`
	Periods []schedulePeriod `json:"chargingSchedulePeriod"`
}

type schedulePeriod struct {
	Start  json.Number `json:"startPeriod"`
	Limit  json.Number `json:"limit"`
	Phases json.Number `json:"numberPhases"`
}

// form returns the fields of the page for a new profile.
//
// SteVe stores the times without seconds. It takes no validity for a TxProfile,
// so an operator of SteVe makes one that starts with its transaction. For the
// others it takes only a validity that starts before the schedule.
func (p chargingProfile) form(description string) url.Values {
	start := p.Schedule.Start.Truncate(time.Minute)
	from, until := p.ValidFrom, p.ValidTo
	kind, recurrency := p.Kind, p.Recurrency

	switch {
	case p.Purpose == txProfile:
		from, until, start = time.Time{}, time.Time{}, time.Time{}
		kind, recurrency = "Relative", ""
	case !from.IsZero() && !start.IsZero() && !from.Before(start):
		from = start.Add(-time.Minute)
	default:
	}

	fields := url.Values{
		"add":                    {"Add"},
		"description":            {description},
		"stackLevel":             {p.StackLevel.String()},
		"chargingProfilePurpose": {constant(p.Purpose)},
		"chargingProfileKind":    {constant(kind)},
		"recurrencyKind":         {constant(recurrency)},
		"validFrom":              {formValue(from)},
		"validTo":                {formValue(until)},
		"durationInSeconds":      {p.Schedule.Length.String()},
		"startSchedule":          {formValue(start)},
		"chargingRateUnit":       {p.Schedule.Unit},
		"minChargingRate":        {p.Schedule.MinRate.String()},
	}

	for index, period := range p.Schedule.Periods {
		name := "schedulePeriods[" + strconv.Itoa(index) + "]."
		fields.Set(name+"startPeriodInSeconds", period.Start.String())
		fields.Set(name+"powerLimit", period.Limit.String())
		fields.Set(name+"numberPhases", period.Phases.String())
	}

	return fields
}

// wordStart matches the start of each word in a name such as TxProfile, but not
// the first one.
var wordStart = regexp.MustCompile(`([a-z])([A-Z])`)

// constant returns the name of a value as the forms take it: TX_PROFILE for
// TxProfile.
func constant(value string) string {
	return strings.ToUpper(wordStart.ReplaceAllString(value, "${1}_${2}"))
}

// formValue returns a time as the forms take it, and "" for no time.
func formValue(value time.Time) string {
	if value.IsZero() {
		return ""
	}

	return value.UTC().Format(formTime)
}

// addProfile stores the profile in SteVe, and returns its number there. SteVe
// sends stored profiles only.
func (t *Target) addProfile(
	ctx context.Context,
	profile chargingProfile,
) (string, error) {
	// SteVe does not tell the number of a new profile, so a description that
	// no other profile has finds it.
	description := "octane " + rand.Text()

	t.mu.Lock()
	defer t.mu.Unlock()

	err := t.submit(ctx, profilesPage+"/add", profilesPage+"/add",
		profile.form(description))
	if err != nil {
		return "", fmt.Errorf("store the charging profile: %w", err)
	}

	list, err := t.page(ctx, profilesPage+"/query?description="+
		url.QueryEscape(description))
	if err != nil {
		return "", fmt.Errorf("find the charging profile: %w", err)
	}

	for _, link := range profileLink.FindAllStringSubmatch(list, firstOnly) {
		return link[rowNumber], nil
	}

	return "", fmt.Errorf("%w: the new charging profile is not in the list",
		control.ErrCSMSRefused)
}

// setProfileBody is the body for SetChargingProfile.
func (t *Target) setProfileBody(
	ctx context.Context,
	payload json.RawMessage,
) (map[string]any, error) {
	var request struct {
		ConnectorID json.Number     `json:"connectorId"`
		Profile     chargingProfile `json:"csChargingProfiles"`
	}

	err := csms.DecodeKnown(payload, &request)
	if err != nil {
		return nil, fmt.Errorf(wrongPayload, err)
	}

	if request.ConnectorID == "" {
		return nil, missing(connectorID)
	}

	number, err := t.addProfile(ctx, request.Profile)
	if err != nil {
		return nil, err
	}

	body := map[string]any{
		connectorID: request.ConnectorID, profileKey: json.Number(number),
	}
	if request.Profile.TransactionID != "" {
		body["transactionId"] = request.Profile.TransactionID
	}

	return body, nil
}

// remoteStartBody is the body for RemoteStartTransaction.
func (t *Target) remoteStartBody(
	ctx context.Context,
	payload json.RawMessage,
) (map[string]any, error) {
	var request struct {
		Profile     *chargingProfile `json:"chargingProfile"`
		IDTag       string           `json:"idTag"`
		ConnectorID json.Number      `json:"connectorId"`
	}

	err := csms.DecodeKnown(payload, &request)
	if err != nil {
		return nil, fmt.Errorf(wrongPayload, err)
	}

	body := map[string]any{idTag: request.IDTag}
	if request.ConnectorID != "" {
		body[connectorID] = request.ConnectorID
	}

	if request.Profile == nil {
		return body, nil
	}

	if request.Profile.TransactionID != "" {
		return nil, fmt.Errorf("%w: SteVe starts no transaction with the "+
			"transactionId of its profile", control.ErrNotSupported)
	}

	number, err := t.addProfile(ctx, *request.Profile)
	if err != nil {
		return nil, err
	}

	body[profileKey] = json.Number(number)

	return body, nil
}

// certificateRequest is a DeleteCertificate of the security extension.
type certificateRequest struct {
	Hash certificateHash `json:"certificateHashData"`
}

type certificateHash struct {
	Algorithm  string `json:"hashAlgorithm"`
	IssuerName string `json:"issuerNameHash"`
	IssuerKey  string `json:"issuerKeyHash"`
	Serial     string `json:"serialNumber"`
}

// installedRow matches the certificate with the hashes in the list of the
// installed ones, and its number in SteVe.
func installedRow(hash certificateHash) *regexp.Regexp {
	const cell = `<td>%s</td>\s*`

	return regexp.MustCompile(fmt.Sprintf(
		"(?s)"+cell+cell+cell+cell+`<td[^>]*>[^<]*</td>\s*<td>\s*`+
			`<form action="[^"]*/delete/(\d+)"`,
		regexp.QuoteMeta(hash.Algorithm), regexp.QuoteMeta(hash.IssuerName),
		regexp.QuoteMeta(hash.IssuerKey), regexp.QuoteMeta(hash.Serial)))
}

// deleteCertificateBody is the body for DeleteCertificate. SteVe has a number
// for each certificate that the station reported.
func (t *Target) deleteCertificateBody(
	ctx context.Context,
	stationID string,
	payload json.RawMessage,
) (map[string]any, error) {
	var wanted certificateRequest

	err := csms.DecodeKnown(payload, &wanted)
	if err != nil {
		return nil, fmt.Errorf(wrongPayload, err)
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	list, err := t.page(ctx, "/manager/certificates/installed?chargeBoxId="+
		url.QueryEscape(stationID))
	if err != nil {
		return nil, fmt.Errorf("list the installed certificates: %w", err)
	}

	for _, row := range installedRow(wanted.Hash).FindAllStringSubmatch(
		list, firstOnly) {
		return map[string]any{
			"installedCertificateId": json.Number(row[rowNumber]),
		}, nil
	}

	return nil, fmt.Errorf("%w: the station did not report this certificate",
		control.ErrCSMSRefused)
}
