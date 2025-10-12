#!/bin/bash
cd /Users/sajib/workspace/go/src/smartvpn
export SMARTVPN_ENABLE_DNS=1
sudo -E go run cmd/smartvpn/main.go