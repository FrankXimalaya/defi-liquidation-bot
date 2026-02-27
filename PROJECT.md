# DeFi Liquidation Bot — Project Brief

**Goal:** Build a bot that monitors DeFi lending positions and executes liquidations for profit.

**Tech:** Go + Ethereum RPC + WebSocket + PostgreSQL

**Scope (4 weeks):**

## Week 1 — Chain Connection
- Connect to ETH node via RPC (use Infura/Alchemy free tier)
- Read Aave V3 contract data (getUserAccountData)
- Parse and store borrower positions

## Week 2 — Monitoring
- Real-time price feeds via WebSocket
- Calculate health factors for all positions
- Alert when position approaches liquidation threshold

## Week 3 — Liquidation Logic
- Build liquidation transaction construction
- Gas price optimization
- Profit calculation (is this liquidation worth executing?)

## Week 4 — Production
- Run on testnet (Sepolia)
- Logging, error handling, monitoring dashboard
- Deploy to mainnet with small capital

## Repo Structure
```
defi-liquidation-bot/
├── cmd/bot/main.go
├── internal/
│   ├── chain/       # ETH RPC client
│   ├── aave/        # Aave protocol interaction
│   ├── monitor/     # Position monitoring
│   ├── liquidator/  # Liquidation execution
│   └── store/       # PostgreSQL storage
├── configs/
├── README.md
└── go.mod
```

## Why This Project
Covers DeFi + chain data + node interaction + real-time systems. Proves to Web3 employers you can ship production backend that talks to the blockchain.

## Background Context
- Frank: 10 years Java backend, payment systems (Lakala), public security data systems
- Transitioning to Web3 remote work
- Learning Go
- Strong with AI-driven development (Claude Code power user)
- Target employers: DeFi protocols, data platforms, infra/mining pools, AML companies
