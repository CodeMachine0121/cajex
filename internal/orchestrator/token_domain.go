package orchestrator

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// AgentTokenClaimsVo is what a verified Agent Token says: whose agent it is and until when it counts.
type AgentTokenClaimsVo struct {
	ProjectID  string
	AgentID    string
	SpawnDepth int
	ExpiresAt  time.Time
}

// ToCaller is the agent of the token as the authorization rules know a caller.
func (c AgentTokenClaimsVo) ToCaller() authorization.CallerVo {
	return authorization.CallerVo{Kind: authorization.CallerKindAgent, AgentID: c.AgentID, Source: authorization.CallerSourceToken}
}

// tokenPayload is the signed content of an Agent Token.
type tokenPayload struct {
	ProjectID  string `json:"p"`
	AgentID    string `json:"a"`
	SpawnDepth int    `json:"d"`
	ExpiresAt  int64  `json:"e"`
}

// AgentTokenKeyDomain signs and verifies Agent Tokens. It never changes after creation, so it is safe to share.
type AgentTokenKeyDomain struct {
	secret []byte
}

// NewAgentTokenKeyDomain keeps the secret; one shorter than 32 bytes is refused.
func NewAgentTokenKeyDomain(secret []byte) (AgentTokenKeyDomain, error) {
	if len(secret) < minimumSecretBytes {
		return AgentTokenKeyDomain{}, ErrSecretTooShort
	}
	return AgentTokenKeyDomain{secret: append([]byte(nil), secret...)}, nil
}

// Issue signs the claims into a token: "v1.<payload>.<signature>" (URL-safe base64 without padding).
func (k AgentTokenKeyDomain) Issue(claims AgentTokenClaimsVo) string {
	// A struct of strings and numbers always encodes, so there is no failure to report.
	content, _ := json.Marshal(tokenPayload{
		ProjectID: claims.ProjectID, AgentID: claims.AgentID, SpawnDepth: claims.SpawnDepth, ExpiresAt: claims.ExpiresAt.Unix(),
	})
	signedPart := tokenVersion + "." + base64.RawURLEncoding.EncodeToString(content)
	return signedPart + "." + base64.RawURLEncoding.EncodeToString(k.sign(signedPart))
}

// Verify returns the claims of a token that is well formed, signed with this key and not expired at now.
// Every failure is the same ErrAgentTokenInvalid, so a caller learns nothing about what was wrong.
func (k AgentTokenKeyDomain) Verify(raw string, now time.Time) (AgentTokenClaimsVo, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != tokenParts || parts[0] != tokenVersion {
		return AgentTokenClaimsVo{}, ErrAgentTokenInvalid
	}
	content, err := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if err != nil {
		return AgentTokenClaimsVo{}, ErrAgentTokenInvalid
	}
	signature, err := base64.RawURLEncoding.Strict().DecodeString(parts[2])
	if err != nil || !hmac.Equal(signature, k.sign(parts[0]+"."+parts[1])) {
		return AgentTokenClaimsVo{}, ErrAgentTokenInvalid
	}
	var payload tokenPayload
	if err := json.Unmarshal(content, &payload); err != nil || payload.ProjectID == "" || payload.AgentID == "" {
		return AgentTokenClaimsVo{}, ErrAgentTokenInvalid
	}
	expiresAt := time.Unix(payload.ExpiresAt, 0)
	if !now.Before(expiresAt) {
		return AgentTokenClaimsVo{}, ErrAgentTokenInvalid
	}
	return AgentTokenClaimsVo{ProjectID: payload.ProjectID, AgentID: payload.AgentID, SpawnDepth: payload.SpawnDepth, ExpiresAt: expiresAt}, nil
}

func (k AgentTokenKeyDomain) sign(signedPart string) []byte {
	mac := hmac.New(sha256.New, k.secret)
	mac.Write([]byte(signedPart))
	return mac.Sum(nil)
}
