# Code signing Tricks (prepared, not yet active)

Tricks's Windows installer and `tricks.exe` are **not code-signed yet**,
so Windows SmartScreen warns ("Windows protected your PC") when a
new user runs the installer. The release pipeline is already
prepared to sign both files automatically — it just needs a
certificate. This page explains the options and the exact switch-on
steps, honestly: every option below costs money, and Tricks does not
have a certificate yet.

## What signing buys

- SmartScreen stops warning (immediately with EV / Azure Trusted
  Signing; gradually, as reputation builds, with OV).
- Users can verify the publisher name in the file properties and
  the UAC prompt instead of "Unknown publisher".
- Antivirus false positives become less likely.

Signing does not change what Tricks does; it only proves who built it.

## Options

| Option | Rough cost | SmartScreen | Notes |
| :--- | :--- | :--- | :--- |
| **OV certificate** (Sectigo, DigiCert, SSL.com, …) | ~$200–400/year | Warning fades as downloads build reputation | Since June 2023 OV keys must live on a hardware token or cloud HSM, which makes CI signing awkward unless the CA offers a cloud signing service. |
| **EV certificate** | ~$300–600/year | Immediate reputation | Hardware token required; CI needs the CA's cloud/HSM offering. |
| **Azure Trusted Signing** (Microsoft) | ~$10/month | Immediate reputation | Cloud service designed for CI; identity validation required, and availability/eligibility varies by country and organisation type — check before counting on it. Uses a different signing action than the `.pfx` flow below. |

Prices are ballparks, not quotes; check current CA pricing.

## Switching signing on (certificate file flow)

The release workflow (`.github/workflows/release.yml`) already
contains two signing steps — one for `dist\tricks.exe` before the
installer is compiled, one for the installer itself. Both run
**only** when these repository secrets exist, and log a clear
"skipping code signing" line otherwise:

1. Get a code-signing certificate exported as a `.pfx` file with a
   password (from a CA cloud/HSM service that allows export, or an
   older-style certificate). Never commit the `.pfx` to the repo.
2. Base64-encode it, e.g. in PowerShell:
   `[Convert]::ToBase64String([IO.File]::ReadAllBytes("tricks.pfx"))`
3. In GitHub: **Settings → Secrets and variables → Actions → New
   repository secret**, add:
   - `WINDOWS_CERT_BASE64` — the base64 text from step 2
   - `WINDOWS_CERT_PASSWORD` — the `.pfx` password
4. Run the Release workflow (or push a VERSION bump). The log should
   say `Signed dist\tricks.exe` and `Signed the installer`, and
   `signtool verify /pa` runs inside the workflow so a bad signature
   fails the release instead of shipping.
5. Download the installer and check **Properties → Digital
   Signatures** shows the publisher, then confirm SmartScreen's
   behaviour on a clean machine.

The workflow signs with SHA-256 and an RFC 3161 timestamp
(`http://timestamp.digicert.com`), so signatures stay valid after
the certificate expires.

## Until then

- Download Tricks only from the official
  [releases page](https://github.com/mubasher-chaudhary/Tricks/releases).
- SmartScreen: **More info → Run anyway**.
- Every release includes `SHA256SUMS.txt`; compare the installer's
  hash with `Get-FileHash` in PowerShell if you want proof the file
  matches what CI built.
