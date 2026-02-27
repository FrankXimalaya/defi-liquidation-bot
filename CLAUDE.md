# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

DeFi liquidation bot written in **Go** that monitors Aave V3 lending positions on Ethereum and executes profitable liquidations. Connects to Ethereum nodes via RPC (Infura/Alchemy), subscribes to real-time price feeds via WebSocket, and stores position data in PostgreSQL.

## Tech Stack

- **Language:** Go (module-based)
- **Blockchain:** Ethereum RPC + WebSocket (go-ethereum / ethclient)
- **Protocol:** Aave V3 (Pool contract, Oracle, getUserAccountData)
- **Database:** PostgreSQL
- **Target networks:** Sepolia (testnet), Ethereum mainnet

## Architecture

```
cmd/bot/main.go          — Entry point, wires all components
internal/
  chain/                  — Ethereum RPC/WS client wrapper
  aave/                   — Aave V3 contract bindings and position parsing
  monitor/                — Real-time health factor monitoring, threshold alerts
  liquidator/             — Liquidation tx construction, gas optimization, profit calc
  store/                  — PostgreSQL persistence (positions, tx history)
configs/                  — Environment-specific configuration
```

**Data flow:** chain/ reads on-chain state → aave/ parses positions → monitor/ tracks health factors via price feeds → liquidator/ executes when profitable → store/ persists everything.

## Build & Run Commands

```bash
# Initialize module (first time)
go mod init github.com/frank/defi-liquidation-bot

# Build
go build -o bot ./cmd/bot

# Run
./bot

# Run directly
go run ./cmd/bot

# Run tests
go test ./...

# Run single package tests
go test ./internal/aave/...

# Run with verbose output
go test -v ./internal/monitor/...

# Lint (if golangci-lint installed)
golangci-lint run ./...

# Generate ABI bindings (if using abigen)
abigen --abi=abi/AavePool.json --pkg=aave --out=internal/aave/pool_binding.go
```

## Key Domain Concepts

- **Health Factor:** Ratio of collateral value to borrowed value. Position is liquidatable when health factor < 1.0
- **Liquidation:** Repaying part of a borrower's debt to receive their collateral at a discount (liquidation bonus)
- **getUserAccountData:** Aave V3 function returning a user's total collateral, total debt, available borrows, liquidation threshold, LTV, and health factor
- **Gas optimization:** Liquidation is only profitable if revenue (liquidation bonus) exceeds gas cost

## Development Approach

- This is a Go project — follow standard Go project layout conventions
- Use `internal/` to keep packages non-importable from outside
- Each package should have clear responsibilities and minimal coupling
- Smart contract interactions use go-ethereum's ethclient and generated ABI bindings
- Configuration via environment variables or config files in `configs/`
- All blockchain amounts are `*big.Int` — never use float for token math
