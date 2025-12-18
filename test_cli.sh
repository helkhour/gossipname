#!/bin/bash

# Test the CLI by creating a peer and checking it works
echo "Testing NameCoin CLI..."
echo ""

# Create a simple test: create one peer
echo "1" | timeout 5 ./namecoin-cli 2>&1 | head -20

echo ""
echo "Test complete. If you see 'Created peer' above, the CLI is working!"




