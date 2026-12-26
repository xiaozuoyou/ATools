package randomfeature

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"atools/internal/feature"
	"atools/internal/version"
)

const (
	FeatureID   = "random"
	accentColor = "#8B5CF6"

	lowerChars  = "abcdefghijklmnopqrstuvwxyz"
	lowerClean  = "abcdefghjkmnpqrstuvwxyz"
	upperChars  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	upperClean  = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	digitChars  = "0123456789"
	digitClean  = "23456789"
	symbolChars = "!@#$%^&*()-_=+[]{}?"
	symbolClean = "!@#$%&*-_+=?"
)

// PasswordOptions controls interactive random password generation.
type PasswordOptions struct {
	Length         int
	Lower          bool
	Upper          bool
	Digits         bool
	Symbols        bool
	ExcludeSimilar bool
}

// DefaultPasswordOptions returns balanced defaults for password generation.
func DefaultPasswordOptions() PasswordOptions {
	return PasswordOptions{
		Length:         16,
		Lower:          true,
		Upper:          true,
		Digits:         true,
		Symbols:        true,
		ExcludeSimilar: true,
	}
}

// StrengthInfo summarizes estimated password strength from entropy bits.
type StrengthInfo struct {
	Level int // 1=弱, 2=中, 3=强, 4=极强
	Label string
	Bits  int
}

func charPools(opts PasswordOptions) []string {
	var pools []string
	if opts.Lower {
		if opts.ExcludeSimilar {
			pools = append(pools, lowerClean)
		} else {
			pools = append(pools, lowerChars)
		}
	}
	if opts.Upper {
		if opts.ExcludeSimilar {
			pools = append(pools, upperClean)
		} else {
			pools = append(pools, upperChars)
		}
	}
	if opts.Digits {
		if opts.ExcludeSimilar {
			pools = append(pools, digitClean)
		} else {
			pools = append(pools, digitChars)
		}
	}
	if opts.Symbols {
		if opts.ExcludeSimilar {
			pools = append(pools, symbolClean)
		} else {
			pools = append(pools, symbolChars)
		}
	}
	if len(pools) == 0 {
		pools = append(pools, lowerClean, digitClean)
	}
	return pools
}

// GeneratePassword builds a cryptographically random password honoring opts.
func GeneratePassword(opts PasswordOptions) string {
	length := max(4, min(opts.Length, 128))
	pools := charPools(opts)
	combined := strings.Join(pools, "")

	out := make([]byte, 0, length)
	// Guarantee at least one character from each selected character class when length allows.
	if length >= len(pools) {
		for _, pool := range pools {
			out = append(out, pickByte(pool))
		}
	}
	for len(out) < length {
		out = append(out, pickByte(combined))
	}
	shuffleBytes(out)
	return string(out)
}

// EvaluateStrength estimates password entropy and maps it to a 4-level strength badge.
func EvaluateStrength(opts PasswordOptions) StrengthInfo {
	length := max(4, min(opts.Length, 128))
	poolSize := 0
	for _, p := range charPools(opts) {
		poolSize += len(p)
	}
	bits := 0
	if poolSize > 1 {
		bits = int(math.Round(float64(length) * math.Log2(float64(poolSize))))
	}
	switch {
	case bits < 40:
		return StrengthInfo{Level: 1, Label: "弱", Bits: bits}
	case bits < 60:
		return StrengthInfo{Level: 2, Label: "中", Bits: bits}
	case bits < 85:
		return StrengthInfo{Level: 3, Label: "强", Bits: bits}
	default:
		return StrengthInfo{Level: 4, Label: "极强", Bits: bits}
	}
}

// GenerateIntList generates count random integers within [low, high].
func GenerateIntList(low, high int64, count int) string {
	if low > high {
		low, high = high, low
	}
	count = max(1, min(count, 20))
	if count == 1 {
		return strconv.FormatInt(randIntRange(low, high), 10)
	}
	parts := make([]string, count)
	for i := range count {
		parts[i] = strconv.FormatInt(randIntRange(low, high), 10)
	}
	return strings.Join(parts, ", ")
}

// GenerateUUID generates a UUID v4 with optional uppercase and dash removal.
func GenerateUUID(upper, noDash bool) string {
	v := newUUIDv4()
	if noDash {
		v = strings.ReplaceAll(v, "-", "")
	}
	if upper {
		v = strings.ToUpper(v)
	}
	return v
}

// GenerateHex generates a random hex string of exact character length.
func GenerateHex(chars int, upper bool) string {
	chars = max(2, min(chars, 128))
	val := randomHex((chars + 1) / 2)[:chars]
	if upper {
		val = strings.ToUpper(val)
	}
	return val
}

func pickByte(pool string) byte {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(len(pool))))
	if err != nil {
		return pool[0]
	}
	return pool[n.Int64()]
}

func shuffleBytes(b []byte) {
	for i := len(b) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			continue
		}
		j := int(n.Int64())
		b[i], b[j] = b[j], b[i]
	}
}

var diceIconSVG = []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="8.5" cy="8.5" r="1" fill="currentColor"/><circle cx="15.5" cy="8.5" r="1" fill="currentColor"/><circle cx="12" cy="12" r="1" fill="currentColor"/><circle cx="8.5" cy="15.5" r="1" fill="currentColor"/><circle cx="15.5" cy="15.5" r="1" fill="currentColor"/></svg>`,
)

const passwordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%&*-_"

// Feature generates cryptographically random integers, UUIDs, passwords, and hex tokens.
type Feature struct {
	copyText func(string) error
}

// New creates the random generator feature.
func New(copyText func(string) error) *Feature {
	return &Feature{copyText: copyText}
}

// Meta describes the random generator tool.
func (f *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          FeatureID,
		Name:        "随机数生成",
		Description: "生成随机整数、6 位验证码、UUID 与强密码",
		Version:     version.Current,
		Keywords:    []string{"随机数", "随机数生成", "随机", "密码", "uuid", "random", "rand", "pwd", "password", "sjs"},
		Placeholder: "范围如 1-100 / uuid / pwd",
		IconSVG:     diceIconSVG,
		Color:       accentColor,
	}
}

// Match returns nil; Registry handles matching the feature by name/keywords.
func (f *Feature) Match(string) []feature.Result {
	return nil
}

// MatchScoped generates ready-to-copy random outputs matching query.
func (f *Feature) MatchScoped(query string) []feature.Result {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return []feature.Result{
			f.copyResult("int-100", strconv.FormatInt(randIntRange(1, 100), 10), "随机整数（1 ~ 100）", 100),
			f.copyResult("code-6", fmt.Sprintf("%06d", randIntRange(0, 999999)), "6 位随机数字码", 95),
			f.copyResult("uuid", newUUIDv4(), "UUID v4", 90),
			f.copyResult("pwd-16", randomPassword(16), "16 位随机密码", 85),
			f.copyResult("hex-32", randomHex(16), "32 位 Hex 字符串", 80),
		}
	}

	lower := strings.ToLower(trimmed)
	fields := strings.Fields(lower)

	if fields[0] == "uuid" {
		return []feature.Result{
			f.copyResult("uuid-1", newUUIDv4(), "UUID v4", 100),
			f.copyResult("uuid-2", strings.ReplaceAll(newUUIDv4(), "-", ""), "UUID v4（无连字符）", 90),
		}
	}

	if fields[0] == "pwd" || fields[0] == "password" || fields[0] == "密码" {
		n := 16
		if len(fields) > 1 {
			if parsed, err := strconv.Atoi(fields[1]); err == nil && parsed >= 4 && parsed <= 128 {
				n = parsed
			}
		}
		return []feature.Result{
			f.copyResult("pwd-1", randomPassword(n), fmt.Sprintf("%d 位随机密码", n), 100),
			f.copyResult("pwd-2", randomPassword(n), fmt.Sprintf("%d 位随机密码（备选）", n), 90),
		}
	}

	if fields[0] == "hex" {
		chars := 32
		if len(fields) > 1 {
			if parsed, err := strconv.Atoi(fields[1]); err == nil && parsed >= 2 && parsed <= 128 {
				chars = parsed
			}
		}
		bytesNeeded := (chars + 1) / 2
		val := randomHex(bytesNeeded)[:chars]
		return []feature.Result{
			f.copyResult("hex-1", val, fmt.Sprintf("%d 位 Hex 字符串", chars), 100),
		}
	}

	if low, high, ok := parseRange(trimmed); ok {
		single := strconv.FormatInt(randIntRange(low, high), 10)
		batch := make([]string, 5)
		for i := range batch {
			batch[i] = strconv.FormatInt(randIntRange(low, high), 10)
		}
		return []feature.Result{
			f.copyResult("range-1", single, fmt.Sprintf("随机整数（%d ~ %d）", low, high), 100),
			f.copyResult("range-5", strings.Join(batch, ", "), fmt.Sprintf("5 个随机整数（%d ~ %d）", low, high), 90),
		}
	}

	return nil
}

func (f *Feature) copyResult(id, value, subtitle string, score int) feature.Result {
	return feature.Result{
		ID:        FeatureID + ":" + id,
		FeatureID: FeatureID,
		Kind:      feature.ResultAction,
		Title:     value,
		Subtitle:  subtitle,
		Meta:      "复制",
		IconSVG:   diceIconSVG,
		IconColor: accentColor,
		Score:     score,
		Execute: func() error {
			if f.copyText == nil {
				return nil
			}
			return f.copyText(value)
		},
	}
}

func parseRange(raw string) (int64, int64, bool) {
	// Support "min-max", "min~max", "min max", or single positive "max" (meaning 1..max).
	sep := strings.NewReplacer("~", " ", "～", " ", ",", " ").Replace(raw)
	fields := strings.Fields(sep)
	if len(fields) == 1 && strings.Contains(fields[0], "-") && !strings.HasPrefix(fields[0], "-") {
		parts := strings.Split(fields[0], "-")
		if len(parts) == 2 {
			fields = parts
		}
	}
	if len(fields) == 1 {
		n, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil || n < 1 {
			return 0, 0, false
		}
		return 1, n, true
	}
	if len(fields) == 2 {
		a, err1 := strconv.ParseInt(fields[0], 10, 64)
		b, err2 := strconv.ParseInt(fields[1], 10, 64)
		if err1 != nil || err2 != nil {
			return 0, 0, false
		}
		if a > b {
			a, b = b, a
		}
		return a, b, true
	}
	return 0, 0, false
}

func randIntRange(low, high int64) int64 {
	if low >= high {
		return low
	}
	span := new(big.Int).Sub(big.NewInt(high), big.NewInt(low))
	span.Add(span, big.NewInt(1))
	n, err := rand.Int(rand.Reader, span)
	if err != nil {
		return low
	}
	return low + n.Int64()
}

func newUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func randomPassword(length int) string {
	out := make([]byte, length)
	maxIdx := big.NewInt(int64(len(passwordAlphabet)))
	for i := range length {
		n, err := rand.Int(rand.Reader, maxIdx)
		if err != nil {
			out[i] = passwordAlphabet[0]
			continue
		}
		out[i] = passwordAlphabet[n.Int64()]
	}
	return string(out)
}

func randomHex(numBytes int) string {
	b := make([]byte, numBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
