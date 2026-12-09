package radix64

import "strings"

const Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz-_"

var AlphabetIndex = map[rune]uint64{}

const MaxSafeStringLength = 10

// MaxSafeNumber is the largest 64-bit number that can be represented in radix64.
// 64^10 < 2^64, but 64^11 > 2^64.
const MaxSafeNumber = 1152921504606846976 // 64^10

type Radix64Error struct {
	message string
}

func (e *Radix64Error) Error() string {
	return e.message
}

var Radix64TooLargeNumberError = &Radix64Error{"Number greater than 1152921504606846976"}
var Radix64StringTooLongError = &Radix64Error{"String longer than 10 characters"}

func init() {
	for i, c := range Alphabet {
		AlphabetIndex[c] = uint64(i)
	}
}

func Encode(number uint64) (string, error) {
	if number > MaxSafeNumber {
		return "", Radix64TooLargeNumberError
	}
	if number == 0 {
		return "0", nil
	}
	var result []byte
	for number > 0 {
		result = append(result, Alphabet[number%64])
		number /= 64
	}
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return string(result), nil
}

func Decode(str string) (uint64, error) {
	if len(str) > MaxSafeStringLength {
		return 0, Radix64StringTooLongError
	}

	var result uint64
	for _, c := range str {
		result *= 64
		result += AlphabetIndex[c]
	}
	return result, nil
}

// IsValidToken reports whether token is a non-empty radix64 string of at most MaxSafeStringLength characters.
func IsValidToken(token string) bool {
	if token == "" || len(token) > MaxSafeStringLength {
		return false
	}
	for _, char := range token {
		if _, ok := AlphabetIndex[char]; !ok {
			return false
		}
	}
	return true
}

// IsValidShortCode reports whether code is a valid radix64 short code.
func IsValidShortCode(code string) bool {
	return IsValidToken(code)
}

// IsValidGroupName reports whether group is a valid URL group name (radix64 token not starting with '0').
func IsValidGroupName(group string) bool {
	if strings.HasPrefix(group, "0") {
		return false
	}
	return IsValidToken(group)
}
