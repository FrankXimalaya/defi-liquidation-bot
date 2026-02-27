package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"math/big"
	"os"
	"strings"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	_ "github.com/lib/pq"
)

var (
	aavePool        = common.HexToAddress("0x87870Bca3F3fD6335C3F4ce8392D69350B4fA4E2")
	borrowEventSig  = crypto.Keccak256Hash([]byte("Borrow(address,address,address,uint256,uint8,uint256,uint16)"))
	getUserSelector = crypto.Keccak256([]byte("getUserAccountData(address)"))[:4]
	one18           = new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil) // 1.0 in 18 decimals
)

func main() {
	rpcURL := os.Getenv("ETH_RPC_URL")
	if rpcURL == "" {
		log.Fatal("ETH_RPC_URL not set")
	}

	// ============================================================
	// HTTP client for contract calls (reading data)
	// ============================================================
	client, err := ethclient.Dial(rpcURL)
	if err != nil {
		log.Fatalf("Failed to connect (HTTP): %v", err)
	}
	defer client.Close()
	fmt.Println("Connected to Ethereum (HTTP)")

	// ============================================================
	// WebSocket client for real-time block subscription
	// ============================================================
	// Convert HTTP URL to WebSocket URL
	// https://eth-mainnet.g.alchemy.com/v2/KEY → wss://eth-mainnet.g.alchemy.com/v2/KEY
	wsURL := strings.Replace(rpcURL, "https://", "wss://", 1)

	wsClient, err := ethclient.Dial(wsURL)
	if err != nil {
		log.Fatalf("Failed to connect (WebSocket): %v", err)
	}
	defer wsClient.Close()
	fmt.Println("Connected to Ethereum (WebSocket)")

	// ============================================================
	// PostgreSQL
	// ============================================================
	db, err := sql.Open("postgres", "host=localhost port=5432 user=postgres password=aave123 dbname=liquidation_bot sslmode=disable")
	if err != nil {
		log.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		log.Fatalf("PostgreSQL not reachable: %v", err)
	}
	fmt.Println("Connected to PostgreSQL")

	// ============================================================
	// Subscribe to new blocks
	// ============================================================
	headers := make(chan *types.Header)
	sub, err := wsClient.SubscribeNewHead(context.Background(), headers)
	if err != nil {
		log.Fatalf("Failed to subscribe: %v", err)
	}
	defer sub.Unsubscribe()

	fmt.Println("\n🔴 Live monitoring started. Waiting for new blocks...\n")

	// ============================================================
	// Main loop — runs forever, triggered by each new block
	// ============================================================
	for {
		select {
		case err := <-sub.Err():
			log.Fatalf("Subscription error: %v", err)

		case header := <-headers:
			blockNum := header.Number.Uint64()
			fmt.Printf("━━━ Block %d ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n", blockNum)

			// Find new borrowers in this block
			newBorrowers := findBorrowers(client, blockNum, blockNum)

			if len(newBorrowers) > 0 {
				fmt.Printf("  New borrows: %d\n", len(newBorrowers))
			}

			// Check all new borrowers' health
			for addr := range newBorrowers {
				checkAndStore(client, db, addr, blockNum)
			}

			// Also re-check previously risky positions from DB
			recheckRisky(client, db, blockNum)

			fmt.Println()
		}
	}
}

// findBorrowers scans blocks for Borrow events and returns unique borrower addresses
func findBorrowers(client *ethclient.Client, fromBlock, toBlock uint64) map[common.Address]bool {
	borrowers := make(map[common.Address]bool)

	logs, err := client.FilterLogs(context.Background(), ethereum.FilterQuery{
		FromBlock: new(big.Int).SetUint64(fromBlock),
		ToBlock:   new(big.Int).SetUint64(toBlock),
		Addresses: []common.Address{aavePool},
		Topics:    [][]common.Hash{{borrowEventSig}},
	})
	if err != nil {
		log.Printf("  FilterLogs error: %v", err)
		return borrowers
	}

	for _, l := range logs {
		if len(l.Topics) >= 3 {
			addr := common.HexToAddress(l.Topics[2].Hex())
			borrowers[addr] = true
		}
	}
	return borrowers
}

// checkAndStore reads a borrower's position and stores it in the database
func checkAndStore(client *ethclient.Client, db *sql.DB, addr common.Address, blockNum uint64) {
	collateral, debt, healthFloat, err := getPosition(client, addr)
	if err != nil {
		log.Printf("  Error reading %s: %v", addr.Hex(), err)
		return
	}
	if debt == 0 {
		return
	}

	status := "  ✅"
	if healthFloat < 1.0 {
		status = "  🔴 LIQUIDATABLE!"
	} else if healthFloat < 1.2 {
		status = "  ⚠️  RISKY"
	}

	fmt.Printf("%s %s  collateral=$%.2f  debt=$%.2f  health=%.4f\n",
		status, addr.Hex(), collateral, debt, healthFloat)

	db.Exec(
		`INSERT INTO positions (borrower, collateral_usd, debt_usd, health_factor, block_number)
		 VALUES ($1, $2, $3, $4, $5)`,
		addr.Hex(), collateral, debt, healthFloat, blockNum,
	)
}

// recheckRisky re-checks positions that were previously risky (health < 1.2)
func recheckRisky(client *ethclient.Client, db *sql.DB, blockNum uint64) {
	rows, err := db.Query(
		`SELECT DISTINCT borrower FROM positions
		 WHERE health_factor < 1.2
		 AND scanned_at > NOW() - INTERVAL '24 hours'`,
	)
	if err != nil {
		return
	}
	defer rows.Close()

	var riskyCount int
	for rows.Next() {
		var borrowerHex string
		rows.Scan(&borrowerHex)
		addr := common.HexToAddress(borrowerHex)

		collateral, debt, healthFloat, err := getPosition(client, addr)
		if err != nil || debt == 0 {
			continue
		}

		// Only print if still risky
		if healthFloat < 1.2 {
			riskyCount++
			status := "  ⚠️  STILL RISKY"
			if healthFloat < 1.0 {
				status = "  🔴 LIQUIDATABLE!"
			}
			fmt.Printf("%s %s  collateral=$%.2f  debt=$%.2f  health=%.4f\n",
				status, addr.Hex(), collateral, debt, healthFloat)

			db.Exec(
				`INSERT INTO positions (borrower, collateral_usd, debt_usd, health_factor, block_number)
				 VALUES ($1, $2, $3, $4, $5)`,
				addr.Hex(), collateral, debt, healthFloat, blockNum,
			)
		}
	}

	if riskyCount > 0 {
		fmt.Printf("  Tracking %d risky positions\n", riskyCount)
	}
}

// getPosition calls getUserAccountData and returns parsed values
func getPosition(client *ethclient.Client, addr common.Address) (collateral, debt, health float64, err error) {
	paddedAddress := common.LeftPadBytes(addr.Bytes(), 32)
	callData := append(append([]byte{}, getUserSelector...), paddedAddress...)

	result, err := client.CallContract(context.Background(), ethereum.CallMsg{
		To:   &aavePool,
		Data: callData,
	}, nil)
	if err != nil {
		return 0, 0, 0, err
	}
	if len(result) < 192 {
		return 0, 0, 0, fmt.Errorf("short response")
	}

	totalCollateral := new(big.Int).SetBytes(result[0:32])
	totalDebt := new(big.Int).SetBytes(result[32:64])
	healthFactor := new(big.Int).SetBytes(result[160:192])

	collateral = bigIntToFloat(totalCollateral, 8)
	debt = bigIntToFloat(totalDebt, 8)
	health = bigIntToFloat(healthFactor, 18)
	return
}

func bigIntToFloat(value *big.Int, decimals int) float64 {
	f := new(big.Float).SetInt(value)
	divisor := new(big.Float).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil))
	result, _ := new(big.Float).Quo(f, divisor).Float64()
	return result
}
