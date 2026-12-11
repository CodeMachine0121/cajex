package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/sqlite"
	"github.com/CodeMachine0121/cajex/internal/job"
)

func TestRegisterFeatures_RemoteAuthEndToEnd(t *testing.T) {
	homeDir := shortHome(t)
	home := daemon.NewHomeDomain(homeDir, "", "")
	store, err := sqlite.Open("file::memory:")
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := store.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	guardrails, err := daemon.NewGuardrailSettingsDomain("", "", "", "", "", "")
	require.NoError(t, err)
	programs, err := agentprogram.NewAgentProgramSettingsDomain(agentprogram.AgentProgramSettingsSourcesDto{})
	require.NoError(t, err)
	folderTrust, err := daemon.NewFolderTrustSettingsDomain("off", "")
	require.NoError(t, err)
	jobs, err := job.NewBackgroundJobSettingsDomain("off", "", "0", "")
	require.NoError(t, err)
	worktreeHome, err := prepareWorktreeHome(home, "", "")
	require.NoError(t, err)

	served, err := registerFeatures(store, featureSettings{
		Version: "test", Jobs: jobs, Home: home, ProgramPath: "/bin/true",
		Guardrails: guardrails, ShellProgram: "/bin/sh", Programs: programs,
		FolderTrust: folderTrust, WorktreeHome: worktreeHome,
	})
	require.NoError(t, err)

	postConnect := func(path string, body map[string]any, bearer string) *httptest.ResponseRecorder {
		payload, err := json.Marshal(body)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		served.RemoteHandler.ServeHTTP(rec, req)
		return rec
	}

	// 1. Unpaired remote caller can reach HealthService.Check.
	healthRec := postConnect("/cajex.health.v1.HealthService/Check", map[string]any{}, "")
	assert.Equal(t, http.StatusOK, healthRec.Code)

	// 2. Unpaired remote caller is refused protected business RPCs.
	listUnauthRec := postConnect("/cajex.project.v1.ProjectService/ListProjects", map[string]any{}, "")
	assert.Equal(t, http.StatusUnauthorized, listUnauthRec.Code)
	assert.Contains(t, listUnauthRec.Body.String(), connect.CodeUnauthenticated.String())

	// 3. Remote caller cannot mint pairing codes (local Developer only).
	createCodeRemoteRec := postConnect("/cajex.remote.v1.RemoteService/CreatePairingCode", map[string]any{}, "")
	assert.Equal(t, http.StatusForbidden, createCodeRemoteRec.Code)

	// 4. Local Developer mints a one-time pairing code via RemoteUseCase (equivalent to UDS CLI).
	codeDto, err := served.RemoteUseCase.CreatePairingCode(context.Background(), 300)
	require.NoError(t, err)

	// 5. iPhone App redeems the one-time code over the remote listener.
	pairRec := postConnect("/cajex.remote.v1.RemoteService/PairDevice", map[string]any{
		"code":           codeDto.Code,
		"deviceName":     "James iPhone",
		"devicePlatform": "ios",
	}, "")
	require.Equal(t, http.StatusOK, pairRec.Code, pairRec.Body.String())

	var pairResp struct {
		Device struct {
			DeviceId string `json:"deviceId"`
		} `json:"device"`
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
	}
	require.NoError(t, json.Unmarshal(pairRec.Body.Bytes(), &pairResp))
	require.NotEmpty(t, pairResp.AccessToken)
	require.NotEmpty(t, pairResp.RefreshToken)
	require.NotEmpty(t, pairResp.Device.DeviceId)

	// 6. Paired iPhone App can now call protected business RPCs (ListProjects, ListAgents).
	listAuthedRec := postConnect("/cajex.project.v1.ProjectService/ListProjects", map[string]any{}, pairResp.AccessToken)
	assert.Equal(t, http.StatusOK, listAuthedRec.Code, listAuthedRec.Body.String())

	agentsAuthedRec := postConnect("/cajex.agent.v1.AgentService/ListAgents", map[string]any{}, pairResp.AccessToken)
	assert.Equal(t, http.StatusOK, agentsAuthedRec.Code, agentsAuthedRec.Body.String())

	// 7. Refreshing rotates tokens; old access token is rejected, new access token works.
	refreshRec := postConnect("/cajex.remote.v1.RemoteService/RefreshDeviceToken", map[string]any{
		"refreshToken": pairResp.RefreshToken,
	}, "")
	require.Equal(t, http.StatusOK, refreshRec.Code, refreshRec.Body.String())

	var refreshResp struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
	}
	require.NoError(t, json.Unmarshal(refreshRec.Body.Bytes(), &refreshResp))
	require.NotEqual(t, pairResp.AccessToken, refreshResp.AccessToken)

	oldTokenRec := postConnect("/cajex.project.v1.ProjectService/ListProjects", map[string]any{}, pairResp.AccessToken)
	assert.Equal(t, http.StatusUnauthorized, oldTokenRec.Code)

	newTokenRec := postConnect("/cajex.project.v1.ProjectService/ListProjects", map[string]any{}, refreshResp.AccessToken)
	assert.Equal(t, http.StatusOK, newTokenRec.Code)

	// 8. Revoking the paired device immediately blocks further operations and token refresh.
	_, err = served.RemoteUseCase.RevokePairedDevice(context.Background(), pairResp.Device.DeviceId)
	require.NoError(t, err)

	revokedRec := postConnect("/cajex.project.v1.ProjectService/ListProjects", map[string]any{}, refreshResp.AccessToken)
	assert.Equal(t, http.StatusUnauthorized, revokedRec.Code)

	revokedRefreshRec := postConnect("/cajex.remote.v1.RemoteService/RefreshDeviceToken", map[string]any{
		"refreshToken": refreshResp.RefreshToken,
	}, "")
	assert.Equal(t, http.StatusUnauthorized, revokedRefreshRec.Code)
}
