package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// handleTest runs tests with various options
func handleTest(args []string) {
	config := TestConfig{
		Package:    "./...",
		Verbose:    false,
		Coverage:   false,
		CoverHTML:  false,
		Watch:      false,
		Race:       false,
		Short:      false,
		Run:        "",
		Count:      1,
		Timeout:    "5m",
		Functional: false,
		UAT:        false,
		Smoke:      false,
		Tags:       []string{},
		FailFast:   false,
		Parallel:   0,
		Json:       false,
	}

	// Parse flags
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-v", "--verbose":
			config.Verbose = true
		case "-c", "--coverage":
			config.Coverage = true
		case "--cover-html":
			config.Coverage = true
			config.CoverHTML = true
		case "-w", "--watch":
			config.Watch = true
		case "--race":
			config.Race = true
		case "--short":
			config.Short = true
		case "--functional":
			config.Functional = true
		case "--uat":
			config.UAT = true
		case "--smoke":
			config.Smoke = true
			config.Tags = append(config.Tags, "smoke")
		case "--fail-fast":
			config.FailFast = true
		case "--json":
			config.Json = true
		case "-r", "--run":
			if i+1 < len(args) {
				config.Run = args[i+1]
				i++
			}
		case "--tags":
			if i+1 < len(args) {
				config.Tags = append(config.Tags, strings.Split(args[i+1], ",")...)
				i++
			}
		case "-p", "--parallel":
			if i+1 < len(args) {
				fmt.Sscanf(args[i+1], "%d", &config.Parallel)
				i++
			}
		case "--count":
			if i+1 < len(args) {
				fmt.Sscanf(args[i+1], "%d", &config.Count)
				i++
			}
		case "--timeout":
			if i+1 < len(args) {
				config.Timeout = args[i+1]
				i++
			}
		case "-h", "--help":
			printTestUsage()
			return
		default:
			if !strings.HasPrefix(args[i], "-") {
				config.Package = args[i]
			}
		}
	}

	if config.Watch {
		runWatchMode(config)
	} else if config.UAT {
		runUATTests(config)
	} else if config.Functional {
		runFunctionalTests(config)
	} else {
		runTests(config)
	}
}

// TestConfig holds test configuration
type TestConfig struct {
	Package    string
	Verbose    bool
	Coverage   bool
	CoverHTML  bool
	Watch      bool
	Race       bool
	Short      bool
	Run        string
	Count      int
	Timeout    string
	Functional bool
	UAT        bool
	Smoke      bool
	Tags       []string
	FailFast   bool
	Parallel   int
	Json       bool
}

func printTestUsage() {
	fmt.Fprintf(os.Stderr, `Usage: godo test [options] [package]

Options:
  -v, --verbose        Verbose output
  -c, --coverage       Generate coverage report
  --cover-html         Generate HTML coverage report
  -w, --watch          Watch for changes and re-run tests
  --race               Enable race detector
  --short              Run only short tests (skip long-running tests)
  --functional         Run functional/integration tests
  --uat                Run User Acceptance Tests (BDD-style)
  --smoke              Run smoke tests only (quick validation)
  --tags <t1,t2>       Filter tests by tags (for UAT)
  --fail-fast          Stop on first failure
  -p, --parallel <n>   Run n tests in parallel
  --json               Output results in JSON format
  -r, --run <regex>    Run only tests matching regex
  --count <n>          Run tests n times (default: 1)
  --timeout <dur>      Test timeout (default: 5m)
  -h, --help           Show this help

Test Categories:
  Unit Tests       - Fast, isolated tests (default)
  Functional Tests - Integration tests with database (--functional)
  UAT Tests        - User acceptance/BDD-style tests (--uat)
  Smoke Tests      - Quick validation tests (--smoke)

Examples:
  godo test                           Run all unit tests
  godo test -v                        Run tests with verbose output
  godo test -c                        Run tests with coverage
  godo test --cover-html              Generate HTML coverage report
  godo test ./internal/api/rest       Test specific package
  godo test -r TestCreate             Run tests matching "TestCreate"
  godo test --functional              Run functional tests
  godo test --uat                     Run UAT tests
  godo test --uat --tags smoke        Run UAT tests tagged with 'smoke'
  godo test --smoke                   Run smoke tests
  godo test --race -v                 Run with race detector
  godo test --fail-fast               Stop on first failure
  godo test -w                        Watch mode (re-run on changes)
`)
}

func runTests(config TestConfig) {
	setTestEnv()

	cmdArgs := buildTestArgs(config)

	fmt.Printf("Running: go %s\n", strings.Join(cmdArgs, " "))
	printSeparator()

	startTime := time.Now()
	cmd := exec.Command("go", cmdArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()

	err := cmd.Run()
	duration := time.Since(startTime)

	printSeparator()
	fmt.Printf("Duration: %s\n", duration.Round(time.Millisecond))

	// Generate HTML coverage if requested
	if config.CoverHTML && config.Coverage {
		generateCoverageReport()
	}

	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		os.Exit(1)
	}
}

func runFunctionalTests(config TestConfig) {
	setTestEnv()

	fmt.Println("╔══════════════════════════════════════════════════════════╗")
	fmt.Println("║           FUNCTIONAL / INTEGRATION TESTS                 ║")
	fmt.Println("╚══════════════════════════════════════════════════════════╝")
	fmt.Println()

	// Find functional test files
	functionalTests := findTestFiles("functional", "integration")

	if len(functionalTests) == 0 {
		fmt.Println("No functional test files found.")
		fmt.Println("Functional tests should be named *_functional_test.go or *_integration_test.go")
		return
	}

	fmt.Printf("Found %d packages with functional tests\n", len(functionalTests))
	printSeparator()

	// Run tests for each package
	totalPassed := 0
	totalFailed := 0
	startTime := time.Now()

	for _, pkg := range functionalTests {
		result := runPackageTests(pkg, config)
		if result {
			totalPassed++
		} else {
			totalFailed++
			if config.FailFast {
				break
			}
		}
	}

	duration := time.Since(startTime)

	printSeparator()
	fmt.Println()
	fmt.Printf("Results: %d passed, %d failed (%s)\n", totalPassed, totalFailed, duration.Round(time.Millisecond))

	if totalFailed > 0 {
		os.Exit(1)
	}
}

func runUATTests(config TestConfig) {
	setTestEnv()

	fmt.Println("╔══════════════════════════════════════════════════════════╗")
	fmt.Println("║           USER ACCEPTANCE TESTS (UAT)                    ║")
	fmt.Println("╚══════════════════════════════════════════════════════════╝")
	fmt.Println()

	// Find UAT test files
	uatTests := findTestFiles("uat")

	if len(uatTests) == 0 {
		fmt.Println("No UAT test files found.")
		fmt.Println("UAT tests should be named *_uat_test.go or uat_*_test.go")
		return
	}

	fmt.Printf("Found %d packages with UAT tests\n", len(uatTests))

	if len(config.Tags) > 0 {
		fmt.Printf("Filtering by tags: %s\n", strings.Join(config.Tags, ", "))
	}

	printSeparator()

	// Build run pattern for UAT tests
	runPattern := "TestUAT"
	if config.Run != "" {
		runPattern = config.Run
	}

	// Run tests
	totalPassed := 0
	totalFailed := 0
	startTime := time.Now()

	for _, pkg := range uatTests {
		config.Run = runPattern
		result := runPackageTests(pkg, config)
		if result {
			totalPassed++
		} else {
			totalFailed++
			if config.FailFast {
				break
			}
		}
	}

	duration := time.Since(startTime)

	printSeparator()
	fmt.Println()
	fmt.Printf("UAT Results: %d passed, %d failed (%s)\n", totalPassed, totalFailed, duration.Round(time.Millisecond))

	if totalFailed > 0 {
		os.Exit(1)
	}
}

func runWatchMode(config TestConfig) {
	fmt.Println("╔══════════════════════════════════════════════════════════╗")
	fmt.Println("║                    WATCH MODE                            ║")
	fmt.Println("╚══════════════════════════════════════════════════════════╝")
	fmt.Println()
	fmt.Println("Watching for file changes... (Ctrl+C to exit)")
	fmt.Println()

	lastRun := time.Now()
	config.Watch = false // Prevent recursive watch

	// Initial run
	runTests(config)

	// Watch for changes
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		changed := checkForChanges(lastRun)
		if changed {
			fmt.Println()
			fmt.Println("Changes detected, re-running tests...")
			fmt.Println()
			lastRun = time.Now()
			runTests(config)
		}
	}
}

func buildTestArgs(config TestConfig) []string {
	cmdArgs := []string{"test"}

	// Add package
	cmdArgs = append(cmdArgs, config.Package)

	// Add flags
	if config.Verbose {
		cmdArgs = append(cmdArgs, "-v")
	}

	if config.Coverage {
		cmdArgs = append(cmdArgs, "-coverprofile=coverage.out")
		cmdArgs = append(cmdArgs, "-covermode=atomic")
	}

	if config.Race {
		cmdArgs = append(cmdArgs, "-race")
	}

	if config.Short {
		cmdArgs = append(cmdArgs, "-short")
	}

	if config.FailFast {
		cmdArgs = append(cmdArgs, "-failfast")
	}

	if config.Parallel > 0 {
		cmdArgs = append(cmdArgs, fmt.Sprintf("-parallel=%d", config.Parallel))
	}

	if config.Json {
		cmdArgs = append(cmdArgs, "-json")
	}

	if config.Run != "" {
		cmdArgs = append(cmdArgs, "-run", config.Run)
	}

	if config.Count != 1 {
		cmdArgs = append(cmdArgs, fmt.Sprintf("-count=%d", config.Count))
	}

	cmdArgs = append(cmdArgs, fmt.Sprintf("-timeout=%s", config.Timeout))

	return cmdArgs
}

func runPackageTests(pkg string, config TestConfig) bool {
	cmdArgs := []string{"test", "./" + pkg}

	if config.Verbose {
		cmdArgs = append(cmdArgs, "-v")
	}

	if config.Run != "" {
		cmdArgs = append(cmdArgs, "-run", config.Run)
	}

	if config.FailFast {
		cmdArgs = append(cmdArgs, "-failfast")
	}

	cmdArgs = append(cmdArgs, fmt.Sprintf("-count=%d", config.Count))
	cmdArgs = append(cmdArgs, fmt.Sprintf("-timeout=%s", config.Timeout))

	fmt.Printf("\n📦 Testing %s...\n", pkg)

	cmd := exec.Command("go", cmdArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()

	err := cmd.Run()
	if err != nil {
		fmt.Printf("   ❌ FAILED\n")
		return false
	}

	fmt.Printf("   ✅ PASSED\n")
	return true
}

func findTestFiles(patterns ...string) []string {
	testPackages := make(map[string]bool)

	filepath.Walk("./internal", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.HasSuffix(info.Name(), "_test.go") {
			for _, pattern := range patterns {
				if strings.Contains(strings.ToLower(info.Name()), pattern) {
					dir := filepath.Dir(path)
					testPackages[dir] = true
					break
				}
			}
		}
		return nil
	})

	// Also check modules
	filepath.Walk("./modules", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.HasSuffix(info.Name(), "_test.go") {
			for _, pattern := range patterns {
				if strings.Contains(strings.ToLower(info.Name()), pattern) {
					dir := filepath.Dir(path)
					testPackages[dir] = true
					break
				}
			}
		}
		return nil
	})

	result := make([]string, 0, len(testPackages))
	for pkg := range testPackages {
		result = append(result, pkg)
	}

	return result
}

func checkForChanges(since time.Time) bool {
	changed := false

	filepath.Walk(".", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip hidden directories and vendor
		if info.IsDir() && (strings.HasPrefix(info.Name(), ".") || info.Name() == "vendor") {
			return filepath.SkipDir
		}

		// Check Go files
		if !info.IsDir() && strings.HasSuffix(info.Name(), ".go") {
			if info.ModTime().After(since) {
				changed = true
				return filepath.SkipAll
			}
		}

		return nil
	})

	return changed
}

func generateCoverageReport() {
	if _, err := os.Stat("coverage.out"); err != nil {
		return
	}

	fmt.Println()
	printSeparator()
	fmt.Println("COVERAGE REPORT")
	printSeparator()

	// Generate HTML report
	htmlCmd := exec.Command("go", "tool", "cover", "-html=coverage.out", "-o", "coverage.html")
	htmlCmd.Run()
	fmt.Println("HTML report generated: coverage.html")
	fmt.Println()

	// Print coverage summary with highlighting
	funcCmd := exec.Command("go", "tool", "cover", "-func=coverage.out")
	output, _ := funcCmd.Output()

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "total:") {
			// Extract percentage
			re := regexp.MustCompile(`(\d+\.\d+)%`)
			match := re.FindStringSubmatch(line)
			if len(match) > 1 {
				var pct float64
				fmt.Sscanf(match[1], "%f", &pct)

				// Color code based on coverage
				var emoji string
				if pct >= 80 {
					emoji = "✅"
				} else if pct >= 60 {
					emoji = "⚠️"
				} else {
					emoji = "❌"
				}

				fmt.Printf("%s Total Coverage: %.1f%%\n", emoji, pct)
			}
		}
	}

	// Show per-package coverage
	fmt.Println()
	fmt.Println("Per-package coverage:")

	// Parse coverage file for package breakdown
	file, err := os.Open("coverage.out")
	if err != nil {
		return
	}
	defer file.Close()

	packages := make(map[string]struct {
		covered int
		total   int
	})

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "mode:") {
			continue
		}

		parts := strings.Fields(line)
		if len(parts) >= 3 {
			filePath := strings.Split(parts[0], ":")[0]
			pkg := filepath.Dir(filePath)

			var stmts, count int
			fmt.Sscanf(parts[1], "%d", &stmts)
			fmt.Sscanf(parts[2], "%d", &count)

			stats := packages[pkg]
			stats.total += stmts
			if count > 0 {
				stats.covered += stmts
			}
			packages[pkg] = stats
		}
	}

	for pkg, stats := range packages {
		if stats.total > 0 {
			pct := float64(stats.covered) / float64(stats.total) * 100
			var emoji string
			if pct >= 80 {
				emoji = "✅"
			} else if pct >= 60 {
				emoji = "⚠️"
			} else {
				emoji = "❌"
			}
			shortPkg := strings.TrimPrefix(pkg, "github.com/buya-v/godo/")
			fmt.Printf("  %s %s: %.1f%%\n", emoji, shortPkg, pct)
		}
	}
}

func printSeparator() {
	fmt.Println(strings.Repeat("─", 60))
}

func setTestEnv() {
	// Set test database environment variables
	envVars := map[string]string{
		"TEST_DB_HOST":     getEnvOrDefault("TEST_DB_HOST", "localhost"),
		"TEST_DB_PORT":     getEnvOrDefault("TEST_DB_PORT", "5433"),
		"TEST_DB_USER":     getEnvOrDefault("TEST_DB_USER", "godo"),
		"TEST_DB_PASSWORD": getEnvOrDefault("TEST_DB_PASSWORD", "godo"),
		"TEST_DB_NAME":     getEnvOrDefault("TEST_DB_NAME", "godo_test"),
	}

	for k, v := range envVars {
		os.Setenv(k, v)
	}
}

func getEnvOrDefault(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}
