package regattacentral

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

// The read methods return raw JSON until the model is confirmed (see model.go).
// Paths follow api.regattacentral.com/v4/apiV4.jsp. A "" regattaID / eventID
// falls back to Config.RegattaID; an unset regatta id is ErrNoRegattaID.

// Token returns a currently-valid access token, acquiring or refreshing one if
// needed. It is exposed mainly for diagnostics (cmd/rcprobe) - normal callers
// use the API methods, which manage the token themselves.
func (c *Client) Token(ctx context.Context) (string, error) {
	return c.token.token(ctx)
}

// Bulk fetches the entire regatta - events, entries, athletes, organizations -
// in one response. Requires staff access. There is no incremental variant.
func (c *Client) Bulk(ctx context.Context, regattaID string) (json.RawMessage, error) {
	return c.getRaw(ctx, regattaID, "", "bulk")
}

// Events lists the events configured for the regatta.
func (c *Client) Events(ctx context.Context, regattaID string) (json.RawMessage, error) {
	return c.getRaw(ctx, regattaID, "", "events")
}

// EventEntries lists the entries in one event.
func (c *Client) EventEntries(ctx context.Context, regattaID, eventID string) (json.RawMessage, error) {
	return c.getRaw(ctx, regattaID, "", "events", eventID, "entries")
}

// EventLanes returns the lane draw / bow numbers for one event.
func (c *Client) EventLanes(ctx context.Context, regattaID, eventID string) (json.RawMessage, error) {
	return c.getRaw(ctx, regattaID, "", "events", eventID, "lanes")
}

// EventRaces lists the races for one event.
func (c *Client) EventRaces(ctx context.Context, regattaID, eventID string) (json.RawMessage, error) {
	return c.getRaw(ctx, regattaID, "", "events", eventID, "races")
}

// EventResults returns races, lanes and results for one event.
func (c *Client) EventResults(ctx context.Context, regattaID, eventID string) (json.RawMessage, error) {
	return c.getRaw(ctx, regattaID, "", "events", eventID, "results")
}

// ActiveRaces returns the events whose races are currently "In Progress".
func (c *Client) ActiveRaces(ctx context.Context, regattaID string) (json.RawMessage, error) {
	return c.getRaw(ctx, regattaID, "active", "races")
}

// Organizations lists the clubs / teams participating in the regatta.
func (c *Client) Organizations(ctx context.Context, regattaID string) (json.RawMessage, error) {
	return c.getRaw(ctx, regattaID, "", "organizations")
}

// OrganizationParticipants lists one organization's participants in the
// regatta - the bulk download's "organization.participants" link. Read to
// find out whether RC reports each participant's waiver status here; the
// response may carry personal details, so captures stay git-ignored.
func (c *Client) OrganizationParticipants(ctx context.Context, regattaID, orgID string) (json.RawMessage, error) {
	return c.getRaw(ctx, regattaID, "", "organizations", orgID, "participants")
}

// RegattaParticipants lists the regatta's participants, if RC serves the
// collection (the per-participant links suggest it might).
func (c *Client) RegattaParticipants(ctx context.Context, regattaID string) (json.RawMessage, error) {
	return c.getRaw(ctx, regattaID, "", "participants")
}

// RegattaParticipant reads one participant in the regatta - the "self" link
// of each organization participant. Read to find out whether RC reports the
// participant's waiver status here. May carry personal details.
func (c *Client) RegattaParticipant(ctx context.Context, regattaID, participantID string) (json.RawMessage, error) {
	return c.getRaw(ctx, regattaID, "", "participants", participantID)
}

// SearchOrganizations does a partial-name lookup across the RegattaCentral
// organization database (not scoped to a regatta).
func (c *Client) SearchOrganizations(ctx context.Context, name string) (json.RawMessage, error) {
	var out json.RawMessage
	err := c.do(ctx, http.MethodGet, "organizations", url.Values{"name": {name}}.Encode(), nil, &out)
	return out, err
}

// SearchParticipants does an exact-last-name + birthdate lookup across the
// RegattaCentral athlete database. birthdate must be "yyyy-mm-dd".
func (c *Client) SearchParticipants(ctx context.Context, lastname, birthdate string) (json.RawMessage, error) {
	var out json.RawMessage
	q := url.Values{"lastname": {lastname}, "birthdate": {birthdate}}.Encode()
	err := c.do(ctx, http.MethodGet, "participants", q, nil, &out)
	return out, err
}

// Upload PUTs a combined body to /regattas/{id}/upload. It validates the
// lanes-before-results rule first (pass assumeLanesUploaded when the draw was
// sent in an earlier call).
func (c *Client) Upload(ctx context.Context, regattaID string, req *UploadRequest, assumeLanesUploaded bool) error {
	id, err := c.regattaID(regattaID)
	if err != nil {
		return err
	}
	if err := req.Validate(assumeLanesUploaded); err != nil {
		return err
	}
	return c.do(ctx, http.MethodPut, "regattas/"+url.PathEscape(id)+"/upload", "", req, nil)
}

// getRaw resolves the regatta id, joins "regattas/{id}/<segs...>" and GETs it.
func (c *Client) getRaw(ctx context.Context, regattaID, rawQuery string, segs ...string) (json.RawMessage, error) {
	id, err := c.regattaID(regattaID)
	if err != nil {
		return nil, err
	}
	parts := make([]string, 0, len(segs)+2)
	parts = append(parts, "regattas", url.PathEscape(id))
	for _, s := range segs {
		parts = append(parts, url.PathEscape(strings.TrimSpace(s)))
	}
	var out json.RawMessage
	if err := c.do(ctx, http.MethodGet, strings.Join(parts, "/"), rawQuery, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}
