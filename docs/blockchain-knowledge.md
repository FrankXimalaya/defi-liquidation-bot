# Blockchain & DeFi Knowledge Log

## Blockchain Basics

### What is a blockchain
- One global shared ledger. Everyone can see it. Data written to it can't be changed.
- Unlike traditional finance where every bank has its own database, blockchain has only one.
- No reconciliation needed — everyone reads from the same source.
- Ethereum produces a new "page" (block) every ~12 seconds.

### What is stored on the blockchain
- **Regular accounts**: just an address and a balance (like a bank account)
- **Contract accounts (smart contracts)**: an address + balance + code + storage
- All "money" (ETH, USDC, etc.) is just numbers in these accounts

### What is a smart contract
- Code + data, deployed on the blockchain
- Like uploading a Java program into a database row — anyone can call its methods, and the program reads/writes data in the same database
- Deployed by a team (e.g. Aave team), once deployed the code at that address is immutable
- Some contracts use a proxy pattern to allow upgrades, but all changes are public and verifiable

### Reading vs Writing
- **Reading (eth_call)**: ask one node, it looks up the answer, free, always
- **Writing (transaction)**: must be verified by thousands of validators, stored permanently, costs gas
- Analogy: `SELECT` is free, `UPDATE` costs gas

### What is gas
- Transaction fee paid to validators when you write to the blockchain
- `gas fee = gas used × gas price`
  - gas used: depends on complexity (simple transfer: 21,000; liquidationCall: ~300,000)
  - gas price: fluctuates with network demand, measured in gwei (1 gwei = 0.000000001 ETH)
- Example: 300,000 gas × 30 gwei = 0.009 ETH ≈ $27

### What are validators
- People/companies running Ethereum nodes (computers with full copy of the ledger)
- Anyone can become one: need a computer + 32 ETH deposit (~$96,000)
- The deposit is a guarantee — cheat and you lose your money
- ~1 million validators running Ethereum
- Their job: receive transactions → verify → execute → propose blocks → earn gas fees as revenue

## DeFi / Aave

### What is Aave
- Decentralized lending platform, runs as a smart contract on Ethereum
- No bank, no employees, no approval process — code runs 24/7
- Depositors put in money (e.g. USDC) → earn interest
- Borrowers put up collateral (e.g. ETH) → borrow money (e.g. USDC)
- Over-collateralized: must deposit more value than you borrow ($150 collateral for $100 loan)

### What is liquidation
- When borrower's collateral drops in value, health factor drops below 1.0
- Anyone (including your bot) can call `liquidationCall()` on the Aave contract
- Bot pays part of the debt → receives collateral + 5% bonus
- The bonus comes from the borrower's collateral, not from Aave
- It's a single function call, everything happens atomically in one transaction

### Health Factor
- `health factor = (collateral value × liquidation threshold) ÷ debt value`
- Above 1.0 = safe, cannot be liquidated
- Below 1.0 = can be liquidated by anyone
- `0xfff...fff` (max uint256) = no debt, infinite health

### Liquidation Threshold vs LTV
- **LTV (Loan-to-Value)**: how much you CAN borrow (e.g. 80.50% → deposit $100K, borrow up to $80.5K)
- **Liquidation threshold**: when you GET liquidated (e.g. 83%)
- The gap (83% - 80.50% = 2.5%) is a safety buffer so you don't get liquidated the moment you borrow the max
- Both are set per asset by Aave governance (ETH 83%, riskier tokens get lower thresholds)

### Aave Revenue Model
- Borrowers pay interest on their debt
- ~90% of interest goes to depositors (their yield)
- ~10% goes to Aave treasury (protocol revenue)
- That's the entire business model

### Interest Rate Mechanism
- Rates change every block (every 12 seconds) based on supply and demand
- Formula driven by **utilization rate** = total borrowed ÷ total deposited
- Below ~80% utilization: rates go up slowly (normal zone)
- Above ~80% utilization: rates spike steeply (panic zone)
- The panic rate forces borrowers to repay, freeing up liquidity for depositors
- No human decides rates — pure math in the smart contract

### Depositor Withdrawal
- Depositors can withdraw anytime — IF there's enough money in the pool
- If utilization is 95%, only 5% of deposits are available to withdraw
- The panic interest rate mechanism handles this: high rates → borrowers repay → pool refills
- Unlike a bank, there's NO guarantee of withdrawal — it's an economic incentive, not a legal promise

### Liquidation Bot Risks
- **Inventory risk**: bot receives ETH as collateral, if ETH keeps falling, the 5% bonus doesn't cover the loss
- Solution 1: sell the received ETH immediately on a DEX (e.g. Uniswap) in the same transaction
- Solution 2: use a flash loan — zero capital needed, zero inventory risk

### Flash Loans
- Borrow any amount with ZERO collateral — one rule: repay in the same transaction
- Zero risk for the lender: if repayment fails, the entire transaction reverts (as if the borrow never happened)
- Only possible because blockchain transactions are atomic (all-or-nothing)
- Fee: ~0.05% of borrowed amount
- Bot flash loan flow: borrow USDC → liquidate → receive ETH → sell ETH on DEX → repay loan → keep profit
- If any step fails, everything reverts, bot only loses the gas fee (~$30)
- Impossible in traditional finance — you can't borrow, use, and repay in one atomic operation

### Competition Between Bots
- First come first served — only one bot can liquidate a given position
- Bots compete on speed and gas price
- Gas bidding war: bots outbid each other, most profit ends up going to the validator
- Big liquidations = fierce competition; small ones = more opportunity for small players

## MEV (Maximal Extractable Value)

### What is MEV
- **M**aximal **E**xtractable **V**alue
- The profit that can be extracted by controlling the order of transactions in a block
- Whoever decides transaction order can extract value from that power
- Used to be called "Miner Extractable Value" — renamed after Ethereum switched from mining to staking (2022)

### MEV Pipeline
- The journey from "opportunity appears" to "money is extracted"
- Stages: Opportunity → Detection → Strategy → Submission → Block Building → Validation → Profit
- Like Lakala's pipeline: User → Gateway → Channel → Bank → Settlement

### Three Levels of Bots
- **Level 1 (basic bot, what we built)**: watch events → find liquidatable position → send transaction → hope to win. Latency: seconds. Success rate: low on big opportunities.
- **Level 2 (searcher)**: monitor mempool, simulate pending transactions to predict future opportunities, use Flashbots private channel to avoid bidding wars, written in Rust for microsecond speed
- **Level 3 (builder-searcher)**: actually build the blocks, control transaction ordering, don't compete in the race — they own the race track

### MEV Profit Distribution (typical)
- Liquidation profit $10,000 splits roughly:
  - Level 1 bot: $0 (too slow)
  - Level 2 searcher: ~$2,000
  - Block builder: ~$3,000
  - Validator: ~$5,000
- Value flows upward from opportunity to infrastructure

### Mempool
- The waiting room for unconfirmed transactions
- When you send a transaction, it goes to the mempool first, then gets picked up by a validator and included in a block
- Professional bots monitor the mempool to see transactions BEFORE they're confirmed — this lets them predict what will happen next

### Flashbots
- A private channel to submit transactions directly to block builders
- Bypasses the public mempool so competitors can't see or copy your transaction
- Used by Level 2+ bots to avoid gas bidding wars
