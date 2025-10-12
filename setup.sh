#!/bin/bash
set -e

echo "🧠 SmartVPN macOS setup starting..."

# Ensure root
if [ "$EUID" -ne 0 ]; then
  echo "⚠️  Please run with sudo:"
  echo "    sudo ./setup.sh"
  exit 1
fi

# Create resolver directory
echo "📁 Creating /etc/resolver..."
mkdir -p /etc/resolver
chmod 755 /etc/resolver

# Create PF anchor
echo "📄 Creating /etc/pf.anchors/smartvpn..."
if [ ! -f /etc/pf.anchors/smartvpn ]; then
  cat >/etc/pf.anchors/smartvpn <<'EOF'
# SmartVPN PF anchor
# Rules will be updated dynamically by SmartVPN.
pass quick all
EOF
fi
chmod 644 /etc/pf.anchors/smartvpn

# Ensure pf.conf includes SmartVPN anchor
if ! grep -q 'anchor "smartvpn"' /etc/pf.conf; then
  echo "⚙️  Adding SmartVPN anchor to /etc/pf.conf..."
  {
    echo ''
    echo '# SmartVPN anchors'
    echo 'anchor "smartvpn"'
    echo 'load anchor "smartvpn" from "/etc/pf.anchors/smartvpn"'
  } >>/etc/pf.conf
else
  echo "✅ SmartVPN anchor already present in /etc/pf.conf"
fi

# Validate PF syntax
echo "🔍 Checking pf.conf syntax..."
pfctl -nf /etc/pf.conf

# Enable PF if not already
echo "🚀 Enabling PF..."
pfctl -E || true

# Reload PF rules
echo "♻️  Reloading PF rules..."
pfctl -f /etc/pf.conf

echo "✅ SmartVPN setup complete!"
