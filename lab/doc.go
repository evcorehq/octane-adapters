// Package lab plays the parties that a CSMS or a station talks to in some
// Octane stories, next to each other:
//
//   - The e-mobility service provider of ISO 15118. [NewContracts] makes two
//     contract certificates below a V2G root, one valid and one revoked.
//     [Contracts.Responder] is their OCSP responder (use cases C07 and M06 of
//     OCPP 2.x), and [Contracts.Requests] tells what it was asked.
//   - The contract certificate provider. [Contracts.Provider] has the HTTP API
//     that a CSMS calls for the certificates of ISO 15118 (use cases A02, M01
//     and M02 of OCPP 2.x).
//   - A log server. [NewLogServer] takes the files that a station uploads, only
//     with the user and the password that it expects (use case N01).
//   - The service that checks VAT numbers. [VATNumbers] answers like VIES of
//     the European Commission (use case C18 of OCPP 2.1).
//
// [Contracts.Values] and [LogValues] give Octane the values that change with
// each run: Octane takes them with its flag --values-file.
//
// It protects nothing, and is for tests only.
package lab
