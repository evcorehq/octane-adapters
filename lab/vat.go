package lab

import (
	"encoding/json"
	"net/http"
)

// VATPath is the path of VIES, the service of the European Commission that
// checks VAT numbers.
const VATPath = "/taxation_customs/vies/rest-api/check-vat-number"

// The one VAT number that [VATNumbers] knows. It is the example number of
// Germany, and belongs to nobody.
const (
	vatCountry = "DE"
	vatNumber  = "123456789"
)

// vatRequest is a VAT number, with its country code apart.
type vatRequest struct {
	CountryCode string `json:"countryCode"`
	VATNumber   string `json:"vatNumber"`
}

// vatAnswer says whether the number is valid, and whose it is.
type vatAnswer struct {
	vatRequest

	Name    string `json:"name"`
	Address string `json:"address"`
	Valid   bool   `json:"valid"`
}

// VATNumbers returns a server that answers POST [VATPath] like VIES. It knows
// one number, DE123456789 (use case C18 of OCPP 2.1). A CSMS that asks VIES can
// then run the story without the Internet, and without the number of a real
// company.
func VATNumbers() http.Handler {
	return http.HandlerFunc(func(
		writer http.ResponseWriter, request *http.Request,
	) {
		var asked vatRequest

		err := json.NewDecoder(http.MaxBytesReader(
			writer, request.Body, maxRequestBytes)).Decode(&asked)
		if err != nil {
			http.Error(writer, "read the VAT number", http.StatusBadRequest)

			return
		}

		answer := vatAnswer{
			vatRequest: asked, Name: "---", Address: "---", Valid: false,
		}
		if asked.CountryCode == vatCountry && asked.VATNumber == vatNumber {
			answer.Valid = true
			answer.Name = "Example GmbH"
			answer.Address = "Example Street 1\n10115 Berlin"
		}

		writer.Header().Set(headerType, typeJSON)
		_ = json.NewEncoder(writer).Encode(answer)
	})
}
