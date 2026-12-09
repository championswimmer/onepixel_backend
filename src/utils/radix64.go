package utils

import "onepixel_backend/common/radix64"

const Alphabet = radix64.Alphabet

var AlphabetIndex = radix64.AlphabetIndex

const MaxSafeStringLength = radix64.MaxSafeStringLength

// MaxSafeNumber is the largest 64-bit number that can be represented in radix64
// 64^10 < 2^64, but 64^11 > 2^64
const MaxSafeNumber = radix64.MaxSafeNumber

type Radix64Error = radix64.Radix64Error

var Radix64TooLargeNumberError = radix64.Radix64TooLargeNumberError
var Radix64StringTooLongError = radix64.Radix64StringTooLongError

func Radix64Encode(number uint64) (string, error) {
	return radix64.Encode(number)
}

func Radix64Decode(str string) (uint64, error) {
	return radix64.Decode(str)
}
