#!/bin/bash
#
# WireMesh Security Scanner
# Version: 0.1.0
#
# Scans the codebase for security issues:
# 1. Hardcoded secrets (passwords, private keys, API keys)
# 2. Insecure command execution (shell string concatenation)
# 3. File permission issues (private keys not 0600)
# 4. SQL injection patterns
# 5. Insecure crypto (MD5, SHA1 for passwords)
# 6. Debug/development leftovers
# 7. Sensitive data in .env files (non-example)
# 8. Missing input validation

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

RED='\033[0;31m'
YELLOW='\033[1;33m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
NC='\033[0m'

ERRORS=0
WARNINGS=0
PASS=0

check() {
    local name="$1"
    local pattern="$2"
    local severity="${3:-error}"
    local exclude_dirs="${4:-}"

    local exclude_args=""
    for d in $exclude_dirs; do
        exclude_args="$exclude_args --exclude-dir=$d"
    done

    local matches
    matches=$(grep -rn "$pattern" "$PROJECT_ROOT" $exclude_args --include='*.go' --include='*.ts' --include='*.tsx' --include='*.js' --include='*.yaml' --include='*.yml' --include='*.json' --include='*.sh' 2>/dev/null | grep -v 'security-scan.sh' || true)

    if [[ -n "$matches" ]]; then
        if [[ "$severity" == "error" ]]; then
            echo -e "${RED}[FAIL]${NC} $name"
            echo "$matches" | head -20 | sed 's/^/  /'
            ERRORS=$((ERRORS + 1))
        else
            echo -e "${YELLOW}[WARN]${NC} $name"
            echo "$matches" | head -10 | sed 's/^/  /'
            WARNINGS=$((WARNINGS + 1))
        fi
    else
        echo -e "${GREEN}[PASS]${NC} $name"
        PASS=$((PASS + 1))
    fi
}

echo -e "${BLUE}====================================${NC}"
echo -e "${BLUE}  WireMesh Security Scanner v0.1.0${NC}"
echo -e "${BLUE}====================================${NC}"
echo ""
echo "Scanning: $PROJECT_ROOT"
echo ""

# --- 1. Hardcoded Secrets ---
echo -e "${BLUE}--- Checking for hardcoded secrets ---${NC}"
check "Private keys (BEGIN PRIVATE KEY)" "BEGIN.*PRIVATE KEY" "error" "vendor node_modules"
check "WireGuard private keys in source" "PrivateKey.*=.*[A-Za-z0-9+/]{40,}" "error" "vendor node_modules"
check "Password assignments in Go" 'password\s*[:=]\s*"[^"]{4,}"' "warn" "vendor node_modules _test.go"
check "API keys in source" 'api[_-]?key\s*[:=]\s*"[^"]{10,}"' "error" "vendor node_modules .env.example"
check "JWT secrets in source" 'jwt[_-]?secret\s*[:=]\s*"[^"]{8,}"' "error" "vendor node_modules .env.example config.go"

# --- 2. Insecure Command Execution ---
echo ""
echo -e "${BLUE}--- Checking for insecure command execution ---${NC}"
check "Shell string concatenation in exec.Command" 'exec\.Command\(.*["\x60].*\+' "error" "vendor"
check "exec.Command with /bin/sh -c" 'exec\.Command.*"/bin/sh".*"-c"' "error" "vendor"
check "exec.Command with bash -c" 'exec\.Command.*"bash".*"-c"' "error" "vendor"
check "os/exec with string formatting" 'exec\.Command\(fmt\.Sprintf' "error" "vendor"

# --- 3. SQL Injection ---
echo ""
echo -e "${BLUE}--- Checking for SQL injection patterns ---${NC}"
check "String concatenation in SQL queries" 'fmt\.Sprintf.*SELECT|fmt\.Sprintf.*INSERT|fmt\.Sprintf.*UPDATE|fmt\.Sprintf.*DELETE' "error" "vendor"
check "SQL with string + operator" '"SELECT.*" \+ |"INSERT.*" \+ |"UPDATE.*" \+ |"DELETE.*" \+ ' "error" "vendor"
check "Raw SQL without parameterized query" 'db\.Exec\("[^"]*\$\{' "error" "vendor"

# --- 4. Insecure Cryptography ---
echo ""
echo -e "${BLUE}--- Checking for insecure crypto ---${NC}"
check "MD5 usage" 'md5\.' "warn" "vendor"
check "SHA1 for passwords" 'sha1\.' "warn" "vendor"
check "DES/ECB cipher" 'des\.|cipher\.NewECB' "error" "vendor"

# --- 5. Debug/Development Leftovers ---
echo ""
echo -e "${BLUE}--- Checking for debug leftovers ---${NC}"
check "TODO/FIXME in non-test code" 'TODO|FIXME|HACK|XXX' "warn" "vendor node_modules _test.go"
check "fmt.Println debug output" 'fmt\.Println' "warn" "vendor _test.go"
check "Hardcoded localhost URLs (non-test)" 'localhost:8080|127\.0\.0\.1:8080' "warn" "vendor _test.go .env.example"

# --- 6. File Permission Issues ---
echo ""
echo -e "${BLUE}--- Checking file permissions ---${NC}"
# Check that private key files have 0600
KEY_FILES=$(find "$PROJECT_ROOT" -name "*.key" -o -name "*private*" -name "*.pem" 2>/dev/null || true)
for f in $KEY_FILES; do
    if [[ -f "$f" ]]; then
        PERMS=$(stat -c '%a' "$f" 2>/dev/null || stat -f '%Lp' "$f" 2>/dev/null || echo "000")
        if [[ "$PERMS" != "600" && "$PERMS" != "400" ]]; then
            echo -e "${RED}[FAIL]${NC} Key file has insecure permissions: $f ($PERMS)"
            ERRORS=$((ERRORS + 1))
        fi
    fi
done

# --- 7. .env Files ---
echo ""
echo -e "${BLUE}--- Checking .env files ---${NC}"
ENV_FILES=$(find "$PROJECT_ROOT" -name ".env" -not -name ".env.example" -not -path "*/vendor/*" -not -path "*/node_modules/*" 2>/dev/null || true)
if [[ -n "$ENV_FILES" ]]; then
    echo -e "${YELLOW}[WARN]${NC} Found non-example .env files (should not be committed):"
    echo "$ENV_FILES" | sed 's/^/  /'
    WARNINGS=$((WARNINGS + 1))
else
    echo -e "${GREEN}[PASS]${NC} No .env files found (only .env.example)"
    PASS=$((PASS + 1))
fi

# Check .gitignore for .env
if grep -q '\.env$' "$PROJECT_ROOT/.gitignore" 2>/dev/null; then
    echo -e "${GREEN}[PASS]${NC} .gitignore excludes .env files"
    PASS=$((PASS + 1))
else
    echo -e "${RED}[FAIL]${NC} .gitignore does not exclude .env files"
    ((ERRORS++))
fi

# --- 8. Missing Input Validation ---
echo ""
echo -e "${BLUE}--- Checking for missing input validation ---${NC}"
check "Unvalidated HTTP request body to SQL" 'r\.Body.*db\.' "warn" "vendor"
check "Missing UUID validation in handlers" 'c\.Param\("id"\).*db\.' "warn" "vendor"

# --- Summary ---
echo ""
echo -e "${BLUE}====================================${NC}"
echo -e "${BLUE}  Security Scan Summary${NC}"
echo -e "${BLUE}====================================${NC}"
echo ""
echo -e "  ${GREEN}Passed:    $PASS${NC}"
echo -e "  ${YELLOW}Warnings:  $WARNINGS${NC}"
echo -e "  ${RED}Errors:    $ERRORS${NC}"
echo ""

if [[ $ERRORS -gt 0 ]]; then
    echo -e "${RED}FAILED: $ERRORS security issues found.${NC}"
    exit 1
fi

if [[ $WARNINGS -gt 0 ]]; then
    echo -e "${YELLOW}PASSED with $WARNINGS warnings.${NC}"
    exit 0
fi

echo -e "${GREEN}All checks passed!${NC}"
exit 0
