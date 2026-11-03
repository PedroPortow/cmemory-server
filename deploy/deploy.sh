#!/bin/sh

# roda a cada push do GH
set -e
cd ~/app/server
docker build -t tcc-sandbox:dev .
sudo systemctl restart tcc-server
docker image prune -f
