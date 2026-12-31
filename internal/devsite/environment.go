// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gopherium/framework/gonsole"
	"github.com/joho/godotenv"
)

const (
	// envFileName is the file in the plugin's folder that holds settings.
	envFileName = ".env"
	// settingsPrefix starts the name of every setting of Gophenberg.
	settingsPrefix = "GOPHENBERG_"
	// pluginSettingsPrefix starts the name of every setting of a plugin.
	pluginSettingsPrefix = settingsPrefix + "PLUGIN_"
)

const (
	// defaultAddress is where the site listens when no setting names a place.
	defaultAddress = "localhost:8081"
	// defaultWatchInterval is the time between two looks at the plugin's files.
	defaultWatchInterval = 500 * time.Millisecond
	// defaultStopGrace is the time a stop gives each part of the site.
	defaultStopGrace = 500 * time.Millisecond
	// defaultStartNotice is the time after which a site that does not answer yet is reported.
	defaultStartNotice = 10 * time.Second
	// stopLimitFactor times the stop grace is how long a site may take to stop.
	stopLimitFactor = 5
)

// environment is the author's variables by name.
type environment map[string]string

// environmentOf returns the variables of environ over those of the .env file in folder.
func environmentOf(environ []string, folder string) (environment, error) {
	fileVariables, err := readEnvFile(filepath.Join(folder, envFileName))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", envFileName, err)
	}
	authorEnvironment := environment{}
	maps.Copy(authorEnvironment, fileVariables)
	for _, variable := range environ {
		if name, value, isSet := strings.Cut(variable, "="); isSet {
			authorEnvironment[name] = value
		}
	}
	return authorEnvironment, nil
}

// readEnvFile returns the variables in file, none when it is not there, or an error that holds nothing of its text.
func readEnvFile(file string) (map[string]string, error) {
	variables, err := godotenv.Read(file)
	var pathError *fs.PathError
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil && !errors.As(err, &pathError):
		return nil, errors.New("a line is not NAME=value, or a quote is not closed")
	}
	return variables, err
}

// lookup returns the value of the variable called name, empty when it is not set.
func (e environment) lookup(name string) string {
	return e[name]
}

// siteEnviron returns the variables a site is started with: siteSettings, and what the author sets for the plugin.
func (e environment) siteEnviron(siteSettings map[string]string) []string {
	variables := maps.Clone(e)
	maps.DeleteFunc(variables, func(name, _ string) bool {
		return name == "PORT" || strings.HasPrefix(name, settingsPrefix) && !strings.HasPrefix(name, pluginSettingsPrefix)
	})
	maps.Copy(variables, siteSettings)
	environ := make([]string, 0, len(variables))
	for _, name := range slices.Sorted(maps.Keys(variables)) {
		environ = append(environ, name+"="+variables[name])
	}
	return environ
}

// options are the settings of the command: where sites are kept, the site's address and its times.
type options struct {
	sitesFolder   string
	address       string
	watchInterval time.Duration
	stopGrace     time.Duration
	startNotice   time.Duration
}

// optionsOf returns the settings of the command that authorEnvironment holds.
func optionsOf(authorEnvironment environment) (options, error) {
	env := gonsole.Env{Prefix: settingsPrefix, Getenv: authorEnvironment.lookup}
	var o options
	var errs [5]error
	o.sitesFolder, errs[0] = sitesFolderOf(env, authorEnvironment.lookup("HOME"))
	o.address, errs[1] = gonsole.Parse(env, "ADDR", defaultAddress, loopbackAddress)
	o.watchInterval, errs[2] = env.Duration("DEV_WATCH_INTERVAL", defaultWatchInterval)
	o.stopGrace, errs[3] = env.Duration("DEV_STOP_GRACE", defaultStopGrace)
	o.startNotice, errs[4] = env.Duration("DEV_START_NOTICE", defaultStartNotice)
	return o, errors.Join(errs[:]...)
}

// stopLimit returns how long a site may take to stop.
func (o options) stopLimit() time.Duration {
	return stopLimitFactor * o.stopGrace
}

// checkSitesFolder returns an error when the folder that holds the sites lies inside pluginFolder.
func (o options) checkSitesFolder(pluginFolder string) error {
	if relativeFolder, _ := filepath.Rel(pluginFolder, o.sitesFolder); filepath.IsLocal(relativeFolder) {
		return fmt.Errorf("GOPHENBERG_DEV_DIR: must be outside the plugin's folder, got %q", o.sitesFolder)
	}
	return nil
}

// sitesFolderOf returns the folder that holds one folder for each site, by default inside home.
func sitesFolderOf(env gonsole.Env, home string) (string, error) {
	folder := env.Value("DEV_DIR")
	if folder == "" && !filepath.IsAbs(home) {
		return "", fmt.Errorf("HOME: must be an absolute path, got %q, so name the folder that holds the sites in %s", home,
			env.Key("DEV_DIR"))
	}
	if folder == "" {
		return filepath.Join(home, ".gophenberg", "dev"), nil
	}
	if !filepath.IsAbs(folder) {
		return "", fmt.Errorf("%s: must be an absolute path, got %q", env.Key("DEV_DIR"), folder)
	}
	return folder, nil
}

// loopbackAddress returns address, or an error when another computer could reach it or it has no number of a port.
func loopbackAddress(address string) (string, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "", err
	}
	portNumber, err := strconv.ParseUint(port, 10, 16)
	if err != nil || portNumber == 0 {
		return "", fmt.Errorf("%q has no port from 1 to 65535, so name one, such as localhost:8082", address)
	}
	if host != "localhost" && !net.ParseIP(host).IsLoopback() {
		return "", fmt.Errorf("%q can be reached from outside this computer, and the site has a login everybody "+
			"knows, so name a local address such as localhost:8082", address)
	}
	return net.JoinHostPort(host, strconv.FormatUint(portNumber, 10)), nil
}
