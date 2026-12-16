package microservice

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"

	"github.com/spf13/viper"
)

// NewConfiguration returns a new microservice configuration object
func NewConfiguration() *Configuration {
	return &Configuration{
		viper: viper.New(),
	}
}

// Configuration represents the microservice's configuration
type Configuration struct {
	viper *viper.Viper

	// Logger receives the log messages of InitConfiguration. nil uses
	// slog.Default(). New sets it to the logger of its options.
	Logger *slog.Logger
}

func (c *Configuration) log() *slog.Logger {
	if c.Logger != nil {
		return c.Logger
	}
	return slog.Default()
}

// InitConfiguration initializes the configuration (i.e. reads from file / environment variables).
//
// It looks for application.properties in the working directory. A missing file
// is logged at Debug, with the directory it searched, and a file which exists
// but cannot be read or parsed is logged at Warn with its name and the error.
// The defaults (server.port 80, application.name and the others) apply in both
// cases.
func (c *Configuration) InitConfiguration() {
	config := c.viper
	config.SetConfigName("application")
	config.AddConfigPath(".")

	// application.properties is optional: a missing file is normal (the
	// defaults below and the environment apply), so it is logged at Debug. A
	// file which exists but cannot be read or parsed is a mistake: Warn.
	if err := config.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if errors.As(err, &notFound) {
			searched, _ := filepath.Abs(".")
			c.log().Debug("No application.properties file, using the defaults and the environment", "searched", searched)
		} else {
			c.log().Warn("Could not read application.properties file", "file", config.ConfigFileUsed(), "err", err)
		}
	}

	// Set default settings
	config.SetDefault("server.port", "80")
	config.SetDefault("application.name", "go-microservice")
	config.SetDefault("agent.identityType", "microservice")
	config.SetDefault("log.file", "application.log")

	// Enable all variables to be defined as (case-sensitive) environment variables in the form of
	config.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	config.AutomaticEnv()

	// Add extra aliases for Cumulocity Microservice SDK Specific environment variables
	config.BindEnv("c8y.host", microservices.EnvironmentBaseURL)
	config.BindEnv("c8y.microservice.isolation", microservices.EnvironmentMicroserviceIsolation)

	// Set proxy settings if defined. Otherwise the existing HTTP_PROXY and HTTPS_PROXY settings
	// will be honoured
	proxyHost := config.GetString("http.proxyHost")
	proxyPort := config.GetString("http.proxyPort")

	if proxyHost != "" && proxyPort != "" {
		c.log().Info("Setting proxy")
		os.Setenv("HTTP_PROXY", fmt.Sprintf("http://%s:%s", proxyHost, proxyPort))
		os.Setenv("HTTPS_PROXY", fmt.Sprintf("http://%s:%s", proxyHost, proxyPort))
	}
}

// GetString retrieves a value from the configuration by it's key
func (c *Configuration) GetString(key string) string {
	return c.viper.GetString(key)
}

// GetInt returns the values associated to the key as an int
func (c *Configuration) GetInt(key string) int {
	return c.viper.GetInt(key)
}

// AllKeys returns all of the keys in the configuration
func (c *Configuration) AllKeys() []string {
	return c.viper.AllKeys()
}

// SetDefault sets the default value for this key.
// SetDefault is case-insensitive for a key.
// Default only used when no value is provided by the user via flag, config or ENV.
func (c *Configuration) SetDefault(key, value string) {
	c.viper.SetDefault(key, value)
}

// GetConfigurationString returns the whole microservice configuration as text
func (c *Configuration) GetConfigurationString() string {
	var properties []string
	for _, key := range c.viper.AllKeys() {
		if !c.isPrivateSetting(key) {
			value := c.viper.GetString(key)
			properties = append(properties, fmt.Sprintf("%s=%s", key, value))
		}
	}
	return strings.Join(properties, "\n")
}

// GetHost returns the configured Cumulocity Host
func (c *Configuration) GetHost() string {
	return c.viper.GetString("c8y.host")
}

// GetIdentityType returns the configured Cumulocity Host
func (c *Configuration) GetIdentityType() string {
	return c.viper.GetString("agent.identityType")
}

// GetApplicationName returns application's name
func (c *Configuration) GetApplicationName() string {
	return c.viper.GetString("application.name")
}

// GetMicroserviceHost returns either a manual url or the manually set url
func (c *Configuration) GetMicroserviceHost() (microserviceHost string) {
	// Get Microservice host address
	microserviceHost = c.viper.GetString("nx.microservice.host")

	if microserviceHost == "" {
		microserviceHost = fmt.Sprintf(
			"%s/service/%s",
			c.viper.GetString("c8y.host"),
			c.viper.GetString("application.name"),
		)
	} else {
		port := c.viper.GetString("server.port")
		if !strings.HasSuffix(microserviceHost, port) {
			microserviceHost += ":" + port
		}
	}
	return
}

// GetMicroserviceURL returns the microservices URL given a partial path
// When the microservice is hosted in the Cumulocity platform, then the url
// will look like /service/{application.name}/{partialUrl}, otherwise if the
// nx.microservice.host configuration variable is set, then the url will
// be returned as is (with a prefixed "/" if not already present)
func (c *Configuration) GetMicroserviceURL(partialPath string) string {

	if !strings.HasPrefix(partialPath, "/") {
		partialPath = "/" + partialPath
	}

	// If overriding host is specified
	basePath := c.viper.GetString("nx.microservice.host")

	if basePath != "" {
		return partialPath
	}

	// Otherwise default to service address
	basePath = "/service/" + c.viper.GetString("application.name")

	return basePath + partialPath
}

// isPrivateSetting tests whether the configuration key is private or not
// Private keys are not stored in the Cumulocity Agent configuration settings
func (c *Configuration) isPrivateSetting(key string) (exists bool) {
	privateKeys := []string{
		"server.port",
		"application.name",
		"log.file",
		"c8y.host",
		"c8y.tenant",
		"c8y.microservice.isolation",
	}

	for _, name := range privateKeys {
		if key == name {
			exists = true
			break
		}
	}
	return
}
