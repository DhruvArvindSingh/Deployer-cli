package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/briandowns/spinner"
	"github.com/spf13/cobra"
)

type Config struct {
	Token string `json:"token"`
	Email string `json:"email"`
}

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Authenticate with DeployNet",
	Long:  "Open browser to authenticate with GitHub or Google OAuth",
	RunE:  runLogin,
}

func runLogin(cmd *cobra.Command, args []string) error {
	printBanner()
	printInfo("Starting authentication flow...")
	
	// Start local server to receive token
	tokenChan := make(chan string, 1)
	server := startCallbackServer(tokenChan)
	defer server.Shutdown(context.Background())
	
	// Open browser to auth page
	authURL := "http://localhost:3000"
	printInfo(fmt.Sprintf("Opening browser to: %s", authURL))
	printInfo("Please log in with GitHub or Google")
	
	if err := openBrowser(authURL); err != nil {
		printWarning("Could not open browser automatically")
		fmt.Printf("\nPlease open this URL manually: %s\n\n", authURL)
	}
	
	// Wait for token with timeout
	s := spinner.New(spinner.CharSets[14], 100*time.Millisecond)
	s.Suffix = " Waiting for authentication..."
	s.Start()
	
	select {
	case token := <-tokenChan:
		s.Stop()
		printSuccess("Authentication successful!")
		
		// Save token to config
		if err := saveConfig(token); err != nil {
			return fmt.Errorf("failed to save config: %w", err)
		}
		
		printSuccess("Token saved to ~/.deployer/config.json")
		fmt.Printf("\n%s You're ready to deploy! Run %s to get started.\n\n", 
			green("🚀"), bold("deployer deploy"))
		return nil
		
	case <-time.After(5 * time.Minute):
		s.Stop()
		return fmt.Errorf("authentication timeout - please try again")
	}
}

func startCallbackServer(tokenChan chan string) *http.Server {
	mux := http.NewServeMux()
	
	mux.HandleFunc("/auth/callback", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Token string `json:"token"`
		}
		
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request", http.StatusBadRequest)
			return
		}
		
		tokenChan <- req.Token
		
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"success": true})
	})
	
	server := &http.Server{
		Addr:    ":5000",
		Handler: mux,
	}
	
	go server.ListenAndServe()
	return server
}

func saveConfig(token string) error {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	
	configDir := filepath.Join(homeDir, ".deployer")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return err
	}
	
	config := Config{
		Token: token,
	}
	
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	
	configPath := filepath.Join(configDir, "config.json")
	return os.WriteFile(configPath, data, 0600)
}

func loadConfig() (*Config, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	
	configPath := filepath.Join(homeDir, ".deployer", "config.json")
	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("not authenticated - run 'deployer login' first")
		}
		return nil, err
	}
	
	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, err
	}
	
	return &config, nil
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	
	switch runtime.GOOS {
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return fmt.Errorf("unsupported platform")
	}
	
	return cmd.Start()
}

func promptUser(prompt string) string {
	fmt.Print(prompt)
	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	return strings.TrimSpace(input)
}
