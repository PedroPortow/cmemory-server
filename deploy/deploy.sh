#!/bin/sh

# roda a cada push do GH
set -e
cd ~/app/server
docker build -t tcc-sandbox:dev .
docker exec redis redis-cli flushdb
sudo systemctl restart tcc-server
docker image prune -f
