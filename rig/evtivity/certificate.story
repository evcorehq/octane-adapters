# The station gets its client certificate from EVtivity, before the stories of a
# run (setup.sh). It is no test: it has a certificate signing request for the key
# in /tls/station.key.

Meta
    Name:        Client certificate of the station
    Id:          rig_evtivity_certificate
    Spec-Ref:    OCPP 2.0.1 Part 2 -A02
    Tags:        ocpp2.0.1, security
    Stations:    1
    Timeout:     60s

Background
    Given the CSMS is reachable

Scenario: EVtivity gives the station its certificate
    When  station "CP01" connects to the CSMS
    Then  the OCPP-J handshake completes within 5 seconds

    When  station "CP01" sends BootNotification
          {"reason": "PowerUp", "chargingStation": {"model": "OCTANE", "vendorName": "EVCore"}}
    Then  the CSMS answers {"status": "Accepted", "currentTime": "<now>", "interval": "<any>"} within 30 seconds

    When  station "CP01" sends SignCertificate
          {"csr": "@csr@", "certificateType": "ChargingStationCertificate"}
    Then  the CSMS answers {"status": "Accepted"} within 10 seconds

    When  the CSMS sends CertificateSigned
          {"certificateChain": "<any>"} to station "CP01" within 40 seconds
    Then  station "CP01" answers CertificateSigned {"status": "Accepted"}

    When  wait 1 second

Teardown
    Disconnect station "CP01"
