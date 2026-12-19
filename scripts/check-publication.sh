#!/usr/bin/env bash
# Never send matched content, filenames or scanner diagnostics to Actions logs.
set -eu
if ! gitleaks dir --redact=100 --no-banner --ignore-gitleaks-allow . >/dev/null 2>&1; then
  echo "Secret scan failed. Run Gitleaks locally to inspect findings or tool errors." >&2
  exit 1
fi
if ! gitleaks git --log-opts=HEAD --redact=100 --no-banner --ignore-gitleaks-allow . >/dev/null 2>&1; then
  echo "History scan failed. Run Gitleaks locally with redaction." >&2
  exit 1
fi
if ! python3 scripts/check-paths.py --history 2>/dev/null; then
  echo "Publication check failed. Run python3 scripts/check-paths.py locally." >&2
  exit 1
fi
