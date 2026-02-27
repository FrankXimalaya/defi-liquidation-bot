# DeFi Liquidation Bot — Progress Log

## Week 1: Chain Connection

### Step 1: Hello Ethereum ✅
- Created Go module + `cmd/bot/main.go`
- Connected to Ethereum mainnet via Alchemy RPC
- Read latest block number (~24,533,000)
- **Learned:** RPC is just an HTTP endpoint that talks to an Ethereum node. Reading blockchain data is free, no wallet needed.

### Step 2: Read Aave V3 Position (Raw Contract Call) ✅
- Called `getUserAccountData` on Aave V3 Pool contract
- Built call data by hand: 4-byte function selector + 32-byte ABI-encoded address
- Got real data from a real borrower: collateral, debt, health factor
- **Learned:**
  - Smart contract call = contract address + function selector + encoded params
  - Function selector = `keccak256("functionName(paramTypes)")[:4]`
  - `eth_call` is read-only (like SQL SELECT), no gas needed
  - Aave V3 Pool address: `0x87870Bca3F3fD6335C3F4ce8392D69350B4fA4E2`

### Step 3: Decode Position Data ✅
- Parsed 192-byte response: each 32-byte chunk → `big.Int`
- Converted to human-readable: dollar amounts, percentages, health factor
- Real borrower data: $96,220 collateral, $50,443 debt, health factor 1.58
- **Learned:**
  - Aave V3 amounts use 8 decimals (divide by 10^8 to get USD)
  - Health factor uses 18 decimals (standard Ethereum precision)
  - Liquidation threshold/LTV use 2 decimals (8300 = 83.00%)
  - Never use float for token math — always `big.Int`

### Step 4: Scan Multiple Borrowers ✅
- Queried Borrow events from last 100 blocks (10 batches × 10, Alchemy free tier limit)
- Found 15 unique borrowers, checked each one's health factor
- Found 6 risky positions (health factor < 1.2), including one whale with $1.3B collateral at 1.04
- **Learned:**
  - Events are on-chain logs emitted by smart contracts (like audit logs)
  - Event topic = `keccak256("EventName(paramTypes)")`
  - `FilterLogs` = Ethereum's version of `SELECT * FROM logs WHERE topic = ...`
  - Alchemy free tier: max 10 blocks per getLogs call

### Step 5: PostgreSQL Storage ✅
- PostgreSQL 16 running in Docker (`docker run -d --name aave-postgres ...`)
- Created `positions` table: borrower, collateral_usd, debt_usd, health_factor, block_number, scanned_at
- Bot scans borrowers → checks health → inserts into DB → queries riskiest positions
- 11 positions saved, sorted by health factor ascending
- **Learned:**
  - `github.com/lib/pq` for PostgreSQL driver in Go
  - Use `float64` for storage/display but `big.Int` for on-chain math
  - DB connection: `host=localhost port=5432 user=postgres password=aave123 dbname=liquidation_bot`

## Week 2: Real-Time Monitoring

### Step 6: WebSocket Block Subscription ✅
### Step 7: Continuous Monitoring Loop ✅
- Upgraded from one-shot scan to live monitoring service
- WebSocket connection to Alchemy (`wss://`) receives new block headers in real-time
- Every 12 seconds: check for new borrows + re-check all risky positions from DB
- Refactored code into functions: `findBorrowers`, `getPosition`, `checkAndStore`, `recheckRisky`
- Bot runs forever until stopped (Ctrl+C)
- **Learned:**
  - `SubscribeNewHead` gives real-time block notifications via WebSocket
  - HTTP (`https://`) for reading data, WebSocket (`wss://`) for live subscriptions
  - Go `select` + channels pattern for event-driven loop

---

## Business Knowledge Learned

### What is Aave
- A decentralized lending platform on Ethereum, no bank, pure smart contract
- Depositors earn interest, borrowers put up collateral to borrow
- Over-collateralized: must deposit more value than you borrow (e.g. $150 collateral for $100 loan)
- All rules are public, transparent, automated

### What is Liquidation
- When a borrower's collateral value drops too close to their debt value (health factor < 1.0), anyone can liquidate
- Liquidator pays part of the debt, receives the collateral + 5% bonus
- The money comes from the borrower's own collateral, not from Aave
- One function call: `liquidationCall(collateralAsset, debtAsset, user, debtToCover, receiveAToken)`

### Competition Between Bots
- First come first served — only one bot can liquidate a position
- Bots compete on speed and gas price (MEV)
- Big liquidations attract professional teams; small ones have less competition

### Blockchain = One Global Ledger
- Unlike traditional finance (every bank has its own database), blockchain is a single shared ledger
- No reconciliation needed — everyone reads from the same source
- Ethereum produces a new "page" (block) every ~12 seconds

---

## Setup Notes
- RPC: Alchemy free tier (`https://eth-mainnet.g.alchemy.com/v2/...`)
- Public RPCs (llamarpc, ankr, publicnode) blocked by GFW, Alchemy works through Clash proxy
- Go module: `github.com/frank/defi-liquidation-bot`
- Key dependency: `github.com/ethereum/go-ethereum`
