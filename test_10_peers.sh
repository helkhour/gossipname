#!/bin/bash

# Script to test NameCoin with 10 peers
# This script demonstrates the full domain registration workflow

echo "=========================================="
echo "NameCoin 10-Peer Network Test"
echo "=========================================="
echo ""
echo "This script will guide you through testing domain registration"
echo "with 10 peers in the network."
echo ""
echo "Steps:"
echo "1. Create 10 peers"
echo "2. Connect them in a ring topology"
echo "3. Mine initial blocks for balances"
echo "4. Register a domain (name_new)"
echo "5. Wait for commitment delay (10 blocks)"
echo "6. Complete registration (name_firstupdate)"
echo "7. Update domain (name_update)"
echo ""
echo "Press Enter to start the interactive CLI..."
read

# Start the CLI
./namecoin-cli


