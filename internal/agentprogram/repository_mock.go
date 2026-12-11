package agentprogram

import "github.com/stretchr/testify/mock"

// MockExecutableLocatorProxy is a testify mock of IExecutableLocatorProxy.
type MockExecutableLocatorProxy struct {
	mock.Mock
}

func (m *MockExecutableLocatorProxy) Find(name string) (string, error) {
	args := m.Called(name)
	return args.String(0), args.Error(1)
}

func (m *MockExecutableLocatorProxy) Check(place string) error {
	return m.Called(place).Error(0)
}
