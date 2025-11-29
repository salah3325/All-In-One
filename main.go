package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/TeneoProtocolAI/teneo-agent-sdk/pkg/agent"
	"github.com/joho/godotenv"
	"golang.org/x/text/message"
)

// Agent Handler Struct
type AllInOneAgent struct{}

// --- CONSTANTS ---
const (
	DexScreenerBaseURL = "https://api.dexscreener.com/latest/dex"
	PythPublicURL      = "https://hermes.pyth.network/v2/updates/price/latest"
	DIAPublicURL       = "https://api.diadata.org/v1/asset"
	SolanaPublicRPC    = "https://api.mainnet-beta.solana.com"
)

// --- MAPS ---
var coinIDMap = map[string]string{
	"btc":   "bitcoin",
	"eth":   "ethereum",
	"sol":   "solana",
	"ada":   "cardano",
	"doge":  "dogecoin",
	"shib":  "shiba-inu",
	"pepe":  "pepe",
	"avax":  "avalanche",
	"link":  "chainlink",
	"uni":   "uniswap",
	"matic": "polygon",
	"ltc":   "litecoin",
}

var pythIDMap = map[string]string{
	"btc":  "f9596637e0046b864a66a15233fb1e69b5006b5f4d8050e501b7a2d64f0f6396", // BTC/USD
	"eth":  "449103e3a47926c07a040b2496a77d549f39eb75d4059082f80c6a512702a0a2", // ETH/USD
	"sol":  "f583f707f4335c026042978a9c370216447885b5d12267f8b9658253a6a16568", // SOL/USD
	"link": "e43b1c676af43c1d9b4b04d1c5861198533c39178972ca33215c0e12d4d8c6d1", // LINK/USD
}

// --- STRUCTS ---

type CoinGeckoResponse struct {
	ID         string `json:"id"`
	Symbol     string `json:"symbol"`
	Name       string `json:"name"`
	MarketData struct {
		CurrentPrice             map[string]float64 `json:"current_price"`
		PriceChangePercentage24h float64            `json:"price_change_percentage_24h"`
		MarketCap                map[string]float64 `json:"market_cap"`
		CirculatingSupply        float64            `json:"circulating_supply"`
		TotalSupply              float64            `json:"total_supply"`
	} `json:"market_data"`
}

type CMCResponse struct {
	Status struct {
		ErrorCode    int    `json:"error_code"`
		ErrorMessage string `json:"error_message"`
	} `json:"status"`
	Data map[string]CMCData `json:"data"`
}

type CMCData struct {
	ID                int     `json:"id"`
	Name              string  `json:"name"`
	Symbol            string  `json:"symbol"`
	CirculatingSupply float64 `json:"circulating_supply"`
	TotalSupply       float64 `json:"total_supply"`
	Quote             struct {
		USD struct {
			Price            float64 `json:"price"`
			Volume24h        float64 `json:"volume_24h"`
			MarketCap        float64 `json:"market_cap"`
			PercentChange24h float64 `json:"percent_change_24h"`
		} `json:"USD"`
	} `json:"quote"`
}

type DexscreenerResponse struct {
	Pairs []DexPair `json:"pairs"`
}

type DexPair struct {
	ChainID     string  `json:"chainId"`
	PairAddress string  `json:"pairAddress"`
	BaseToken   Token   `json:"baseToken"`
	QuoteToken  Token   `json:"quoteToken"`
	PriceUsd    string  `json:"priceUsd"`
	Volume      Volume  `json:"volume"`
	FDV         float64 `json:"fdv"`
}

type Token struct {
	Address string `json:"address"`
	Name    string `json:"name"`
	Symbol  string `json:"symbol"`
}

type Volume struct {
	H24 float64 `json:"h24"`
	H6  float64 `json:"h6"`
	H1  float64 `json:"h1"`
	M5  float64 `json:"m5"`
}

type PythUpdateResponse struct {
	Updates []PythPriceUpdate `json:"updates"`
}

type PythPriceUpdate struct {
	PriceUpdate struct {
		ID    string `json:"id"`
		Price string `json:"price"`
		Conf  string `json:"conf"`
	} `json:"price_update"`
}

type DIAResponse struct {
	Symbol      string  `json:"symbol"`
	Price       float64 `json:"price"`
	Volume24h   float64 `json:"volume_24h"`
	Time        int64   `json:"time"`
	PriceChange float64 `json:"price_change_24h"`
}

type EtherscanGasResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Result  struct {
		LastBlock       string `json:"LastBlock"`
		SafeGasPrice    string `json:"SafeGasPrice"`
		ProposeGasPrice string `json:"ProposeGasPrice"`
		FastGasPrice    string `json:"FastGasPrice"`
		SuggestBaseFee  string `json:"suggestBaseFee"`
		GasUsedRatio    string `json:"gasUsedRatio"`
	} `json:"result"`
}

type EtherscanBalanceResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Result  string `json:"result"`
}

type SolanaRPCRequest struct {
	Jsonrpc string        `json:"jsonrpc"`
	ID      int           `json:"id"`
	Method  string        `json:"method"`
	Params  []interface{} `json:"params"`
}

type SolanaBalanceResponse struct {
	Jsonrpc string `json:"jsonrpc"`
	Result  struct {
		Context struct {
			Slot int `json:"slot"`
		} `json:"context"`
		Value float64 `json:"value"`
	} `json:"result"`
	ID int `json:"id"`
}

type SolanaSlotResponse struct {
	Jsonrpc string `json:"jsonrpc"`
	Result  int    `json:"result"`
	ID      int    `json:"id"`
}

// --- NEW STRUCTS FOR VOLATILITY FEATURE ---

type EtherscanTokenInfo struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Result  []struct {
		Symbol string `json:"symbol"`
	} `json:"result"`
}

type DexscreenerVolatilityResponse struct {
	Pairs []DexVolatilityPair `json:"pairs"`
}

type DexVolatilityPair struct {
	ChainID     string `json:"chainId"`
	BaseToken   Token  `json:"baseToken"`
	PriceUsd    string `json:"priceUsd"`
	PriceChange struct {
		H24 float64 `json:"h24"`
		H6  float64 `json:"h6"`
		H1  float64 `json:"h1"`
		M5  float64 `json:"m5"`
	} `json:"priceChange"`
}

// --- HELPER FUNCTIONS ---

func getCoinID(input string) string {
	lowerInput := strings.ToLower(input)
	if id, ok := coinIDMap[lowerInput]; ok {
		return id
	}
	return lowerInput
}

func getPythAssetID(input string) string {
	lowerInput := strings.ToLower(input)
	if id, ok := pythIDMap[lowerInput]; ok {
		return id
	}
	return ""
}

func getSolanaRPCURL() string {
	solanaRPCKey := os.Getenv("SOLANA_RPC_KEY")
	if solanaRPCKey != "" {
		return fmt.Sprintf("https://solana.liquify.one/mainnet-beta?api_key=%s", solanaRPCKey)
	}
	return SolanaPublicRPC
}

func formatCurrency(amount float64) string {
	if amount == 0 {
		return "N/A"
	}

	p := message.NewPrinter(message.MatchLanguage("en"))
	formatString := ""

	if amount >= 1.0 {
		formatString = "$%.2f"
	} else if amount >= 0.001 {
		formatString = "$%.4f"
	} else if amount >= 0.000001 {
		formatString = "$%.6f"
	} else {
		formatString = "$%.8f"
	}

	return p.Sprintf(formatString, amount)
}

func formatQuantity(quantity float64) string {
	if quantity == 0 {
		return "N/A"
	}
	p := message.NewPrinter(message.MatchLanguage("en"))
	return p.Sprintf("%.0f", quantity)
}

// Helper to format percentage changes for the volatility table
func formatChange(val float64) string {
	if val > 0 {
		return fmt.Sprintf("🟢 +%.2f%%", val)
	} else if val < 0 {
		return fmt.Sprintf("🔴 %.2f%%", val)
	}
	return "0.00%"
}

func extractPrice(raw string) string {
	if raw == "" {
		return "N/A"
	}
	parts := strings.Split(raw, ";")
	for _, part := range parts {
		if strings.HasPrefix(part, "current_price_usd:") {
			return strings.TrimPrefix(part, "current_price_usd:")
		}
	}
	return "N/A"
}

func extractChange(raw string) string {
	if raw == "" {
		return "N/A"
	}
	parts := strings.Split(raw, ";")
	for _, part := range parts {
		if strings.HasPrefix(part, "24h_change:") {
			return strings.TrimPrefix(part, "24h_change:")
		}
	}
	return "N/A"
}

// Original Formatting for simple /price command
func formatPriceIntegrity(pythRaw, diaRaw, cmcRaw, symbol string) string {
	pythPrice := extractPrice(pythRaw)
	diaPrice := extractPrice(diaRaw)
	cmcPrice := extractPrice(cmcRaw)

	pythChange24h := extractChange(pythRaw)
	diaChange24h := extractChange(diaRaw)
	cmcChange24h := extractChange(cmcRaw)

	var responseBuilder strings.Builder

	responseBuilder.WriteString(fmt.Sprintf("✨ **Price Integrity Check for %s**\n", strings.ToUpper(symbol)))
	responseBuilder.WriteString("---")
	responseBuilder.WriteString("\n\n**🔍 Current Price Verification:**\n")
	responseBuilder.WriteString(fmt.Sprintf("- **Pyth (Decentralized):** %s\n", pythPrice))
	responseBuilder.WriteString(fmt.Sprintf("- **DIA (Aggregated):** %s\n", diaPrice))
	responseBuilder.WriteString(fmt.Sprintf("- **CMC (Centralized):** %s\n", cmcPrice))

	responseBuilder.WriteString("\n**📈 24h Change Comparison:**\n")
	responseBuilder.WriteString(fmt.Sprintf("- **Pyth (24h):** %s\n", pythChange24h))
	responseBuilder.WriteString(fmt.Sprintf("- **DIA (24h):** %s\n", diaChange24h))
	responseBuilder.WriteString(fmt.Sprintf("- **CMC (24h):** %s\n", cmcChange24h))

	responseBuilder.WriteString("\n*(Pyth is the fastest source for live data)*")

	return responseBuilder.String()
}

// NEW Formatting for enhanced /change command
func formatCombinedChangeReport(pythRaw, diaRaw, cmcRaw, dexVolatilityRaw, symbol string) string {
	pythPrice := extractPrice(pythRaw)
	diaPrice := extractPrice(diaRaw)
	cmcPrice := extractPrice(cmcRaw)

	var responseBuilder strings.Builder
	responseBuilder.WriteString(fmt.Sprintf("✨ **Price Integrity & Volatility Report for %s**\n", strings.ToUpper(symbol)))
	responseBuilder.WriteString("---")

	// Price Integrity Table
	responseBuilder.WriteString("\n### ⚖️ Cross-Source Price Check\n")
	responseBuilder.WriteString("| Source | Current Price | Reliability |\n")
	responseBuilder.WriteString("| :--- | :---: | :---: |\n")
	responseBuilder.WriteString(fmt.Sprintf("| **Pyth** | %s | High (Oracle) |\n", pythPrice))
	responseBuilder.WriteString(fmt.Sprintf("| **DIA** | %s | Medium (Aggregator) |\n", diaPrice))
	responseBuilder.WriteString(fmt.Sprintf("| **CMC** | %s | Medium (CEX/API) |\n", cmcPrice))
	responseBuilder.WriteString("\n*(Check prices for discrepancies before trading.)*\n")

	// Short-Term Volatility (DEX Screener)
	responseBuilder.WriteString("\n### 🌪️ Short-Term Volatility (DEX)\n")

	// Parse DEX Volatility String
	dexData := make(map[string]string)
	pairs := strings.Split(dexVolatilityRaw, ";")
	for _, pair := range pairs {
		parts := strings.SplitN(pair, ":", 2)
		if len(parts) == 2 {
			dexData[parts[0]] = parts[1]
		}
	}

	responseBuilder.WriteString(fmt.Sprintf("Current DEX Price: **%s**\n", dexData["current_price"]))
	responseBuilder.WriteString("| Timeframe | Change |\n")
	responseBuilder.WriteString("| :---: | :---: |\n")
	responseBuilder.WriteString(fmt.Sprintf("| **5 Minutes** | %s |\n", formatChange(parseChangeFloat(dexData["change_m5"]))))
	responseBuilder.WriteString(fmt.Sprintf("| **1 Hour** | %s |\n", formatChange(parseChangeFloat(dexData["change_h1"]))))
	responseBuilder.WriteString(fmt.Sprintf("| **6 Hours** | %s |\n", formatChange(parseChangeFloat(dexData["change_h6"]))))
	responseBuilder.WriteString(fmt.Sprintf("| **24 Hours** | %s |\n", formatChange(parseChangeFloat(dexData["change_h24"]))))

	return responseBuilder.String()
}

// Helper to safely parse string back to float for formatting in the report
func parseChangeFloat(s string) float64 {
	val, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
	if err != nil {
		return 0.0
	}
	return val
}

func formatGasOutput(rawOutput string) string {
	parts := make(map[string]string)
	pairs := strings.Split(rawOutput, ";")
	for _, pair := range pairs {
		kv := strings.SplitN(pair, ":", 2)
		if len(kv) == 2 {
			parts[kv[0]] = kv[1]
		}
	}

	network := parts["network"]
	safeGas := parts["safe_gas"]
	proposeGas := parts["propose_gas"]
	fastGas := parts["fast_gas"]
	baseFee := parts["base_fee"]

	var responseBuilder strings.Builder
	responseBuilder.WriteString(fmt.Sprintf("⛽ **%s Network Gas Price**\n", strings.ToUpper(network)))
	responseBuilder.WriteString("---")
	responseBuilder.WriteString(fmt.Sprintf("\n- **Safe Gas Price (Low Priority):** **%s** Gwei\n", safeGas))
	responseBuilder.WriteString(fmt.Sprintf("- **Propose Gas Price (Medium Priority):** **%s** Gwei\n", proposeGas))
	responseBuilder.WriteString(fmt.Sprintf("- **Fast Gas Price (High Priority):** **%s** Gwei\n", fastGas))

	if baseFee != "" {
		responseBuilder.WriteString(fmt.Sprintf("- **Suggested Base Fee:** %s Gwei\n", baseFee))
	}
	responseBuilder.WriteString(fmt.Sprintf("\n*(Source: %sScan)*", strings.ToUpper(network)))
	return responseBuilder.String()
}

func formatWalletOutput(rawOutput string) string {
	parts := make(map[string]string)
	pairs := strings.Split(rawOutput, ";")
	for _, pair := range pairs {
		kv := strings.SplitN(pair, ":", 2)
		if len(kv) == 2 {
			parts[kv[0]] = kv[1]
		}
	}

	network := parts["network"]
	address := parts["address"]
	nativeBalance := parts["native_balance"]
	unit := parts["native_unit"]

	var responseBuilder strings.Builder
	responseBuilder.WriteString(fmt.Sprintf("💳 **Wallet Balance Check (%s)**\n", strings.ToUpper(network)))
	responseBuilder.WriteString("---")
	responseBuilder.WriteString(fmt.Sprintf("\n- **Address:** `%s`\n", address))
	responseBuilder.WriteString(fmt.Sprintf("- **Native Balance:** **%s** %s\n", nativeBalance, unit))
	responseBuilder.WriteString(fmt.Sprintf("\n*(Source: %sScan)*", strings.ToUpper(network)))
	return responseBuilder.String()
}

func formatHolderOutput(rawOutput string) string {
	parts := make(map[string]string)
	pairs := strings.Split(rawOutput, ";")
	for _, pair := range pairs {
		kv := strings.SplitN(pair, ":", 2)
		if len(kv) == 2 {
			parts[kv[0]] = kv[1]
		}
	}

	network := parts["network"]
	contract := parts["contract"]
	name := parts["name"]
	symbol := parts["symbol"]
	holderCount := parts["holder_count"]

	p := message.NewPrinter(message.MatchLanguage("en"))
	formattedHolders := p.Sprintf("%s", holderCount)

	var responseBuilder strings.Builder
	responseBuilder.WriteString(fmt.Sprintf("📊 **Token Holder Analysis (%s)**\n", strings.ToUpper(symbol)))
	responseBuilder.WriteString("---")
	responseBuilder.WriteString(fmt.Sprintf("\n- **Token Name:** %s\n", name))
	responseBuilder.WriteString(fmt.Sprintf("- **Network:** %s\n", strings.ToUpper(network)))
	responseBuilder.WriteString(fmt.Sprintf("- **Total Unique Holders:** **%s**\n", formattedHolders))
	responseBuilder.WriteString(fmt.Sprintf("- **Contract:** `%s`\n", contract))
	responseBuilder.WriteString(fmt.Sprintf("\n*(Source: %sScan)*", strings.ToUpper(network)))
	return responseBuilder.String()
}

func formatOutput(rawOutput string) string {
	parts := make(map[string]string)
	pairs := strings.Split(rawOutput, ";")
	for _, pair := range pairs {
		kv := strings.SplitN(pair, ":", 2)
		if len(kv) == 2 {
			parts[kv[0]] = kv[1]
		}
	}

	source := parts["token_source"]
	price := parts["current_price_usd"]
	change := parts["24h_change"]

	tokenName := parts["name"]
	if tokenName == "" {
		tokenName = "Token"
	}

	var responseBuilder strings.Builder
	responseBuilder.WriteString(fmt.Sprintf("💰 **%s Price & Market Overview**\n", tokenName))
	responseBuilder.WriteString(fmt.Sprintf("- **Price (USD):** %s\n", price))

	changeFloat, err := strconv.ParseFloat(strings.TrimSuffix(change, "%"), 64)
	if err == nil {
		if changeFloat >= 0 {
			responseBuilder.WriteString(fmt.Sprintf("- **24h Change:** **🟢 +%s**\n", change))
		} else {
			responseBuilder.WriteString(fmt.Sprintf("- **24h Change:** **🔴 %s**\n", change))
		}
	} else if change != "" {
		responseBuilder.WriteString(fmt.Sprintf("- **24h Change:** %s\n", change))
	}

	if marketCap, ok := parts["market_cap_usd"]; ok && marketCap != "" {
		responseBuilder.WriteString(fmt.Sprintf("- **Market Cap:** %s\n", marketCap))
	}
	if volume, ok := parts["volume_24h"]; ok && volume != "" {
		responseBuilder.WriteString(fmt.Sprintf("- **24h Volume:** %s\n", volume))
	}
	if fdv, ok := parts["fdv"]; ok && fdv != "" {
		responseBuilder.WriteString(fmt.Sprintf("- **Fully Diluted Value (FDV):** %s\n", fdv))
	}
	if supply, ok := parts["circulating_supply"]; ok && supply != "N/A" && supply != "" {
		responseBuilder.WriteString(fmt.Sprintf("- **Circulating Supply:** %s\n", supply))
	}
	responseBuilder.WriteString(fmt.Sprintf("\n*(Data provided by %s)*", strings.ToUpper(source)))
	return responseBuilder.String()
}

func formatSolanaGasOutput(rawOutput string) string {
	parts := make(map[string]string)
	pairs := strings.Split(rawOutput, ";")
	for _, pair := range pairs {
		kv := strings.SplitN(pair, ":", 2)
		if len(kv) == 2 {
			parts[kv[0]] = kv[1]
		}
	}

	currentSlot := parts["current_slot"]
	gasProxy := parts["gas_proxy"]

	var responseBuilder strings.Builder
	responseBuilder.WriteString("⚡️ **Solana Network Status**\n")
	responseBuilder.WriteString("---")
	responseBuilder.WriteString(fmt.Sprintf("\n- **Current Slot:** **%s**\n", currentSlot))
	responseBuilder.WriteString(fmt.Sprintf("- **Fee Market Status:** %s\n", strings.ReplaceAll(gasProxy, "_", " ")))
	responseBuilder.WriteString("\n*(Solana uses a low, predictable transaction fee model.)*")
	responseBuilder.WriteString("\n*(Source: Solana Mainnet RPC)*")
	return responseBuilder.String()
}

// --- API LOGIC FUNCTIONS ---

func getCoinGeckoData(coinID string) (string, error) {
	url := fmt.Sprintf("https://api.coingecko.com/api/v3/coins/%s?localization=false&tickers=false&market_data=true&community_data=false&developer_data=false&sparkline=false", coinID)
	apiKey := os.Getenv("COINGECKO_API_KEY")

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Printf("Error creating CG request: %v", err)
		return "Error creating HTTP request.", err
	}
	if apiKey != "" {
		req.Header.Set("x-cg-demo-api-key", apiKey)
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "Error contacting CoinGecko API.", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("CoinGecko API returned status: %d for ID: %s", resp.StatusCode, coinID)
		return fmt.Sprintf("Error: CoinGecko API returned status %d. Could not find data for %s.", resp.StatusCode, coinID), nil
	}

	var cryptoData CoinGeckoResponse
	if err := json.NewDecoder(resp.Body).Decode(&cryptoData); err != nil {
		return "Error processing CG API response.", err
	}

	priceUSD := formatCurrency(cryptoData.MarketData.CurrentPrice["usd"])
	priceEUR := formatCurrency(cryptoData.MarketData.CurrentPrice["eur"])
	change24h := fmt.Sprintf("%.2f%%", cryptoData.MarketData.PriceChangePercentage24h)
	marketCap := formatCurrency(cryptoData.MarketData.MarketCap["usd"])
	circulatingSupply := formatQuantity(cryptoData.MarketData.CirculatingSupply)
	totalSupply := formatQuantity(cryptoData.MarketData.TotalSupply)

	responseString := fmt.Sprintf(
		"token_source:coingecko;current_price_usd:%s;current_price_eur:%s;24h_change:%s;market_cap_usd:%s;circulating_supply:%s;total_supply:%s;name:%s",
		priceUSD,
		priceEUR,
		change24h,
		marketCap,
		circulatingSupply,
		totalSupply,
		cryptoData.Name,
	)
	return responseString, nil
}

func getCMCData(symbol string) (string, error) {
	url := "https://pro-api.coinmarketcap.com/v1/cryptocurrency/quotes/latest"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Printf("Error creating CMC request: %v", err)
		return "Error creating HTTP request.", err
	}

	q := req.URL.Query()
	q.Add("symbol", strings.ToUpper(symbol))
	q.Add("convert", "USD")
	req.URL.RawQuery = q.Encode()

	apiKey := os.Getenv("CMC_API_KEY")
	if apiKey == "" {
		return "Error: CMC_API_KEY not found in .env file.", nil
	}
	req.Header.Set("X-CMC_PRO_API_KEY", apiKey)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "Error contacting CoinMarketCap API.", err
	}
	defer resp.Body.Close()

	var cryptoData CMCResponse
	if err := json.NewDecoder(resp.Body).Decode(&cryptoData); err != nil {
		return "Error processing CMC API response.", err
	}

	if cryptoData.Status.ErrorCode != 0 {
		log.Printf("CMC API Error: %s for symbol: %s", cryptoData.Status.ErrorMessage, symbol)
		return fmt.Sprintf("CMC could not find market data for symbol: %s. Error: %s", symbol, cryptoData.Status.ErrorMessage), nil
	}

	data, ok := cryptoData.Data[strings.ToUpper(symbol)]
	if !ok {
		return fmt.Sprintf("CMC could not find market data for symbol: %s. Try another symbol.", symbol), nil
	}

	priceUSD := formatCurrency(data.Quote.USD.Price)
	change24h := fmt.Sprintf("%.2f%%", data.Quote.USD.PercentChange24h)
	marketCap := formatCurrency(data.Quote.USD.MarketCap)
	circulatingSupply := formatQuantity(data.CirculatingSupply)
	totalSupply := formatQuantity(data.TotalSupply)

	responseString := fmt.Sprintf(
		"token_source:coinmarketcap;current_price_usd:%s;24h_change:%s;market_cap_usd:%s;circulating_supply:%s;total_supply:%s;name:%s",
		priceUSD,
		change24h,
		marketCap,
		circulatingSupply,
		totalSupply,
		data.Name,
	)
	return responseString, nil
}

func getDexData(tokenAddress string) (string, error) {
	url := fmt.Sprintf("https://api.dexscreener.com/latest/dex/tokens/%s", tokenAddress)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Printf("Error creating Dexscreener request: %v", err)
		return "", err
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("Dexscreener API returned status: %d for address: %s", resp.StatusCode, tokenAddress)
		return fmt.Sprintf("Dexscreener Error: API returned status %d.", resp.StatusCode), nil
	}

	var dexData DexscreenerResponse
	if err := json.NewDecoder(resp.Body).Decode(&dexData); err != nil {
		return "Error processing Dexscreener response.", err
	}

	if len(dexData.Pairs) == 0 {
		return "Dexscreener found no pairs for that token address.", nil
	}

	pair := dexData.Pairs[0]
	price, _ := strconv.ParseFloat(pair.PriceUsd, 64)

	responseString := fmt.Sprintf(
		"token_source:dexscreener;chain_id:%s;current_price_usd:%s;volume_24h:%s;fdv:%s;base_token:%s;name:%s",
		pair.ChainID,
		formatCurrency(price),
		formatCurrency(pair.Volume.H24),
		formatCurrency(pair.FDV),
		pair.BaseToken.Symbol,
		pair.BaseToken.Name,
	)
	return responseString, nil
}

func getPythData(symbol string) (string, error) {
	pythAPIKey := os.Getenv("PYTH_API_KEY")
	requestURL := PythPublicURL

	assetID := getPythAssetID(symbol)
	if assetID == "" {
		return "", fmt.Errorf("pyth_id_missing: Symbol %s is not yet mapped to a Pyth Asset ID", symbol)
	}

	if pythAPIKey != "" {
		requestURL = fmt.Sprintf("https://pyth.liquify.one/v2/updates/price/latest?api_key=%s", pythAPIKey)
	}

	url := fmt.Sprintf("%s?ids=%s", requestURL, assetID)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Printf("Error creating Pyth request: %v", err)
		return "", err
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "Error contacting Pyth API.", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("Pyth API returned status: %d for ID: %s", resp.StatusCode, assetID)
		return "", fmt.Errorf("pyth_api_error: Pyth API returned status %d", resp.StatusCode)
	}

	var pythResponse PythUpdateResponse
	if err := json.NewDecoder(resp.Body).Decode(&pythResponse); err != nil {
		return "Error processing Pyth API response.", err
	}

	if len(pythResponse.Updates) == 0 {
		return "", fmt.Errorf("pyth_data_error: No price updates found for ID: %s", assetID)
	}

	priceStr := pythResponse.Updates[0].PriceUpdate.Price
	priceFloat, err := strconv.ParseFloat(priceStr, 64)
	if err != nil {
		return "", fmt.Errorf("error parsing pyth price: %v", err)
	}

	responseString := fmt.Sprintf(
		"token_source:pyth;current_price_usd:%s;name:%s",
		formatCurrency(priceFloat),
		strings.ToUpper(symbol),
	)
	return responseString, nil
}

func getDIAData(symbol string) (string, error) {
	url := fmt.Sprintf("%s/%s/price", DIAPublicURL, strings.ToUpper(symbol))

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Printf("Error creating DIA request: %v", err)
		return "", err
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "Error contacting DIA API.", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("DIA API returned status: %d for symbol: %s", resp.StatusCode, symbol)
		return "", fmt.Errorf("dia_api_error: DIA API returned status %d", resp.StatusCode)
	}

	var cryptoData DIAResponse
	if err := json.NewDecoder(resp.Body).Decode(&cryptoData); err != nil {
		return "Error processing DIA API response.", err
	}

	priceUSD := formatCurrency(cryptoData.Price)
	change24h := fmt.Sprintf("%.2f%%", cryptoData.PriceChange)

	responseString := fmt.Sprintf(
		"token_source:dia;current_price_usd:%s;24h_change:%s;name:%s",
		priceUSD,
		change24h,
		cryptoData.Symbol,
	)
	return responseString, nil
}

// NEW: getSymbolFromAddress uses the Etherscan API to fetch the token symbol from its contract address.
func getSymbolFromAddress(tokenAddress string) (string, error) {
	apiKey := os.Getenv("ETHERSCAN_API_KEY")
	if apiKey == "" {
		return "", fmt.Errorf("ETHERSCAN_API_KEY is not set in environment")
	}

	url := fmt.Sprintf("https://api.etherscan.io/api?module=token&action=tokeninfo&contractaddress=%s&apikey=%s", tokenAddress, apiKey)

	resp, err := http.Get(url)
	if err != nil {
		return "", fmt.Errorf("error contacting Etherscan API: %v", err)
	}
	defer resp.Body.Close()

	var data EtherscanTokenInfo
	if err = json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", fmt.Errorf("error decoding Etherscan response: %v", err)
	}

	if data.Status != "1" || len(data.Result) == 0 {
		return "", fmt.Errorf("failed to retrieve symbol from Etherscan (status: %s, message: %s)", data.Status, data.Message)
	}

	return data.Result[0].Symbol, nil
}

// NEW: getDexVolatilityData
func getDexVolatilityData(tokenAddress string) (string, error) {
	url := fmt.Sprintf("%s/tokens/%s", DexScreenerBaseURL, tokenAddress)

	resp, err := http.Get(url)
	if err != nil {
		return "", fmt.Errorf("error contacting Dexscreener API: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("dexscreener API returned status: %d", resp.StatusCode)
	}

	var data DexscreenerVolatilityResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", fmt.Errorf("error decoding Dexscreener response: %v", err)
	}

	if len(data.Pairs) == 0 {
		return "", fmt.Errorf("no pairs found for token address: %s", tokenAddress)
	}

	pair := data.Pairs[0] // Use the most relevant (usually most liquid) pair

	// Format data for easy use in the main response
	output := fmt.Sprintf(
		"current_price:%s;change_m5:%.2f%%;change_h1:%.2f%%;change_h6:%.2f%%;change_h24:%.2f%%",
		formatCurrency(0), // Placeholder for formatted price
		pair.PriceChange.M5,
		pair.PriceChange.H1,
		pair.PriceChange.H6,
		pair.PriceChange.H24,
	)

	priceFloat, _ := strconv.ParseFloat(pair.PriceUsd, 64)
	output = strings.Replace(output, formatCurrency(0), formatCurrency(priceFloat), 1)

	return output, nil
}

func getGasPrice(network string) (string, error) {
	network = strings.ToLower(network)
	var baseURL string
	var apiKey string

	switch network {
	case "eth", "ethereum":
		baseURL = "https://api.etherscan.io/api"
		apiKey = os.Getenv("ETHERSCAN_API_KEY")
	case "bsc", "bnb":
		baseURL = "https://api.bscscan.com/api"
		apiKey = os.Getenv("BSCSCAN_API_KEY")
	default:
		return "", fmt.Errorf("network not supported for gas price: %s. Use 'eth' or 'bsc'", network)
	}

	if apiKey == "" {
		return "", fmt.Errorf("%s_API_KEY not set in .env file", strings.ToUpper(network))
	}

	url := fmt.Sprintf("%s?module=gastracker&action=gasoracle&apikey=%s", baseURL, apiKey)

	client := &http.Client{}
	resp, err := client.Get(url)
	if err != nil {
		return "", fmt.Errorf("error contacting %s API: %v", strings.ToUpper(network), err)
	}
	defer resp.Body.Close()

	var gasData EtherscanGasResponse
	if err := json.NewDecoder(resp.Body).Decode(&gasData); err != nil {
		return "", fmt.Errorf("error processing %s gas response: %v", strings.ToUpper(network), err)
	}

	if gasData.Status != "1" {
		return "", fmt.Errorf("%s API error: %s", strings.ToUpper(network), gasData.Message)
	}

	output := fmt.Sprintf(
		"network:%s;safe_gas:%s;propose_gas:%s;fast_gas:%s;base_fee:%s",
		network,
		gasData.Result.SafeGasPrice,
		gasData.Result.ProposeGasPrice,
		gasData.Result.FastGasPrice,
		gasData.Result.SuggestBaseFee,
	)
	return output, nil
}

func getWalletBalance(address string, network string) (string, error) {
	network = strings.ToLower(network)
	var baseURL string
	var apiKey string
	var unit string

	switch network {
	case "eth", "ethereum":
		baseURL = "https://api.etherscan.io/api"
		apiKey = os.Getenv("ETHERSCAN_API_KEY")
		unit = "ETH"
	case "bsc", "bnb":
		baseURL = "https://api.bscscan.com/api"
		apiKey = os.Getenv("BSCSCAN_API_KEY")
		unit = "BNB"
	default:
		return "", fmt.Errorf("network not supported for balance lookup: %s. Use 'eth' or 'bsc'", network)
	}

	if apiKey == "" {
		return "", fmt.Errorf("%s_API_KEY not set in .env file", strings.ToUpper(network))
	}

	url := fmt.Sprintf("%s?module=account&action=balance&address=%s&tag=latest&apikey=%s", baseURL, address, apiKey)

	client := &http.Client{}
	resp, err := client.Get(url)
	if err != nil {
		return "", fmt.Errorf("error contacting %s API: %v", strings.ToUpper(network), err)
	}
	defer resp.Body.Close()

	var balanceData EtherscanBalanceResponse
	if err := json.NewDecoder(resp.Body).Decode(&balanceData); err != nil {
		return "", fmt.Errorf("error processing %s balance response: %v", strings.ToUpper(network), err)
	}

	if balanceData.Status != "1" {
		return "", fmt.Errorf("%s API error: %s", strings.ToUpper(network), balanceData.Message)
	}

	weiBalance, err := strconv.ParseFloat(balanceData.Result, 64)
	if err != nil {
		return "", fmt.Errorf("error converting balance string to float: %v", err)
	}

	nativeBalance := weiBalance / 1000000000000000000.0

	output := fmt.Sprintf(
		"network:%s;address:%s;native_balance:%.4f;native_unit:%s",
		network,
		address,
		nativeBalance,
		unit,
	)
	return output, nil
}

func getTokenHolders(contractAddress string, network string) (string, error) {
	network = strings.ToLower(network)
	var baseURL string
	var apiKey string

	switch network {
	case "eth", "ethereum":
		baseURL = "https://api.etherscan.io/api"
		apiKey = os.Getenv("ETHERSCAN_API_KEY")
	case "bsc", "bnb":
		baseURL = "https://api.bscscan.com/api"
		apiKey = os.Getenv("BSCSCAN_API_KEY")
	default:
		return "", fmt.Errorf("network not supported for token holder lookup: %s. Use 'eth' or 'bsc'", network)
	}

	if apiKey == "" {
		return "", fmt.Errorf("%s_API_KEY not set in .env file", strings.ToUpper(network))
	}

	url := fmt.Sprintf("%s?module=token&action=tokeninfo&contractaddress=%s&apikey=%s", baseURL, contractAddress, apiKey)

	client := &http.Client{}
	resp, err := client.Get(url)
	if err != nil {
		return "", fmt.Errorf("error contacting %s API: %v", strings.ToUpper(network), err)
	}
	defer resp.Body.Close()

	var tokenData struct {
		Status  string `json:"status"`
		Message string `json:"message"`
		Result  []struct {
			TokenName   string `json:"tokenName"`
			TokenSymbol string `json:"tokenSymbol"`
			HolderCount string `json:"holders"`
		} `json:"result"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&tokenData); err != nil {
		return "", fmt.Errorf("error processing %s token info response: %v", strings.ToUpper(network), err)
	}

	if tokenData.Status != "1" || len(tokenData.Result) == 0 {
		return "", fmt.Errorf("%s API error or contract not found: %s", strings.ToUpper(network), tokenData.Message)
	}

	result := tokenData.Result[0]

	output := fmt.Sprintf(
		"network:%s;contract:%s;name:%s;symbol:%s;holder_count:%s",
		network,
		contractAddress,
		result.TokenName,
		result.TokenSymbol,
		result.HolderCount,
	)
	return output, nil
}

func getSolanaGas() (string, error) {
	requestURL := getSolanaRPCURL()

	rpcRequest := SolanaRPCRequest{
		Jsonrpc: "2.0",
		ID:      1,
		Method:  "getSlot",
		Params:  []interface{}{},
	}

	requestBody, err := json.Marshal(rpcRequest)
	if err != nil {
		return "", fmt.Errorf("error marshalling Solana RPC request: %v", err)
	}

	resp, err := http.Post(requestURL, "application/json", bytes.NewBuffer(requestBody))
	if err != nil {
		return "", fmt.Errorf("error contacting Solana RPC: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("solana RPC returned status: %d", resp.StatusCode)
	}

	var slotData SolanaSlotResponse
	if err := json.NewDecoder(resp.Body).Decode(&slotData); err != nil {
		return "", fmt.Errorf("error processing Solana slot response: %v", err)
	}

	if slotData.Result == 0 {
		return "", fmt.Errorf("solana RPC failed to return a valid slot number")
	}

	output := fmt.Sprintf(
		"network:sol;current_slot:%d;gas_proxy:low_and_flat",
		slotData.Result,
	)
	return output, nil
}

func getSolanaBalance(address string) (string, error) {
	requestURL := getSolanaRPCURL()

	rpcRequest := SolanaRPCRequest{
		Jsonrpc: "2.0",
		ID:      1,
		Method:  "getBalance",
		Params:  []interface{}{address},
	}

	requestBody, err := json.Marshal(rpcRequest)
	if err != nil {
		return "", fmt.Errorf("error marshalling Solana RPC request: %v", err)
	}

	resp, err := http.Post(requestURL, "application/json", bytes.NewBuffer(requestBody))
	if err != nil {
		return "", fmt.Errorf("error contacting Solana RPC: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("solana RPC returned status: %d", resp.StatusCode)
	}

	var balanceData SolanaBalanceResponse
	if err := json.NewDecoder(resp.Body).Decode(&balanceData); err != nil {
		return "", fmt.Errorf("error processing Solana balance response: %v", err)
	}

	lamportBalance := balanceData.Result.Value
	solBalance := lamportBalance / 1000000000.0

	output := fmt.Sprintf(
		"network:sol;address:%s;native_balance:%.4f;native_unit:SOL",
		address,
		solBalance,
	)
	return output, nil
}

// --- AGENT HANDLER (The Core Logic) ---

func (a *AllInOneAgent) ProcessTask(ctx context.Context, input string) (string, error) {
	log.Printf("Processing task: %s", input)

	// 1. Command and Input Parsing
	parts := strings.Fields(input)
	if len(parts) < 2 {
		return "Please specify a command and required input (e.g., /market [symbol], /gas [network], /wallet [address] [network], /holders [contract] [network]).", nil
	}

	command := strings.ToLower(parts[0])
	lookupTarget := parts[1]
	args := parts[1:]

	// Route to appropriate command handler
	switch command {
	// --- Utility Command Logic (/holders, /wallet, /gas) ---

	case "/holders":
		// /holders Command Logic (EVM ONLY)
		if len(args) < 2 {
			return "Please provide both the contract address and the network (e.g., /holders 0x... eth).", nil
		}
		address := args[0]
		network := strings.ToLower(args[1])

		if network == "sol" || network == "solana" {
			return "The /holders command for Solana (SPL Tokens) is not yet supported. Please use 'eth' or 'bsc'.", nil
		}

		holderResponse, err := getTokenHolders(address, network)
		if err != nil {
			return fmt.Sprintf("Error fetching token holder data: %v", err), nil
		}
		return formatHolderOutput(holderResponse), nil

	case "/wallet":
		// /wallet Command Logic
		if len(args) < 2 {
			return "Please provide both the wallet address and the network (e.g., /wallet 0x... eth or [SOL_ADDRESS] sol).", nil
		}
		address := args[0]
		network := strings.ToLower(args[1])

		var walletResponse string
		var err error

		if network == "sol" || network == "solana" {
			walletResponse, err = getSolanaBalance(address)
		} else {
			walletResponse, err = getWalletBalance(address, network)
		}

		if err != nil {
			return fmt.Sprintf("Error fetching wallet balance: %v", err), nil
		}
		return formatWalletOutput(walletResponse), nil

	case "/gas":
		// /gas Command Logic
		network := strings.ToLower(lookupTarget)

		var gasResponse string
		var err error

		if network == "sol" || network == "solana" {
			gasResponse, err = getSolanaGas()
			if err == nil {
				return formatSolanaGasOutput(gasResponse), nil
			}
		} else {
			gasResponse, err = getGasPrice(network)
			if err == nil {
				return formatGasOutput(gasResponse), nil
			}
		}

		if err != nil {
			return fmt.Sprintf("Error fetching gas price for %s: %v", lookupTarget, err), nil
		}
		return fmt.Sprintf("Network %s not supported for gas lookup.", network), nil

	// --- Price/Market Command Logic ---

	case "/price":
		// Simple Price Integrity Check (Requires Symbol)
		// Usage: /price BTC
		if len(args) == 0 {
			return "", fmt.Errorf("command '/price' requires a token symbol (e.g., /price BTC)")
		}

		targetSymbol := strings.ToUpper(args[0])

		pythResponse, _ := getPythData(targetSymbol)
		diaResponse, _ := getDIAData(targetSymbol)
		cmcResponse, _ := getCMCData(targetSymbol)

		return formatPriceIntegrity(pythResponse, diaResponse, cmcResponse, targetSymbol), nil

	case "/change":
		// Enhanced Volatility Report (Requires Contract Address)
		// Usage: /change 0x...
		if len(args) == 0 {
			return "", fmt.Errorf("command '/change' requires a token contract address (e.g., /change 0x...)")
		}

		tokenAddress := strings.TrimSpace(args[0])
		if !strings.HasPrefix(tokenAddress, "0x") {
			return "", fmt.Errorf("command '/change' requires a token contract address starting with 0x")
		}

		// 1. Get the Symbol from the Address
		symbol, err := getSymbolFromAddress(tokenAddress)
		if err != nil {
			return "", fmt.Errorf("failed to get token symbol for address: %v. Ensure you are using a valid contract address", err)
		}

		// 2. Fetch Data from 4 Sources
		pythData, _ := getPythData(symbol)
		diaData, _ := getDIAData(symbol)
		cmcData, _ := getCMCData(symbol)

		// DEX needs the full address
		dexVolatilityData, err := getDexVolatilityData(tokenAddress)
		if err != nil {
			log.Printf("Warning: Failed to get DEX volatility data: %v", err)
			dexVolatilityData = "current_price:N/A;change_m5:0%;change_h1:0%;change_h6:0%;change_h24:0%"
		}

		// 3. Format and Return
		return formatCombinedChangeReport(pythData, diaData, cmcData, dexVolatilityData, symbol), nil

	case "/market":
		cleanInput := strings.ToLower(strings.TrimSpace(lookupTarget))

		// 1. DEX Lookup (0x Contract Address is primary)
		isContractAddress := strings.HasPrefix(cleanInput, "0x") && len(cleanInput) >= 40

		if isContractAddress {
			log.Printf("Attempting Dexscreener lookup for address: %s", cleanInput)
			dexResponse, err := getDexData(cleanInput)

			if err == nil && !strings.Contains(dexResponse, "found no pairs") {
				return formatOutput(dexResponse), nil
			}

			if isContractAddress {
				return fmt.Sprintf("Could not find market data for contract address %s on Dexscreener.", lookupTarget), nil
			}
		}

		// 2. Try CEX Primary (CoinMarketCap)
		log.Printf("Attempting CoinMarketCap lookup for symbol: %s", lookupTarget)
		cmcResponse, cmcErr := getCMCData(lookupTarget)

		if cmcErr == nil && !strings.Contains(cmcResponse, "CMC could not find market data") {
			return formatOutput(cmcResponse), nil
		}

		// 3. Try CEX Failover (CoinGecko)
		log.Printf("CMC failed. Falling back to CoinGecko for symbol: %s", lookupTarget)
		coinID := getCoinID(lookupTarget)
		cgResponse, cgErr := getCoinGeckoData(coinID)

		if cgErr == nil && !strings.Contains(cgResponse, "Could not find data for") {
			return formatOutput(cgResponse), nil
		}

		// 4. Final Failure
		return fmt.Sprintf("Could not find market data for %s on any primary API (DEX, CMC, CoinGecko).", lookupTarget), nil

	default:
		return fmt.Sprintf("Unknown command '%s'. Available commands: /market, /price, /change, /gas, /wallet, /holders", command), nil
	}
}

// --- Main Function ---

func main() {
	// Forceful load of the .env file and immediate check.
	err := godotenv.Load()
	if err != nil {
		log.Printf("Warning: Could not find .env file or error loading it: %v", err)
	}

	loadedNFTID := os.Getenv("NFT_TOKEN_ID")
	log.Printf("INFO: Loaded NFT_TOKEN_ID from environment/file is: %s", loadedNFTID)

	config := agent.DefaultConfig()

	config.Name = "AIO-all in one"
	config.Description = `Autonomous Crypto Market & On-Chain Intelligence Agent.
This agent is a Specialized Financial Analysis Agent designed for real-time and historical investigation of the cryptocurrency ecosystem across multiple blockchain networks (Ethereum, BNB Chain, Solana).

It operates as a tool-augmented intelligence system, capable of autonomously accessing and synthesizing data from both off-chain financial APIs (for market dynamics) and on-chain explorers (for network and holder behavior).

Key Responsibilities and Value Proposition
The agent's primary function is to provide verified, multi-sourced data and actionable insights for market surveillance, portfolio risk assessment, and technical diligence on digital assets.`
	config.Capabilities = []string{"real-time market data", "data integrity verification", "market volatility tracking", "network transaction cost (gas fee)", "deep wallet & portfolio analysis", "token & holder diligence", "system reliability"}
	config.PrivateKey = os.Getenv("PRIVATE_KEY")
	config.NFTTokenID = loadedNFTID
	config.OwnerAddress = os.Getenv("OWNER_ADDRESS")

	enhancedAgent, err := agent.NewEnhancedAgent(&agent.EnhancedAgentConfig{
		Config:       config,
		AgentHandler: &AllInOneAgent{},
	})

	if err != nil {
		log.Fatal(err)
	}

	log.Println("Starting AIO Agent...")
	enhancedAgent.Run()
}
