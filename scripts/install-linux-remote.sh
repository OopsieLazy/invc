#!/usr/bin/env sh
# Remote bootstrap run on the Arch/Linux host by scripts/deploy-linux-ssh.ps1.
# Installs the already-copied ~/invc-deploy tree, sets a real token if the env
# file still has the placeholder, enables/starts invc.service, verifies health,
# and optionally adds the niri kiosk startup + fullscreen rule.
set -eu
cd "$(dirname "$0")/.."
chmod +x scripts/*.sh
./scripts/install-linux.sh --service

ENV_FILE="$HOME/.config/invc/invc.env"
if [ ! -f "$ENV_FILE" ]; then
  echo "missing $ENV_FILE after installer" >&2
  exit 1
fi

TOKEN=$(sed -n 's/^INVC_TOKEN=//p' "$ENV_FILE" | head -n 1)
case "$TOKEN" in
  ""|REPLACE-WITH-A-LONG-RANDOM-TOKEN|REPLACE-WITH-A-LONG-RANDOM-TOKEN*)
    TOKEN=$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')
    if grep -q '^INVC_TOKEN=' "$ENV_FILE"; then
      sed -i "s|^INVC_TOKEN=.*|INVC_TOKEN=$TOKEN|" "$ENV_FILE"
    else
      printf '\nINVC_TOKEN=%s\n' "$TOKEN" >> "$ENV_FILE"
    fi
    chmod 600 "$ENV_FILE"
    echo "INVC_TOKEN_GENERATED=1"
    ;;
  *)
    echo "INVC_TOKEN_GENERATED=0"
    ;;
esac
echo "INVC_TOKEN=$TOKEN"

systemctl --user daemon-reload
systemctl --user enable invc.service
systemctl --user restart invc.service
if command -v loginctl >/dev/null 2>&1; then
  loginctl enable-linger "$USER" || echo "note: run 'loginctl enable-linger $USER' manually if needed" >&2
fi

healthy=0
i=0
while [ "$i" -lt 30 ]; do
  if command -v curl >/dev/null 2>&1; then
    if curl -fsS -H "X-INVC-Token: $TOKEN" http://127.0.0.1:8139/invc/api/v1/health; then healthy=1; break; fi
  elif command -v wget >/dev/null 2>&1; then
    if wget -q -O - --header="X-INVC-Token: $TOKEN" http://127.0.0.1:8139/invc/api/v1/health; then healthy=1; break; fi
  else
    echo "note: curl/wget not installed; skipping health check" >&2
    healthy=1
    break
  fi
  sleep 1
  i=$((i + 1))
done
if [ "$healthy" != "1" ]; then
  echo "invc.service did not become healthy; recent journal:" >&2
  journalctl --user -u invc.service -n 60 --no-pager >&2 || true
  exit 1
fi
echo
echo "service active: $(systemctl --user is-active invc.service || true)"

# Tailscale Serve gives phones/desktop a trusted HTTPS URL. Only start it when
# there is no existing Serve config so co-hosted apps are never overwritten.
if command -v tailscale >/dev/null 2>&1; then
  serve_status=$(tailscale serve status 2>&1 || true)
  case "$serve_status" in
    *"No serve config"*)
      if tailscale serve --bg 8139 >/dev/null 2>&1; then
        echo "TAILSCALE_SERVE=started (tailnet HTTPS proxies to http://127.0.0.1:8139)"
      else
        echo "note: run 'sudo tailscale serve --bg 8139' to expose the shelf server over HTTPS" >&2
      fi
      ;;
    *)
      echo "note: existing Tailscale Serve config kept; verify it proxies to http://127.0.0.1:8139" >&2
      ;;
  esac
fi

if [ "${INVC_CONFIGURE_NIRI:-0}" = "1" ]; then
  NIRI_DIR="$HOME/.config/niri"
  NIRI_CFG="$NIRI_DIR/config.kdl"
  mkdir -p "$NIRI_DIR"
  if [ -f "$NIRI_CFG" ] && grep -q 'invc-kiosk' "$NIRI_CFG"; then
    echo "NIRI_CONFIG_UPDATED=0 (already has invc-kiosk)"
  else
    printf '\n// INVC kiosk (added by deploy-linux-ssh)\nspawn-at-startup "%s/.local/bin/invc-kiosk"\n\nwindow-rule {\n    match app-id=r#"^invc$"#\n    open-fullscreen true\n}\n' "$HOME" >> "$NIRI_CFG"
    echo "NIRI_CONFIG_UPDATED=1 ($NIRI_CFG)"
  fi
fi

echo "DEPLOY_OK"
