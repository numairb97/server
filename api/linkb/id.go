package linkb

import (
	"encoding/base32"
	"encoding/binary"
	"errors"
	"strings"
)

var base32Encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func GenerateID(upstreamID uint, prefix string) string {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, uint64(upstreamID))

	encoded := base32Encoding.EncodeToString(buf)
	encoded = strings.TrimRight(encoded, "A")

	return prefix + strings.ToLower(encoded)
}

func DecodeID(linkbID string, prefix string) (uint, error) {
	if !strings.HasPrefix(linkbID, prefix) {
		return 0, errors.New("invalid ID prefix")
	}

	encoded := strings.TrimPrefix(linkbID, prefix)
	encoded = strings.ToUpper(encoded)

	for len(encoded)%8 != 0 {
		encoded += "A"
	}

	decoded, err := base32Encoding.DecodeString(encoded)
	if err != nil {
		return 0, err
	}

	if len(decoded) < 8 {
		padded := make([]byte, 8)
		copy(padded[8-len(decoded):], decoded)
		decoded = padded
	}

	upstreamID := binary.BigEndian.Uint64(decoded)
	return uint(upstreamID), nil
}
