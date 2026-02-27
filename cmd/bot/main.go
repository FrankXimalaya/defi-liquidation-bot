package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"math/big"
	"os"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	_ "github.com/lib/pq"
)

func main() {
	// ============================================================
	// Connect to Ethereum
	// ============================================================
	rpcURL := os.Getenv("ETH_RPC_URL")
	if rpcURL == "" {
		log.Fatal("ETH_RPC_URL not set. Example: export ETH_RPC_URL=https://eth-mainnet.g.alchemy.com/v2/YOUR_KEY")
	}

	client, err := ethclient.Dial(rpcURL)
	if err != nil {
		log.Fatalf("Failed to connect to Ethereum: %v", err)
	}
	defer client.Close()

	blockNumber, err := client.BlockNumber(context.Background())
	if err != nil {
		log.Fatalf("Failed to get block number: %v", err)
	}
	fmt.Printf("Connected to Ethereum! Block: %d\n", blockNumber)

	// ============================================================
	// Connect to PostgreSQL
	// ============================================================
	db, err := sql.Open("postgres", "host=localhost port=5432 user=postgres password=aave123 dbname=liquidation_bot sslmode=disable")
	if err != nil {
		log.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("PostgreSQL not reachable: %v", err)
	}
	fmt.Println("Connected to PostgreSQL!")
	fmt.Println()

	// ============================================================
	// Step 4: Find borrowers from on-chain Borrow events
	// ============================================================
	aavePool := common.HexToAddress("0x87870Bca3F3fD6335C3F4ce8392D69350B4fA4E2")

	borrowEventSig := crypto.Keccak256Hash([]byte(
		"Borrow(address,address,address,uint256,uint8,uint256,uint16)",
	))

	fmt.Println("Scanning for Borrow events...")

	borrowers := make(map[common.Address]bool)
	batchSize := uint64(10)
	numBatches := 10
	startBlock := blockNumber - batchSize*uint64(numBatches)

	for i := 0; i < numBatches; i++ {
		from := startBlock + uint64(i)*batchSize
		to := from + batchSize - 1

		logs, err := client.FilterLogs(context.Background(), ethereum.FilterQuery{
			FromBlock: new(big.Int).SetUint64(from),
			ToBlock:   new(big.Int).SetUint64(to),
			Addresses: []common.Address{aavePool},
			Topics:    [][]common.Hash{{borrowEventSig}},
		})
		if err != nil {
			log.Printf("  Batch %d error: %v", i+1, err)
			continue
		}

		for _, l := range logs {
			if len(l.Topics) >= 3 {
				addr := common.HexToAddress(l.Topics[2].Hex())
				borrowers[addr] = true
			}
		}
	}

	fmt.Printf("Found %d unique borrowers in last %d blocks\n\n", len(borrowers), batchSize*uint64(numBatches))

	if len(borrowers) == 0 {
		fmt.Println("No borrowers found.")
		return
	}

	// ============================================================
	// Step 3+5: Check each borrower and store in PostgreSQL
	// ============================================================
	funcSig := "getUserAccountData(address)"
	selector := crypto.Keccak256([]byte(funcSig))[:4]
	one := new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)

	fmt.Printf("%-44s %12s %12s %8s %s\n", "BORROWER", "COLLATERAL", "DEBT", "HEALTH", "STATUS")
	fmt.Println("─────────────────────────────────────────────────────────────────────────────────────────")

	saved := 0
	for addr := range borrowers {
		paddedAddress := common.LeftPadBytes(addr.Bytes(), 32)
		callData := append(append([]byte{}, selector...), paddedAddress...)

		result, err := client.CallContract(context.Background(), ethereum.CallMsg{
			To:   &aavePool,
			Data: callData,
		}, nil)
		if err != nil {
			log.Printf("  Error reading %s: %v", addr.Hex(), err)
			continue
		}
		if len(result) < 192 {
			continue
		}

		totalCollateral := new(big.Int).SetBytes(result[0:32])
		totalDebt := new(big.Int).SetBytes(result[32:64])
		healthFactor := new(big.Int).SetBytes(result[160:192])

		if totalDebt.Sign() == 0 {
			continue
		}

		// Convert to float64 for display and storage
		collateralUSD := bigIntToFloat(totalCollateral, 8)
		debtUSD := bigIntToFloat(totalDebt, 8)
		healthFloat := bigIntToFloat(healthFactor, 18)

		status := "✅ Safe"
		if healthFactor.Cmp(one) < 0 {
			status = "🔴 LIQUIDATABLE"
		} else if healthFloat < 1.2 {
			status = "⚠️  Risky (<1.2)"
		}

		fmt.Printf("%-44s %12.2f %12.2f %8.2f %s\n",
			addr.Hex(),
			collateralUSD, debtUSD, healthFloat,
			status,
		)

		// Insert into PostgreSQL
		_, err = db.Exec(
			`INSERT INTO positions (borrower, collateral_usd, debt_usd, health_factor, block_number)
			 VALUES ($1, $2, $3, $4, $5)`,
			addr.Hex(), collateralUSD, debtUSD, healthFloat, blockNumber,
		)
		if err != nil {
			log.Printf("  DB insert error: %v", err)
			continue
		}
		saved++
	}

	fmt.Printf("\n✅ Saved %d positions to PostgreSQL\n", saved)

	// ============================================================
	// Quick verification: query the database
	// ============================================================
	fmt.Println("\n=== Riskiest positions from database ===")
	rows, err := db.Query(
		`SELECT borrower, collateral_usd, debt_usd, health_factor, scanned_at
		 FROM positions
		 ORDER BY health_factor ASC
		 LIMIT 5`,
	)
	if err != nil {
		log.Fatalf("Query failed: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var borrower string
		var collateral, debt, health float64
		var scannedAt string
		rows.Scan(&borrower, &collateral, &debt, &health, &scannedAt)
		fmt.Printf("  %s  $%.2f / $%.2f  health=%.4f  at=%s\n",
			borrower, collateral, debt, health, scannedAt)
	}
}

func bigIntToFloat(value *big.Int, decimals int) float64 {
	// For display/storage only — never use float for on-chain math
	f := new(big.Float).SetInt(value)
	divisor := new(big.Float).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil))
	result, _ := new(big.Float).Quo(f, divisor).Float64()
	return result
}

func toUSD(value *big.Int, decimals int) string {
	divisor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil)
	whole := new(big.Int).Div(value, divisor)
	remainder := new(big.Int).Mod(value, divisor)
	centDivisor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals-2)), nil)
	cents := new(big.Int).Div(remainder, centDivisor)
	return fmt.Sprintf("%s.%02s", whole.String(), cents.String())
}

func toDecimal(value *big.Int, decimals int) string {
	divisor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil)
	whole := new(big.Int).Div(value, divisor)
	remainder := new(big.Int).Mod(value, divisor)
	centDivisor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals-2)), nil)
	cents := new(big.Int).Div(remainder, centDivisor)
	return fmt.Sprintf("%s.%02s", whole.String(), cents.String())
}
