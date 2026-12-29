package eveys

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/evcorehq/octaneadapters/control"
)

// The names of the API that more than one command has.
const (
	connectorID   = "connector_id"
	idTag         = "id_tag"
	location      = "location"
	requestID     = "request_id"
	retries       = "retries"
	retryInterval = "retry_interval"
	certificate   = "certificate_type"
	message       = "requested_message"
)

// none is the length of a name before its first letter.
const none = 0

// command is a command of the REST API.
type command struct {
	// renamed has the fields whose name is not the one of OCPP in snake case.
	renamed map[string]string
	// name is the last part of the path.
	name string
	// moved is the object of the payload whose fields the API has at the top.
	moved string
	// required are the fields that the API needs or stores as they are.
	required []string
	// optional are the fields that the API drops when they are 0 or empty.
	optional []string
}

// commands returns the command for each action that the gateway can send.
func commands() map[string]command {
	all := map[string]command{
		"CancelReservation": plain("cancel-reservation", "reservation_id"),
		"ChangeAvailability": plain(
			"change-availability",
			connectorID,
			"type",
		),
		"ChangeConfiguration": plain("change-configuration", "key", "value"),
		"ClearCache":          plain("clear-cache"),
		"DataTransfer": {
			name: "data-transfer", moved: "", renamed: nil,
			required: []string{"vendor_id"},
			optional: []string{"message_id", "data"},
		},
		"ExtendedTriggerMessage": {
			name: "extended-trigger-message", moved: "", renamed: nil,
			required: []string{message}, optional: []string{connectorID},
		},
		"GetConfiguration": {
			name: "get-configuration", moved: "", optional: nil,
			renamed:  map[string]string{"key": "keys"},
			required: []string{"keys"},
		},
		"GetLocalListVersion": plain("get-local-list-version"),
		"RemoteStartTransaction": {
			name: "remote-start", moved: "", renamed: nil,
			required: []string{idTag}, optional: []string{connectorID},
		},
		"RemoteStopTransaction": plain("remote-stop", "transaction_id"),
		"ReserveNow": plain("reserve-now", connectorID, idTag, "expiry_date",
			"parent_id_tag", "reservation_id"),
		"Reset": plain("reset", "type"),
		"SendLocalList": plain("send-local-list",
			"list_version", "update_type", "local_authorization_list"),
		"TriggerMessage": {
			name: "trigger-message", moved: "", renamed: nil,
			required: []string{message}, optional: []string{connectorID},
		},
		"UnlockConnector": plain("unlock-connector", connectorID),
	}

	maps.Copy(all, charging())
	maps.Copy(all, certificates())
	maps.Copy(all, transfers())

	return all
}

// charging returns the commands of smart charging.
func charging() map[string]command {
	return map[string]command{
		"ClearChargingProfile": {
			name: "clear-charging-profile", moved: "", required: nil,
			renamed: map[string]string{
				"id":                       "charging_profile_id",
				"charging_profile_purpose": "purpose",
			},
			optional: []string{
				"charging_profile_id", connectorID, "purpose", "stack_level",
			},
		},
		"GetCompositeSchedule": plain("get-composite-schedule",
			connectorID, "duration", "charging_rate_unit"),
		"SetChargingProfile": {
			name: "set-charging-profile", moved: "",
			renamed: map[string]string{
				"cs_charging_profiles": "charging_profile",
			},
			required: []string{connectorID, "charging_profile"}, optional: nil,
		},
	}
}

// certificates returns the commands for the certificates of a station.
func certificates() map[string]command {
	return map[string]command{
		"CertificateSigned": plain("certificate-signed", "certificate_chain"),
		"GetInstalledCertificateIds": plain(
			"get-installed-certificate-ids", certificate),
		"InstallCertificate": {
			name: "install-certificate", moved: "",
			renamed:  map[string]string{"certificate": "pem"},
			required: []string{certificate, "pem"}, optional: nil,
		},
	}
}

// transfers returns the commands that make the station load a file up or down.
func transfers() map[string]command {
	repeat := []string{retries, retryInterval}

	return map[string]command{
		"GetDiagnostics": {
			name: "get-diagnostics", moved: "", renamed: nil,
			required: []string{location, "start_time", "stop_time"},
			optional: repeat,
		},
		"GetLog": {
			name: "get-log", moved: "log",
			renamed: map[string]string{"remote_location": location},
			required: []string{
				"log_type", requestID, location, "oldest_timestamp",
				"latest_timestamp",
			},
			optional: repeat,
		},
		"SignedUpdateFirmware": {
			name: "signed-update-firmware", moved: "firmware", renamed: nil,
			required: []string{
				requestID, location, "retrieve_date_time",
				"install_date_time", "signing_certificate", "signature",
			},
			optional: repeat,
		},
		"UpdateFirmware": {
			name: "update-firmware", moved: "", renamed: nil,
			required: []string{location, "retrieve_date"}, optional: repeat,
		},
	}
}

// plain returns a command with only required fields.
func plain(name string, required ...string) command {
	return command{
		name: name, required: required, moved: "", renamed: nil,
		optional: nil,
	}
}

// commandCall returns the name and the body of the API call for an action.
func commandCall(
	action string,
	payload json.RawMessage,
) (string, map[string]any, error) {
	call, ok := commands()[action]
	if !ok {
		return "", nil, fmt.Errorf("%w: the gateway cannot send %s",
			control.ErrNotSupported, action)
	}

	var sent map[string]any

	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.UseNumber()

	err := decoder.Decode(&sent)
	if err != nil {
		return "", nil, fmt.Errorf("decode the payload of %s: %w", action, err)
	}

	body := map[string]any{}

	for field, value := range call.flat(sent) {
		if !call.takes(field, value) {
			return "", nil, fmt.Errorf(
				"%w: the gateway cannot send %s with %s = %v",
				control.ErrNotSupported, action, field, value)
		}

		body[field] = value
	}

	return call.name, body, nil
}

// flat returns the payload with the names and the form of the API.
func (c command) flat(sent map[string]any) map[string]any {
	body := map[string]any{}

	for field, value := range sent {
		inner, ok := value.(map[string]any)
		if ok && field == c.moved {
			for name, one := range inner {
				body[c.rename(name)] = snakeCase(one)
			}

			continue
		}

		body[c.rename(field)] = snakeCase(value)
	}

	return body
}

// rename returns the name of a field in the API.
func (c command) rename(field string) string {
	name := snake(field)

	other, ok := c.renamed[name]
	if ok {
		return other
	}

	return name
}

// takes tells whether the API sends the field on with this value.
func (c command) takes(field string, value any) bool {
	if slices.Contains(c.optional, field) {
		return !isZero(value)
	}

	return slices.Contains(c.required, field)
}

// isZero tells whether the value is an empty text or a zero, such as 0 or -0.
func isZero(value any) bool {
	number, ok := value.(json.Number)
	if !ok {
		return value == ""
	}

	const zero = 0

	parsed, err := number.Float64()

	return err == nil && parsed == zero
}

// snakeCase returns the value with the name of each field in snake case.
func snakeCase(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		renamed := make(map[string]any, len(typed))
		for name, inner := range typed {
			renamed[snake(name)] = snakeCase(inner)
		}

		return renamed
	case []any:
		renamed := make([]any, len(typed))
		for index, inner := range typed {
			renamed[index] = snakeCase(inner)
		}

		return renamed
	default:
		return value
	}
}

// snake returns a name of OCPP in snake case.
func snake(name string) string {
	out := make([]rune, none, len(name))

	for _, char := range name {
		if unicode.IsUpper(char) {
			out = append(out, '_')
		}

		out = append(out, unicode.ToLower(char))
	}

	return string(out)
}
