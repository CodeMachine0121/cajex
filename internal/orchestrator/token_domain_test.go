package orchestrator

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var tokenSecret = []byte("0123456789abcdef0123456789abcdef")

func newTestKey(t *testing.T) AgentTokenKeyDomain {
	t.Helper()
	key, err := NewAgentTokenKeyDomain(tokenSecret)
	require.NoError(t, err)
	return key
}

func TestNewAgentTokenKeyDomain(t *testing.T) {
	tests := []struct {
		name          string
		secret        []byte
		expectedError error
	}{
		{name: "Success: 32 bytes", secret: tokenSecret},
		{name: "Fail: 31 bytes", secret: tokenSecret[:31], expectedError: ErrSecretTooShort},
		{name: "Fail: no secret", expectedError: ErrSecretTooShort},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewAgentTokenKeyDomain(tt.secret)

			assert.ErrorIs(t, err, tt.expectedError)
		})
	}
}

func TestAgentTokenKeyDomain_IssueAndVerify(t *testing.T) {
	key := newTestKey(t)
	issuedAt := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	claims := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1", SpawnDepth: 1, ExpiresAt: issuedAt.Add(TokenLifetime)}
	token := key.Issue(claims)

	tests := []struct {
		name          string
		token         string
		now           time.Time
		expected      AgentTokenClaimsVo
		expectedError error
	}{
		{name: "Success: a fresh token carries project, agent and depth", token: token, now: issuedAt, expected: claims},
		{name: "Success: a token six days old is still accepted", token: token, now: issuedAt.Add(6 * 24 * time.Hour), expected: claims},
		{name: "Fail: a token eight days old is expired", token: token, now: issuedAt.Add(8 * 24 * time.Hour), expectedError: ErrAgentTokenInvalid},
		{name: "Fail: a token is expired at the very second it runs out", token: token, now: claims.ExpiresAt, expectedError: ErrAgentTokenInvalid},
		{name: "Fail: no token", token: "", now: issuedAt, expectedError: ErrAgentTokenInvalid},
		{name: "Fail: wrong shape", token: "v1.only-two", now: issuedAt, expectedError: ErrAgentTokenInvalid},
		{name: "Fail: other version", token: "v2." + strings.TrimPrefix(token, "v1."), now: issuedAt, expectedError: ErrAgentTokenInvalid},
		{name: "Fail: payload is not base64", token: "v1.!!!." + strings.Split(token, ".")[2], now: issuedAt, expectedError: ErrAgentTokenInvalid},
		{name: "Fail: signature is not base64", token: "v1." + strings.Split(token, ".")[1] + ".!!!", now: issuedAt, expectedError: ErrAgentTokenInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			verified, err := key.Verify(tt.token, tt.now)

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expected.ProjectID, verified.ProjectID)
			assert.Equal(t, tt.expected.AgentID, verified.AgentID)
			assert.Equal(t, tt.expected.SpawnDepth, verified.SpawnDepth)
			if tt.expectedError == nil {
				assert.True(t, tt.expected.ExpiresAt.Equal(verified.ExpiresAt))
			}
		})
	}

	t.Run("Fail: a token with any one character changed is refused", func(t *testing.T) {
		for position := range token {
			replacement := "A"
			if token[position] == 'A' {
				replacement = "B"
			}
			altered := token[:position] + replacement + token[position+1:]

			_, err := key.Verify(altered, issuedAt)

			assert.ErrorIs(t, err, ErrAgentTokenInvalid, "position %d", position)
		}
	})
	t.Run("Fail: no other final character is accepted, even one that adds only unused bits", func(t *testing.T) {
		alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
		for _, replacement := range alphabet {
			if byte(replacement) == token[len(token)-1] {
				continue
			}
			_, err := key.Verify(token[:len(token)-1]+string(replacement), issuedAt)

			assert.ErrorIs(t, err, ErrAgentTokenInvalid, "final character %q", replacement)
		}
	})
	t.Run("Fail: a token signed with another secret is refused", func(t *testing.T) {
		other, err := NewAgentTokenKeyDomain([]byte("ffffffffffffffffffffffffffffffff"))
		require.NoError(t, err)

		_, verifyErr := key.Verify(other.Issue(claims), issuedAt)

		assert.ErrorIs(t, verifyErr, ErrAgentTokenInvalid)
	})
	t.Run("Fail: a signed token naming no project or no agent is refused", func(t *testing.T) {
		for _, empty := range []AgentTokenClaimsVo{
			{AgentID: "r1", ExpiresAt: claims.ExpiresAt},
			{ProjectID: "p1", ExpiresAt: claims.ExpiresAt},
		} {
			_, err := key.Verify(key.Issue(empty), issuedAt)

			assert.ErrorIs(t, err, ErrAgentTokenInvalid)
		}
	})
	t.Run("Fail: a signed payload that is not a token is refused", func(t *testing.T) {
		signedPart := "v1." + base64.RawURLEncoding.EncodeToString([]byte("not json"))
		mac := hmac.New(sha256.New, tokenSecret)
		mac.Write([]byte(signedPart))
		forged := signedPart + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

		_, err := key.Verify(forged, issuedAt)

		assert.ErrorIs(t, err, ErrAgentTokenInvalid)
	})
	t.Run("Each agent receives its own token", func(t *testing.T) {
		first := key.Issue(AgentTokenClaimsVo{ProjectID: "p1", AgentID: "a1", ExpiresAt: claims.ExpiresAt})
		second := key.Issue(AgentTokenClaimsVo{ProjectID: "p1", AgentID: "a2", ExpiresAt: claims.ExpiresAt})

		assert.NotEqual(t, first, second)
	})
}
