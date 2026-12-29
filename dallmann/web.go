package dallmann

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	// signInPath is the page that OCPP.Core redirects to without a session.
	signInPath = "/Account/Login"
	// errorPath is the page that OCPP.Core redirects to after a failure.
	errorPath = "/Home/Error"
	// newRow is the id that the page of a new station or tag has.
	newRow = "@"
	// maxAnswerBytes bounds how much of an answer the adapter reads.
	maxAnswerBytes = 1 << 22
)

var (
	// formToken matches the hidden field that each form of OCPP.Core has.
	formToken = regexp.MustCompile(
		`name="__RequestVerificationToken" type="hidden" value="([^"]+)"`)
	// errorBlock matches what a page says about a form that it refused.
	errorBlock = regexp.MustCompile(
		`(?s)<div class="[^"]*text-danger[^"]*"[^>]*>(.*?)</div>`)
	htmlTag = regexp.MustCompile(`<[^>]*>`)
	// inputTag matches an input field, and inputValue its value.
	inputTag   = regexp.MustCompile(`<input[^>]*>`)
	inputValue = regexp.MustCompile(`value="([^"]*)"`)
)

// all is the count of a search for each match, and none is an empty length.
const (
	all  = -1
	none = 0
)

// errSignedOut means that OCPP.Core asks for a sign-in.
var errSignedOut = fmt.Errorf("%w: OCPP.Core asks for a sign-in",
	control.ErrCSMSRefused)

// form is the page that stores one kind of row.
type form struct {
	// path is the address of the page, before the id of the row.
	path string
	// idField is the field with the id of the row.
	idField string
}

// stored returns the id that the page shows, or an empty text when the page
// shows no row. OCPP.Core takes upper and lower case letters as the same here.
func (f form) stored(page string) string {
	for _, input := range inputTag.FindAllString(page, all) {
		if !strings.Contains(input, `name="`+f.idField+`"`) {
			continue
		}

		for _, value := range inputValue.FindStringSubmatch(input) {
			input = value
		}

		return html.UnescapeString(input)
	}

	return ""
}

// find returns the page of the row, or an empty text when OCPP.Core does not
// have the row.
func (t *Target) find(
	ctx context.Context,
	rows form,
	row string,
) (string, error) {
	page, err := t.page(ctx, rows.path+url.PathEscape(row))
	if err != nil {
		return "", err
	}

	switch found := rows.stored(page); found {
	case row:
		return page, nil
	case "":
		return "", nil
	default:
		return "", fmt.Errorf("%w: OCPP.Core has %q, and takes it as the same "+
			"id as %q", control.ErrCSMSRefused, found, row)
	}
}

// checkRow returns an error for an id that has no page of its own.
func checkRow(row string) error {
	if strings.Contains(row, slash) || row == newRow {
		return fmt.Errorf("%w: OCPP.Core takes no id with a slash, and none "+
			"that is %q", control.ErrNotSupported, newRow)
	}

	return nil
}

// again does a step with the web pages once more when the session ended
// between its requests. The second try signs in first.
func again(step func() error) error {
	err := step()
	if errors.Is(err, errSignedOut) {
		return step()
	}

	return err
}

// store creates the row, or replaces the one with the same id.
func (t *Target) store(
	ctx context.Context,
	rows form,
	row string,
	fields url.Values,
) error {
	page, err := t.find(ctx, rows, row)
	if err != nil {
		return err
	}

	address := rows.path + url.PathEscape(row)

	if page == "" {
		address = rows.path + newRow

		page, err = t.page(ctx, address)
		if err != nil {
			return err
		}
	}

	fields.Set(rows.idField, row)

	return t.post(ctx, address, page, fields)
}

// remove deletes the row, when OCPP.Core has it.
func (t *Target) remove(
	ctx context.Context,
	rows form,
	row string,
	fields url.Values,
) error {
	page, err := t.find(ctx, rows, row)
	if page == "" || err != nil {
		return err
	}

	fields.Set(rows.idField, row)
	fields.Set("action", "Delete")

	return t.post(ctx, rows.path+url.PathEscape(row), page, fields)
}

// page returns the HTML of a page. It signs in first when it has to.
func (t *Target) page(ctx context.Context, path string) (string, error) {
	text, err := t.get(ctx, path)
	if !errors.Is(err, errSignedOut) {
		return text, err
	}

	err = t.signIn(ctx)
	if err != nil {
		return "", err
	}

	return t.get(ctx, path)
}

// signIn starts a session. The cookie jar of the client keeps it.
func (t *Target) signIn(ctx context.Context) error {
	text, err := t.get(ctx, signInPath)
	if err != nil {
		return err
	}

	err = t.post(ctx, signInPath, text, url.Values{
		"Username": {t.cfg.User}, "Password": {t.cfg.Password},
	})
	if err != nil {
		return fmt.Errorf("sign in to OCPP.Core: %w", err)
	}

	return nil
}

func (t *Target) get(ctx context.Context, path string) (string, error) {
	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, t.cfg.ManagementURL+path, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("build the request: %w", err)
	}

	got, err := send(t.browser, req)

	switch {
	case err != nil:
		return "", err
	case strings.Contains(got.location, signInPath):
		return "", errSignedOut
	case got.status != http.StatusOK:
		return "", fmt.Errorf("%w: page %s: HTTP %d",
			control.ErrCSMSRefused, path, got.status)
	default:
		return got.body, nil
	}
}

// post sends the fields with the token of the page that holds the form.
// OCPP.Core answers a form that it takes with a redirect, and another one with
// a page that says what is wrong.
func (t *Target) post(
	ctx context.Context,
	path, page string,
	fields url.Values,
) error {
	for _, token := range formToken.FindStringSubmatch(page) {
		fields.Set("__RequestVerificationToken", token)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		t.cfg.ManagementURL+path, strings.NewReader(fields.Encode()))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	got, err := send(t.browser, req)

	switch {
	case err != nil:
		return err
	case strings.Contains(got.location, signInPath):
		return errSignedOut
	case got.status != http.StatusFound,
		strings.Contains(got.location, errorPath):
		return fmt.Errorf("%w: page %s: HTTP %d: %s",
			control.ErrCSMSRefused, path, got.status, pageError(got.body))
	default:
		return nil
	}
}

// pageError returns the texts of the errors on a page.
func pageError(page string) string {
	blocks := errorBlock.FindAllString(page, all)
	texts := make([]string, none, len(blocks))

	for _, block := range blocks {
		text := html.UnescapeString(htmlTag.ReplaceAllString(block, " "))
		texts = append(texts, strings.Fields(text)...)
	}

	return strings.Join(texts, " ")
}

// answer is an answer of OCPP.Core.
type answer struct {
	body     string
	location string
	status   int
}

// send sends the request, and reads the whole answer.
func send(client *http.Client, req *http.Request) (answer, error) {
	resp, err := client.Do(req)
	if err != nil {
		return answer{}, fmt.Errorf("%w: %w", control.ErrCSMSUnavailable, err)
	}
	defer resp.Body.Close() //nolint:errcheck // the answer is read by then

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
	if err != nil {
		return answer{}, fmt.Errorf("%w: read the answer: %w",
			control.ErrCSMSUnavailable, err)
	}

	return answer{
		body: string(body), location: resp.Header.Get("Location"),
		status: resp.StatusCode,
	}, nil
}
