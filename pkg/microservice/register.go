package microservice

import (
	"fmt"
	"strings"
	"time"

	"github.com/araddon/dateparse"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// GetAgent returns the agent representation of the microservice
func (m *Microservice) GetAgent() op.Result[jsonmodels.ManagedObject] {
	return m.Client.ManagedObjects.Get(
		m.ServiceUserContext(),
		m.Client.ManagedObjects.ByExternalID(m.Config.GetIdentityType(), m.Config.GetApplicationName()),
		managedobjects.GetOptions{},
	)
}

// CreateMicroserviceRepresentation Create a microservice representation in the Cumulocity platform, so that the microservice can store its configuration in the managed object
func (m *Microservice) CreateMicroserviceRepresentation() op.Result[jsonmodels.ManagedObject] {
	mo := m.Client.ManagedObjects.GetOrCreate(
		m.ServiceUserContext(),
		m.Client.ManagedObjects.ByExternalID(m.Config.GetIdentityType(), m.Config.GetApplicationName()),
		managedobjects.CreateOptions{Body: map[string]any{
			"c8y_IsDevice":               map[string]any{},
			"c8y_SupportedOperations":    m.SupportedOperations,
			"com_cumulocity_model_Agent": map[string]any{},
		}},
	)
	if mo.Err != nil {
		return mo
	}

	// Create Managed Object (with agent fragment)
	configuration := m.Config.GetConfigurationString()

	// Set default agent information
	agentInfo := m.AgentInformation
	if agentInfo.Model == "" {
		agentInfo.Model = m.Config.GetApplicationName()
	}

	agentMo := &AgentManagedObject{
		AgentConfiguration: &AgentConfiguration{
			Config: configuration,
		},
		ManagedObject: model.ManagedObject{
			Name: m.Config.GetApplicationName(),
			Type: m.Config.GetIdentityType(),
		},
		AgentInformation:         &agentInfo,
		AgentSupportedOperations: m.SupportedOperations,
		DeviceFragment: model.DeviceFragment{
			DeviceFragment: map[string]any{},
		},
		AgentFragment: model.AgentFragment{
			AgentFragment: map[string]any{},
		},
	}

	return m.Client.ManagedObjects.Update(m.ServiceUserContext(), mo.Data.ID(), managedobjects.UpdateOptions{Body: agentMo})
}

// GetConfiguration returns the Agent configuration as text. This needs to be parsed separately by the calling function.
func (m *Microservice) GetConfiguration() (string, error) {
	mo := m.GetAgent()

	if mo.Err != nil {
		return "", mo.Err
	}

	node := mo.Data.Get("c8y_Configuration.config")
	if !node.Exists() {
		return "", fmt.Errorf("no configuration found on managed object id=%s", mo.Data.ID())
	}

	return node.String(), nil
}

// SaveConfiguration save the agent configuration to it's managed object
func (m *Microservice) SaveConfiguration(rawConfiguration string) error {
	body := make(map[string]any)
	configuration := make(map[string]any)
	timestamp := time.Now().Format(time.UnixDate)
	lines := strings.Split(rawConfiguration, "\n")

	if len(lines) > 0 && strings.HasPrefix(lines[0], "#") {
		if _, err := dateparse.ParseAny(lines[0][1:]); err == nil {
			// Remove previous date from the first line
			lines = lines[1:]
		}
	}
	lines = append([]string{"#" + timestamp}, lines...)
	configuration["config"] = strings.Join(lines, "\n")
	body["c8y_Configuration"] = configuration

	if result := m.Client.ManagedObjects.Update(m.ServiceUserContext(), m.AgentID, managedobjects.UpdateOptions{Body: body}); result.Err != nil {
		return fmt.Errorf("error updating the configuration in the managed object. %w", result.Err)
	}

	return nil
}

// DeleteMicroserviceAgent removes the microservice's agent managed object if it exists.
func (m *Microservice) DeleteMicroserviceAgent() error {
	if m.AgentID == "" {
		return nil
	}
	m.Client.Logger().Info("Deleting microservice's agent managed object", "id", m.AgentID)

	result := m.Client.ManagedObjects.Delete(
		m.ServiceUserContext(),
		m.AgentID,
		managedobjects.DeleteOptions{},
	).IgnoreNotFound()
	if result.Err != nil {
		m.Client.Logger().Error("Could not delete microservice's agent managed object", "err", result.Err)
	}
	return result.Err
}

// RegisterMicroserviceAgent registers an agent representation of the microservice
// and applies any pending configuration-update operations once.
//
// The SDK does not poll for operations in the background. To react to new
// operations, either call CheckForNewConfiguration() periodically from your own
// timer, or subscribe to realtime operation notifications:
//
//	go func() {
//		ticker := time.NewTicker(30 * time.Second)
//		defer ticker.Stop()
//		for range ticker.C {
//			ms.CheckForNewConfiguration()
//		}
//	}()
func (m *Microservice) RegisterMicroserviceAgent() error {
	m.Client.Logger().Info("Registering microservice agent")

	mo := m.CreateMicroserviceRepresentation()

	if mo.Err == nil {
		m.AgentID = mo.Data.ID()

		// Get existing configuration
		m.CheckForNewConfiguration()

		if existingConfig, configErr := m.GetConfiguration(); configErr == nil {
			m.Client.Logger().Info("Loading existing configuration from the platform")
			m.UpdateApplicationConfiguration(existingConfig)
		}

		for _, key := range m.Config.viper.AllKeys() {
			value := m.Config.viper.GetString(key)
			m.Client.Logger().Info("property", "key", key, "value", value)
		}
	}
	return mo.Err
}

var (
	configurationChangeCount = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "configuration_change_count",
			Help: "Number of times the configuration has been updated",
		},
	)
)

// GetOperations returns a list of operations in the given status i.e. PENDING, EXECUTING, SUCCESS, FAILED
func (m *Microservice) GetOperations(status types.OperationStatus) op.Result[jsonmodels.Operation] {
	return m.Client.Operations.List(m.ServiceUserContext(), operations.ListOptions{
		Status:  status,
		AgentID: m.AgentID,
		PaginationOptions: pagination.PaginationOptions{
			PageSize: 5,
		},
	})
}

// UpdateApplicationConfiguration updates the application configuration based on a new config which is parsed from a string. Values should be in the form of "<key>=<value>" separated by a \n char
func (m *Microservice) UpdateApplicationConfiguration(configAsString string) {
	m.Client.Logger().Info("Updating application configuration")
	items := strings.Split(configAsString, "\n")

	for _, item := range items {
		m.Client.Logger().Info("Parsing configuration item", "value", item)
		parts := strings.Split(item, "=")

		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])

			if m.Config.isPrivateSetting(key) {
				m.Client.Logger().Info("Ignoring private property", "key", key)
			} else if strings.HasPrefix(key, "#") {
				m.Client.Logger().Info("Ignore comment", "key", key)
			} else {
				m.Client.Logger().Info("Setting property", "key", key, "value", value)
				m.Config.viper.Set(key, value)
			}
		}
	}
}

func (m *Microservice) onUpdateConfigurationOperation(operationID string, newConfiguration string) {

	m.Client.Operations.Update(
		m.ServiceUserContext(),
		operationID,
		operations.UpdateOptions{Body: model.Operation{
			Status: types.OperationStatusPending,
		}},
	)

	// Save configuration
	if updateErr := m.SaveConfiguration(newConfiguration); updateErr != nil {
		// Failed Operation
		m.Client.Operations.Update(
			m.ServiceUserContext(),
			operationID,
			operations.UpdateOptions{Body: model.Operation{
				Status: types.OperationStatusFailed,
			}},
		)
	} else {
		// Successful Operation
		m.UpdateApplicationConfiguration(newConfiguration)
		m.Client.Operations.Update(
			m.ServiceUserContext(),
			operationID,
			operations.UpdateOptions{Body: model.Operation{
				Status: types.OperationStatusSuccessful,
			}},
		)

		if m.Hooks.OnConfigurationUpdateFunc != nil {
			m.Client.Logger().Info("Calling OnConfigurationUpdate lifecycle hook")
			go m.Hooks.OnConfigurationUpdateFunc(*m.Config)
		}
	}
}

// CheckForNewConfiguration checks for any pending operations with new configuration
func (m *Microservice) CheckForNewConfiguration() {
	m.Client.Logger().Info("Checking pending operations")
	result := m.GetOperations(types.OperationStatusPending)

	if result.Err != nil {
		m.Client.Logger().Error("Failed to get operations", "err", result.Err)
		return
	}

	for item := range result.Items() {

		//
		// Update Configuration Operation
		//
		if c8yConfig := item.Get("c8y_Configuration.config"); c8yConfig.Exists() {
			m.onUpdateConfigurationOperation(item.ID(), c8yConfig.String())
			configurationChangeCount.Inc()
		}
	}
}
