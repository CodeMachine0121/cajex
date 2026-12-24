package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/project"
)

// serveProjects serves the project feature over a private socket in a fresh home and returns that home.
func serveProjects(t *testing.T, repository project.IProjectRepository, proxy project.IRepositoryProxy) string {
	t.Helper()
	home, err := os.MkdirTemp("", "cajex-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	listener, err := net.Listen("unix", filepath.Join(home, "cajex.sock"))
	require.NoError(t, err)
	mux := http.NewServeMux()
	project.Register(mux, project.Deps{ProjectRepository: repository, RepositoryProxy: proxy})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = uds.Serve(ctx, listener, mux, nil) }()
	return home
}

func TestRunProject_AgainstADaemon(t *testing.T) {
	repository := new(project.MockProjectRepository)
	proxy := new(project.MockRepositoryProxy)
	shop := &project.Project{ProjectID: "id-shop", Name: "shop", RootPath: "/w/shop"}
	proxy.On("ResolveFolder", mock.Anything, "/w/storefront").Return("/w/storefront", nil)
	proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("/w/shop", nil)
	proxy.On("TopLevel", mock.Anything, "/w/shop").Return("", project.ErrNotARepository)
	proxy.On("FindRepositories", mock.Anything, mock.Anything).Return([]string{"/w/shop/api", "/w/shop/web"}, nil)
	proxy.On("CurrentBranch", mock.Anything, mock.Anything).Return("main", nil)
	repository.On("FindByName", mock.Anything, "storefront").Return(nil, project.ErrProjectNotFound)
	repository.On("Create", mock.Anything, mock.Anything).Return(nil)
	repository.On("FindByID", mock.Anything, "id-shop").Return(shop, nil)
	repository.On("FindByID", mock.Anything, "shop").Return(nil, project.ErrProjectNotFound)
	repository.On("FindByID", mock.Anything, "ghost").Return(nil, project.ErrProjectNotFound)
	repository.On("FindByName", mock.Anything, "ghost").Return(nil, project.ErrProjectNotFound)
	repository.On("FindByName", mock.Anything, "shop").Return(shop, nil)
	repository.On("List", mock.Anything).Return([]project.Project{*shop}, nil)
	repository.On("Delete", mock.Anything, "id-shop").Return(nil)
	home := serveProjects(t, repository, proxy)

	run := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := runProject(append(args, "--home", home), &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	code, out, _ := run("add", "/w/storefront", "--name", "storefront")
	assert.Equal(t, 0, code)
	assert.Contains(t, out, "registered storefront ")
	assert.Contains(t, out, "/w/storefront")

	code, out, _ = run("repos", "shop")
	assert.Equal(t, 0, code)
	assert.Equal(t, "api\t/w/shop/api\nweb\t/w/shop/web\n", out)

	code, _, errOut := run("repos")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "usage: cajex project")

	code, _, errOut = run("repos", "ghost")
	assert.Equal(t, 1, code)
	assert.Equal(t, "cajex project: project not found\n", errOut)

	code, out, _ = run("open", "shop")
	assert.Equal(t, 0, code)
	assert.Equal(t, "opened shop\n", out)

	code, out, _ = run("list")
	assert.Equal(t, 0, code)
	assert.Equal(t, "id-shop\tshop\topen\t/w/shop\n", out)

	code, out, _ = run("close", "id-shop")
	assert.Equal(t, 0, code)
	assert.Equal(t, "closed shop\n", out)

	code, out, _ = run("list")
	assert.Equal(t, 0, code)
	assert.Equal(t, "id-shop\tshop\tclosed\t/w/shop\n", out)

	code, out, _ = run("open", "shop")
	assert.Equal(t, 0, code)
	assert.Equal(t, "opened shop\n", out)

	code, out, _ = run("remove", "shop")
	assert.Equal(t, 0, code)
	assert.Equal(t, "removed shop\n", out)
}

func TestRunProject_ListWithNoProjectsPrintsNothing(t *testing.T) {
	repository := new(project.MockProjectRepository)
	repository.On("List", mock.Anything).Return([]project.Project{}, nil)
	home := serveProjects(t, repository, new(project.MockRepositoryProxy))
	var stdout, stderr bytes.Buffer

	code := runProject([]string{"list", "--home", home}, &stdout, &stderr)

	assert.Equal(t, 0, code)
	assert.Empty(t, stdout.String())
}

func TestRunProject_RelativeFolderResolvesFromWorkingDirectory(t *testing.T) {
	workingDirectory, err := os.Getwd()
	require.NoError(t, err)
	repository := new(project.MockProjectRepository)
	proxy := new(project.MockRepositoryProxy)
	proxy.On("ResolveFolder", mock.Anything, workingDirectory).Return("", project.ErrFolderMissing)
	home := serveProjects(t, repository, proxy)
	var stdout, stderr bytes.Buffer

	code := runProject([]string{"add", ".", "--home", home}, &stdout, &stderr)

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr.String(), "folder does not exist")
	proxy.AssertExpectations(t)
}

func TestRunProject_ShowsNoTerminalSequences(t *testing.T) {
	repository := new(project.MockProjectRepository)
	proxy := new(project.MockRepositoryProxy)
	shop := &project.Project{ProjectID: "id-shop", Name: "sh\x1b[2Kop", RootPath: "/w/sh\x1b[31mop"}
	proxy.On("ResolveFolder", mock.Anything, shop.RootPath).Return(shop.RootPath, nil)
	proxy.On("ResolveFolder", mock.Anything, "/w/store").Return("/w/sto\x1b[31mre", nil)
	proxy.On("TopLevel", mock.Anything, shop.RootPath).Return("", project.ErrNotARepository)
	proxy.On("FindRepositories", mock.Anything, mock.Anything).Return([]string{shop.RootPath + "/a\x1b[1Api"}, nil)
	proxy.On("CurrentBranch", mock.Anything, mock.Anything).Return("main", nil)
	repository.On("FindByName", mock.Anything, "store").Return(nil, project.ErrProjectNotFound)
	repository.On("Create", mock.Anything, mock.Anything).Return(nil)
	repository.On("FindByID", mock.Anything, "id-shop").Return(shop, nil)
	repository.On("List", mock.Anything).Return([]project.Project{*shop}, nil)
	home := serveProjects(t, repository, proxy)
	tests := []struct {
		args     []string
		expected string
	}{
		{args: []string{"add", "/w/store", "--name", "store"}, expected: `^registered store \S+ /w/store\n$`},
		{args: []string{"list"}, expected: `^id-shop\tshop\tclosed\t/w/shop\n$`},
		{args: []string{"repos", "id-shop"}, expected: `^api\t/w/shop/api\n$`},
		{args: []string{"open", "id-shop"}, expected: `^opened shop\n$`},
		{args: []string{"close", "id-shop"}, expected: `^closed shop\n$`},
	}
	for _, tt := range tests {
		t.Run(tt.args[0], func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := runProject(append(tt.args, "--home", home), &stdout, &stderr)

			assert.Equal(t, 0, code, stderr.String())
			assert.Regexp(t, tt.expected, stdout.String())
		})
	}
}
