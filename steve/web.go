package steve

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/evcorehq/octaneadapters/control"
)

// signInPath is the page that SteVe redirects to without a session.
const signInPath = "/manager/signin"

var (
	// csrfToken matches the hidden field that each form of SteVe has.
	csrfToken = regexp.MustCompile(`name="_csrf" value="([^"]+)"`)
	// errorBlock matches what a page says about a form that SteVe refused.
	errorBlock = regexp.MustCompile(`(?s)<div class="error">(.*?)</div>`)
	htmlTag    = regexp.MustCompile(`<[^>]*>`)
)

// errSignedOut means that SteVe asks for a sign-in.
var errSignedOut = errors.New("SteVe asks for a sign-in")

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
		"username": {t.cfg.User}, "password": {t.cfg.Password},
	})
	if err != nil {
		return fmt.Errorf("sign in to SteVe: %w", err)
	}

	return nil
}

// submit sends a form of the page.
func (t *Target) submit(
	ctx context.Context,
	page, action string,
	fields url.Values,
) error {
	text, err := t.page(ctx, page)
	if err != nil {
		return err
	}

	return t.post(ctx, action, text, fields)
}

func (t *Target) get(ctx context.Context, path string) (string, error) {
	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, t.cfg.URL+path, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("build the request: %w", err)
	}

	got, err := send(t.browser, req)

	switch {
	case err != nil:
		return "", err
	case got.asksSignIn():
		return "", fmt.Errorf("%w: %w", control.ErrCSMSRefused, errSignedOut)
	case got.status != http.StatusOK:
		return "", fmt.Errorf("%w: page %s: HTTP %d",
			control.ErrCSMSRefused, path, got.status)
	default:
		return got.body, nil
	}
}

// post sends the fields with the token of the page that holds the form. SteVe
// answers a form that it takes with a redirect, and another one with a page
// that says what is wrong.
func (t *Target) post(
	ctx context.Context,
	path, page string,
	fields url.Values,
) error {
	for _, token := range csrfToken.FindStringSubmatch(page) {
		fields.Set("_csrf", token)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		t.cfg.URL+path, strings.NewReader(fields.Encode()))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	got, err := send(t.browser, req)

	switch {
	case err != nil:
		return err
	case got.asksSignIn():
		return fmt.Errorf("%w: %w", control.ErrCSMSRefused, errSignedOut)
	case got.status != http.StatusFound:
		return fmt.Errorf("%w: page %s: HTTP %d: %s",
			control.ErrCSMSRefused, path, got.status, pageError(got.body))
	default:
		return nil
	}
}

// asksSignIn reports whether the answer sends the browser to the sign-in page.
func (a answer) asksSignIn() bool {
	return strings.Contains(a.location, signInPath)
}

// pageError returns the text of the error on a page.
func pageError(page string) string {
	block := htmlTag.ReplaceAllString(errorBlock.FindString(page), " ")

	return strings.Join(strings.Fields(html.UnescapeString(block)), " ")
}
