#!/bin/sh
set -e
cd "$(dirname "$0")"
command -v docker >/dev/null || curl -fsSL https://get.docker.com | sh
usermod -aG docker porto
docker start redis 2>/dev/null || docker run -d --name redis --restart unless-stopped \
  -p 127.0.0.1:6379:6379 -v redis-data:/data redis:8-alpine \
  redis-server --maxmemory 256mb --maxmemory-policy allkeys-lru --save 60 1
apt-get install -y caddy
apt-get install -y --no-install-recommends cockpit cockpit-pcp
cp Caddyfile /etc/caddy/Caddyfile
cp tcc-server.service /etc/systemd/system/
echo "porto ALL=NOPASSWD: /usr/bin/systemctl restart tcc-server" > /etc/sudoers.d/deploy
ufw allow OpenSSH && ufw allow 80/tcp && ufw allow 443/tcp
systemctl daemon-reload
systemctl enable tcc-server
systemctl reload-or-restart caddy
