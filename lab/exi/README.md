# Recorded responses for an EV

These files hold ISO 15118 messages in EXI, the binary form that an EV reads. The
contract provider of the lab answers with them.

| File | Message | eMAID |
| --- | --- | --- |
| `installation-response-2.exi` | CertificateInstallationRes, ISO 15118-2 | DEEVCC00000001C |
| `update-response-2.exi` | CertificateUpdateRes, ISO 15118-2 | DEEVCC00000001C |
| `installation-response-20-1.exi` | CertificateInstallationRes, ISO 15118-20 | DEEVCC00000001C |
| `installation-response-20-2.exi` | The same, for the second contract | DEEVCC000000029 |
| `installation-response-20-3.exi` | The same, for the third contract | DEEVCC00000003E |

Each message is valid for its XML schema. EXIficient encoded it, with the
schema and the default options, as ISO 15118 asks. The schemas belong to ISO and
are not in this repository.

An EV cannot use the contracts: the messages have no signature, and the
encrypted private keys are random bytes. The certificates are test data, and
their private keys are deleted.
