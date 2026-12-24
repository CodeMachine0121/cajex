package remote

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect"

	remotev1 "github.com/CodeMachine0121/cajex/gen/cajex/remote/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/remote/v1/remotev1connect"
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/domainerror"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
)

const bearerPrefix = "Bearer "

type remoteDeviceContextKey struct{}

// ContextWithRemoteDevice attaches the authenticated paired device to the request context.
func ContextWithRemoteDevice(ctx context.Context, device PairedDeviceDto) context.Context {
	return context.WithValue(ctx, remoteDeviceContextKey{}, device)
}

// RemoteDeviceFromContext retrieves the authenticated paired device when the request arrived via the remote listener.
func RemoteDeviceFromContext(ctx context.Context) (PairedDeviceDto, bool) {
	device, found := ctx.Value(remoteDeviceContextKey{}).(PairedDeviceDto)
	return device, found
}

// Deps are the dependencies needed to wire RemoteService into the Daemon mux.
type Deps struct {
	PairedDeviceRepository IPairedDeviceRepository
	EndpointReader         IRemoteEndpointReader
	RuntimeController      IRemoteRuntimeController
	Now                    func() time.Time
}

// Register wires RemoteUseCase and mounts RemoteService on mux.
func Register(mux *http.ServeMux, deps Deps) *RemoteUseCase {
	useCase := NewRemoteUseCase(deps.PairedDeviceRepository, deps.EndpointReader, deps.Now)
	if deps.RuntimeController != nil {
		useCase.SetRuntimeController(deps.RuntimeController)
	}
	path, handler := remotev1connect.NewRemoteServiceHandler(
		&Handler{useCase: useCase},
		connect.WithInterceptors(rpcerror.NewErrorMappingInterceptor()),
	)
	mux.Handle(path, handler)
	return useCase
}

// Handler adapts RemoteService Connect-RPC requests to RemoteUseCase.
type Handler struct {
	useCase *RemoteUseCase
}

// CreatePairingCode mints a one-time pairing code; refused if invoked over a remote device connection.
func (h *Handler) CreatePairingCode(ctx context.Context, request *connect.Request[remotev1.CreatePairingCodeRequest]) (*connect.Response[remotev1.CreatePairingCodeResponse], error) {
	if authorization.CallerFromContext(ctx).Source == authorization.CallerSourceRemoteDevice {
		return nil, ErrLocalDeveloperRequired
	}
	code, err := h.useCase.CreatePairingCode(ctx, request.Msg.GetTtlSeconds())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&remotev1.CreatePairingCodeResponse{
		Code:               code.Code,
		ExpiresAtUnixMilli: code.ExpiresAtUnixMilli,
		PairingUri:         code.PairingURI,
		Endpoint:           code.Endpoint,
	}), nil
}

// PairDevice redeems a one-time pairing code and returns newly minted device credentials.
func (h *Handler) PairDevice(ctx context.Context, request *connect.Request[remotev1.PairDeviceRequest]) (*connect.Response[remotev1.PairDeviceResponse], error) {
	session, err := h.useCase.PairDevice(ctx, PairDeviceInputDto{
		Code:           request.Msg.GetCode(),
		DeviceName:     request.Msg.GetDeviceName(),
		DevicePlatform: request.Msg.GetDevicePlatform(),
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&remotev1.PairDeviceResponse{
		Device:                         session.Device.toProto(),
		AccessToken:                    session.AccessToken,
		AccessTokenExpiresAtUnixMilli:  session.AccessTokenExpiresAtMilli,
		RefreshToken:                   session.RefreshToken,
		RefreshTokenExpiresAtUnixMilli: session.RefreshTokenExpiresAtMilli,
	}), nil
}

// RefreshDeviceToken exchanges a valid refresh token for fresh rotated device credentials.
func (h *Handler) RefreshDeviceToken(ctx context.Context, request *connect.Request[remotev1.RefreshDeviceTokenRequest]) (*connect.Response[remotev1.RefreshDeviceTokenResponse], error) {
	session, err := h.useCase.RefreshDeviceToken(ctx, request.Msg.GetRefreshToken())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&remotev1.RefreshDeviceTokenResponse{
		Device:                         session.Device.toProto(),
		AccessToken:                    session.AccessToken,
		AccessTokenExpiresAtUnixMilli:  session.AccessTokenExpiresAtMilli,
		RefreshToken:                   session.RefreshToken,
		RefreshTokenExpiresAtUnixMilli: session.RefreshTokenExpiresAtMilli,
	}), nil
}

// GetRemoteStatus reports the Tailscale receiver status and, for remote callers, the authenticated device.
// Local host filesystem paths (StateDirectory) are omitted from responses to remote devices.
func (h *Handler) GetRemoteStatus(ctx context.Context, _ *connect.Request[remotev1.GetRemoteStatusRequest]) (*connect.Response[remotev1.GetRemoteStatusResponse], error) {
	var current *PairedDeviceDto
	if device, found := RemoteDeviceFromContext(ctx); found {
		current = &device
	}
	status := h.useCase.GetRemoteStatus(ctx, current)
	if authorization.CallerFromContext(ctx).Source == authorization.CallerSourceRemoteDevice {
		status.Endpoint.StateDirectory = ""
	}
	return connect.NewResponse(status.toProto()), nil
}

// EnableRemote dynamically starts the embedded Tailscale remote listener; refused if invoked remotely.
func (h *Handler) EnableRemote(ctx context.Context, _ *connect.Request[remotev1.EnableRemoteRequest]) (*connect.Response[remotev1.EnableRemoteResponse], error) {
	if authorization.CallerFromContext(ctx).Source == authorization.CallerSourceRemoteDevice {
		return nil, ErrLocalDeveloperRequired
	}
	status, err := h.useCase.EnableRemote(ctx)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&remotev1.EnableRemoteResponse{Status: status.toProto()}), nil
}

// DisableRemote dynamically stops the embedded Tailscale remote listener; refused if invoked remotely.
func (h *Handler) DisableRemote(ctx context.Context, _ *connect.Request[remotev1.DisableRemoteRequest]) (*connect.Response[remotev1.DisableRemoteResponse], error) {
	if authorization.CallerFromContext(ctx).Source == authorization.CallerSourceRemoteDevice {
		return nil, ErrLocalDeveloperRequired
	}
	status, err := h.useCase.DisableRemote(ctx)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&remotev1.DisableRemoteResponse{Status: status.toProto()}), nil
}

// ListPairedDevices lists paired devices; local Developer only.
func (h *Handler) ListPairedDevices(ctx context.Context, request *connect.Request[remotev1.ListPairedDevicesRequest]) (*connect.Response[remotev1.ListPairedDevicesResponse], error) {
	if authorization.CallerFromContext(ctx).Source == authorization.CallerSourceRemoteDevice {
		return nil, ErrLocalDeveloperRequired
	}
	list := h.useCase.ListActivePairedDevices
	if request.Msg.GetIncludeRevoked() {
		list = h.useCase.ListPairedDevices
	}
	devices, err := list(ctx)
	if err != nil {
		return nil, err
	}
	protoDevices := make([]*remotev1.PairedDevice, 0, len(devices))
	for _, device := range devices {
		protoDevices = append(protoDevices, device.toProto())
	}
	return connect.NewResponse(&remotev1.ListPairedDevicesResponse{Devices: protoDevices}), nil
}

// RevokePairedDevice revokes a single paired device immediately. Over the remote channel, a paired device may only revoke itself.
func (h *Handler) RevokePairedDevice(ctx context.Context, request *connect.Request[remotev1.RevokePairedDeviceRequest]) (*connect.Response[remotev1.RevokePairedDeviceResponse], error) {
	if authorization.CallerFromContext(ctx).Source == authorization.CallerSourceRemoteDevice {
		current, found := RemoteDeviceFromContext(ctx)
		if !found || current.DeviceID == "" || current.DeviceID != strings.TrimSpace(request.Msg.GetDeviceId()) {
			return nil, ErrLocalDeveloperRequired
		}
	}
	device, err := h.useCase.RevokePairedDevice(ctx, request.Msg.GetDeviceId())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&remotev1.RevokePairedDeviceResponse{Device: device.toProto()}), nil
}

// RevokeAllPairedDevices revokes every active paired device immediately; local Developer only.
func (h *Handler) RevokeAllPairedDevices(ctx context.Context, _ *connect.Request[remotev1.RevokeAllPairedDevicesRequest]) (*connect.Response[remotev1.RevokeAllPairedDevicesResponse], error) {
	if authorization.CallerFromContext(ctx).Source == authorization.CallerSourceRemoteDevice {
		return nil, ErrLocalDeveloperRequired
	}
	count, err := h.useCase.RevokeAllPairedDevices(ctx)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&remotev1.RevokeAllPairedDevicesResponse{RevokedCount: count}), nil
}

func (s RemoteStatusDto) toProto() *remotev1.GetRemoteStatusResponse {
	response := &remotev1.GetRemoteStatusResponse{
		Enabled:        s.Endpoint.Enabled,
		Hostname:       s.Endpoint.Hostname,
		StateDirectory: s.Endpoint.StateDirectory,
		ListenAddress:  s.Endpoint.ListenAddress,
		TailscaleIps:   s.Endpoint.TailscaleIPs,
		MagicDnsName:   s.Endpoint.MagicDNSName,
		Endpoint:       s.Endpoint.Endpoint,
		AuthUrl:        s.Endpoint.AuthURL,
	}
	if s.CurrentDevice != nil {
		response.CurrentDevice = s.CurrentDevice.toProto()
	}
	return response
}

func (d PairedDeviceDto) toProto() *remotev1.PairedDevice {
	return &remotev1.PairedDevice{
		DeviceId:            d.DeviceID,
		Name:                d.Name,
		Platform:            d.Platform,
		PairedAtUnixMilli:   d.PairedAtUnixMilli,
		LastSeenAtUnixMilli: d.LastSeenAtUnixMilli,
		Revoked:             d.Revoked,
		RevokedAtUnixMilli:  d.RevokedAtUnixMilli,
	}
}

// RemoteCallerGuard protects the remote Tailscale listener: unlike the UDS CallerGuard it never trusts OS peer PIDs,
// and requires a valid non-revoked Device Token for every protected RPC.
type RemoteCallerGuard struct {
	authenticator IDeviceTokenAuthenticator
	policy        RemoteAccessPolicyDomain
}

// NewRemoteCallerGuard constructs the remote authentication guard.
func NewRemoteCallerGuard(authenticator IDeviceTokenAuthenticator, policy RemoteAccessPolicyDomain) *RemoteCallerGuard {
	return &RemoteCallerGuard{authenticator: authenticator, policy: policy}
}

// Wrap enforces remote authentication and authorization on every HTTP / Connect-RPC call arriving over Tailscale.
func (g *RemoteCallerGuard) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		ctx := request.Context()
		remoteCaller := authorization.CallerVo{
			Kind:   authorization.CallerKindDeveloper,
			Source: authorization.CallerSourceRemoteDevice,
		}
		switch g.policy.Decide(request.URL.Path) {
		case RemoteAccessForbidden:
			g.refuse(writer, request, connect.NewError(connect.CodePermissionDenied, ErrRemoteProcedureForbidden))
			return
		case RemoteAccessPublic:
			next.ServeHTTP(writer, request.WithContext(authorization.ContextWithCaller(ctx, remoteCaller)))
			return
		case RemoteAccessRequireDeviceToken:
			header := request.Header.Get("Authorization")
			rawToken := ""
			if strings.HasPrefix(header, bearerPrefix) {
				rawToken = strings.TrimSpace(strings.TrimPrefix(header, bearerPrefix))
			}
			device, err := g.authenticator.AuthenticateAccessToken(ctx, rawToken)
			if err != nil {
				var domainError *domainerror.Error
				if errors.As(err, &domainError) && domainError.Kind == domainerror.Unauthenticated {
					g.refuse(writer, request, connect.NewError(connect.CodeUnauthenticated, domainError))
					return
				}
				slog.Error("authenticate remote device token", "error", err)
				g.refuse(writer, request, connect.NewError(connect.CodeInternal, errors.New("internal error")))
				return
			}
			ctx = authorization.ContextWithCaller(ctx, remoteCaller)
			ctx = ContextWithRemoteDevice(ctx, device)
			next.ServeHTTP(writer, request.WithContext(ctx))
		}
	})
}

func (g *RemoteCallerGuard) refuse(writer http.ResponseWriter, request *http.Request, refusal *connect.Error) {
	errorWriter := connect.NewErrorWriter()
	if errorWriter.IsSupported(request) {
		_ = errorWriter.Write(writer, request, refusal)
		return
	}
	status := http.StatusForbidden
	if refusal.Code() == connect.CodeUnauthenticated {
		status = http.StatusUnauthorized
	}
	if refusal.Code() == connect.CodeInternal {
		status = http.StatusInternalServerError
	}
	http.Error(writer, refusal.Message(), status)
}
