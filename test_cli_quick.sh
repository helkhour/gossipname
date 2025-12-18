#!/bin/bash

# Quick test of the CLI - run the automated demo
echo "Testing NameCoin CLI with automated demo..."
echo ""

# Run the quick demo (option 13), then exit (option 0)
(echo "13"; sleep 60; echo "0") | timeout 90 ./namecoin-cli 2>&1

echo ""
echo "Test complete!"




