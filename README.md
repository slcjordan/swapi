Testing HTTP Clients
---

This is an example single endpoint to demonstrate how to test http clients.

# Background
Touch on table-driven tests and functional options

# This approach
1. Use gomock to generate decoders, retry policy and round trippers
2. gomock.Matcher wrapper to validate requests
3. Use functional parameters to tweak expect calls

# Retry example using composable pieces
